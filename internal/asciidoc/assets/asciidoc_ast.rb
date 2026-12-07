#!/usr/bin/env ruby
# Export a structural block model using Asciidoctor itself.
require 'asciidoctor'
require 'asciidoctor/logging'
require 'json'
require 'pathname'
require 'optparse'
require 'asciidoctor/converter/html5'

attributes = {}
parser = OptionParser.new do |opts|
  opts.banner = 'usage: asciidoc_ast.rb ROOT ENTRY [--attribute NAME[=VALUE]]'
  opts.on('-a', '--attribute ATTRIBUTE', 'Set an edition or document attribute') do |argument|
    name, value = argument.split('=', 2)
    abort 'invalid attribute name' unless name.match?(/\A[a-zA-Z0-9_][a-zA-Z0-9_-]*\z/)
    abort 'URI reads cannot be enabled' if name.downcase == 'allow-uri-read'
    attributes[name] = value || ''
  end
end
parser.parse!
abort parser.to_s unless ARGV.length == 2
attributes['allow-uri-read!'] = ''
root = Pathname.new(ARGV[0]).realpath
entry = (root + ARGV[1]).realpath
abort 'entry escapes root' unless entry.to_s.start_with?(root.to_s + '/')
# Observe successful includes at the point where the parser consumes them.
# Unlike catalog[:includes], this also records non-AsciiDoc source files.
module BooktoolIncludes
  # Reject aliases before the parser reads an include. This also checks the
  # existing ancestors of an absent optional target.
  def booktool_no_symlinks(relative)
    current = BOOKTOOL_ROOT
    relative.split('/').each do |part|
      current += part
      raise 'symlink include unsupported: ' + relative if current.symlink?
    end
  end

  def resolve_include_path(target, attrlist, attributes)
    raise 'remote include unsupported' if Asciidoctor::Helpers.uriish?(target)
    candidate = Pathname.new(@document.normalize_system_path(target, @dir, nil, target_name: 'include file'))
    relative = candidate.cleanpath.relative_path_from(BOOKTOOL_ROOT).to_s
    raise 'include escapes book root' if relative == '..' || relative.start_with?('../')
    booktool_no_symlinks(relative)
    raise 'include event limit exceeded' if BOOKTOOL_INCLUDE_EVENTS.length >= 250_000
    origin_path, origin_line = relative_location(BOOKTOOL_ROOT, cursor)
    event = { path: relative, from_path: origin_path, from_line: origin_line, selection: attributes.select { |k, _| %w[tag tags lines indent leveloffset].include?(k) } }
    if candidate.exist?
      raise 'include target is not a regular file: ' + relative unless candidate.file?
      resolved = candidate.realpath.relative_path_from(BOOKTOOL_ROOT).to_s
      raise 'include escapes book root' if resolved == '..' || resolved.start_with?('../')
    elsif attributes['optional-option']
      BOOKTOOL_MISSING_OPTIONAL << relative
    end
    event[:state] = candidate.file? ? 'present' : (attributes['optional-option'] ? 'missing_optional' : 'missing_required')
    BOOKTOOL_INCLUDE_EVENTS << event
    super
  end

  def push_include(data, file = nil, path = nil, lineno = 1, attributes = {})
    if file
      raise 'non-local include is unsupported' unless file.is_a?(String)
      target = Pathname.new(file).realpath.relative_path_from(BOOKTOOL_ROOT).to_s
      raise 'include escapes book root' if target == '..' || target.start_with?('../')
      BOOKTOOL_INCLUDES << target
    end
    super
  end
end

# Collect semantic inline conversion events, rather than scanning macro syntax.
# Conversion can visit a title more than once. Events are not occurrence counts.
module BooktoolInline
  def booktool_record(node, kind, attrs = {})
    raise 'inline event limit exceeded' if BOOKTOOL_INLINE.length >= 1_000_000
    BOOKTOOL_INLINE << {
      kind: kind,
      parent_node: node.parent,
      id: node.id,
      target: node.target,
      attributes: attrs
    }
  end

  def convert_inline_anchor(node)
    booktool_record(node, node.type.to_s, {
      'refid' => node.attr('refid', nil, false),
      'path' => node.attr('path', nil, false),
      'fragment' => node.attr('fragment', nil, false)
    })
    super
  end

  def convert_inline_image(node)
    unless node.type == 'icon'
      booktool_record(node, 'image', {
        'alt' => node.attr('alt', nil, false),
        'imagesdir' => node.attr('imagesdir')
      })
    end
    super
  end

  def convert_inline_indexterm(node)
    booktool_record(node, 'indexterm', {
      'terms' => node.attr('terms', nil, false) || [node.text],
      'visible' => node.type == :visible
    })
    super
  end

  def convert_inline_footnote(node)
    booktool_record(node, 'footnote', {
      'index' => node.attr('index', nil, false),
      'type' => node.type.to_s
    })
    super
  end
end

BOOKTOOL_ROOT = root
BOOKTOOL_INCLUDES = []
BOOKTOOL_INCLUDE_EVENTS = []
BOOKTOOL_MISSING_OPTIONAL = []
BOOKTOOL_INDICES = {}
BOOKTOOL_INLINE = []
Asciidoctor::PreprocessorReader.prepend(BooktoolIncludes)
Asciidoctor::Converter::Html5Converter.prepend(BooktoolInline)
logger = Asciidoctor::MemoryLogger.new
Asciidoctor::LoggerManager.logger = logger

# This is a trusted-source parser. Run in a read-only, network-isolated
# container when inspecting a book. URI includes are not enabled.
def relative_location(root, cursor)
  return [nil, nil] unless cursor
  file = cursor.file
  return [nil, cursor.lineno] unless file
  path = Pathname.new(file)
  path = Pathname.new(cursor.dir || root.to_s) + path unless path.absolute?
  [path.cleanpath.relative_path_from(root).to_s, cursor.lineno]
end

doc = Asciidoctor.load_file(entry.to_s, safe: :unsafe, sourcemap: true,
                            attributes: attributes, backend: 'html5')

nodes = [{ kind: "document", id: nil, title: nil, path: entry.relative_path_from(root).to_s, line: 1, parent: nil, attributes: {} }]
indices = BOOKTOOL_INDICES
indices[doc.object_id] = 0
# find_by walks the compound block tree, including nested block containers.
# Inline nodes are not represented as independent block nodes.
all_nodes = doc.find_by(traverse_documents: true)
raise 'document node limit exceeded' if all_nodes.length > 250_000
# Nested AsciiDoc table documents are logically owned by their cell.
inner_owners = {}
all_nodes.each do |node|
  if node.is_a?(Asciidoctor::Table::Cell) && node.inner_document
    inner_owners[node.inner_document.object_id] = node
  end
end
all_nodes.each do |node|
  next if node.equal?(doc)
  if node.context == :document && (cell = inner_owners[node.object_id])
    indices[node.object_id] = indices.fetch(cell.object_id)
    next
  end
  path, line = relative_location(root, node.source_location)
  parent = node.parent
  parent = parent.parent while parent && !indices.key?(parent.object_id)
  attrs = {}
  %w[language style role target alt booktool-defines booktool-requires].each do |name|
    value = node.attr(name, nil, false)
    attrs[name] = value.to_s unless value.nil?
  end
  # An unquoted multi-ID marker such as [booktool-defines=a,b] ends at the
  # first comma; Asciidoctor keeps later IDs as positional attributes that
  # follow the marker. Record them so the toolkit can report the truncation.
  current = nil
  truncated = Hash.new { |h, k| h[k] = [] }
  node.attributes.each do |key, value|
    if key.is_a?(Integer)
      truncated[current] << value.to_s if current && !value.nil? && !value.to_s.strip.empty?
    else
      current = %w[booktool-defines booktool-requires].include?(key) ? key : nil
    end
  end
  truncated.each { |name, ids| attrs["#{name}-truncated"] = ids.join(',') unless ids.empty? }
  attrs['style'] = node.style.to_s if node.respond_to?(:style) && node.style
  if node.respond_to?(:level) && node.context == :section
    attrs['level'] = node.level
  end
  if node.context == :image && node.respond_to?(:target)
    attrs['target'] = node.target
  end
  raw_title = node.instance_variable_get(:@title)
  attrs['title_source'] = raw_title if raw_title.is_a?(String)
  if [:listing, :literal].include?(node.context)
    attrs['source'] = node.source
  elsif node.context == :image
    imagesdir = node.attr('imagesdir')
    attrs['imagesdir'] = imagesdir.to_s unless imagesdir.nil?
  elsif node.context == :list_item
    attrs['prose_source'] = node.instance_variable_get(:@text).to_s
  elsif node.is_a?(Asciidoctor::Table::Cell)
    attrs['prose_source'] = node.source unless [:literal, :asciidoc].include?(node.style)
  elsif node.respond_to?(:source) && node.content_model == :simple
    attrs['prose_source'] = node.source
  end
  indices[node.object_id] = nodes.length
  nodes << {
    kind: node.context.to_s,
    id: node.id,
    title: node.respond_to?(:title) ? node.title : nil,
    path: path,
    line: line && line > 0 ? line : nil,
    parent: parent ? indices[parent.object_id] : nil,
    attributes: attrs
  }
end

# Conversion resolves additional Asciidoctor warnings. Do not write HTML.
doc.convert
# The parser catalog includes inline anchors as well as block IDs.
# Retain unique reference IDs but keep block duplicate detection separate.
anchors = ([doc] + all_nodes.select { |n| n.context == :document }).flat_map { |d| d.catalog[:refs].keys }.uniq.sort
# Resolve events emitted while parsing titles only after node indices exist.
BOOKTOOL_UNOWNED = []
inline = BOOKTOOL_INLINE.filter_map do |event|
  parent = event.delete(:parent_node)
  parent = parent.parent while parent && !indices.key?(parent.object_id)
  unless parent
    BOOKTOOL_UNOWNED << event[:kind]
    next
  end
  owner = indices.fetch(parent.object_id)
  event.merge(owner: owner, source_path: nodes[owner][:path], source_line: nodes[owner][:line], source_precision: nodes[owner][:line] && nodes[owner][:path] ? 'block' : 'unknown')
end
diagnostics = logger.messages.map do |entry|
  { severity: entry[:severity].to_s.upcase, message: entry[:message].to_s }
end
puts JSON.pretty_generate({
  schema_version: 1,
  format: 'asciidoc',
  entry: entry.relative_path_from(root).to_s,
  nodes: nodes,
  diagnostics: diagnostics,
  parser: { name: 'asciidoctor', version: Asciidoctor::VERSION },
  includes: BOOKTOOL_INCLUDES.uniq.sort,
  missing_optional_includes: BOOKTOOL_MISSING_OPTIONAL.uniq.sort,
  anchors: anchors,
  include_events: BOOKTOOL_INCLUDE_EVENTS.uniq,
  unowned_inline: BOOKTOOL_UNOWNED.tally,
  inline: inline.uniq
})
