#!/usr/bin/env ruby
# Export a structural block model using Asciidoctor itself.
require 'asciidoctor'
require 'asciidoctor/logging'
require 'json'
require 'pathname'
require 'optparse'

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
logger = Asciidoctor::MemoryLogger.new
Asciidoctor::LoggerManager.logger = logger

# This is a trusted-source parser. Run in a read-only, network-isolated
# container when inspecting a book. URI includes are not enabled.
doc = Asciidoctor.load_file(entry.to_s, safe: :unsafe, sourcemap: true,
                            attributes: attributes)

def relative_location(root, cursor)
  return [nil, nil] unless cursor
  file = cursor.file
  return [nil, cursor.lineno] unless file
  path = Pathname.new(file)
  path = Pathname.new(cursor.dir || root.to_s) + path unless path.absolute?
  [path.cleanpath.relative_path_from(root).to_s, cursor.lineno]
end

nodes = []
indices = {}
# find_by walks the compound block tree, including nested block containers.
# Inline nodes are not represented as independent block nodes.
doc.find_by.each do |node|
  next if node.equal?(doc)
  path, line = relative_location(root, node.source_location)
  parent = node.parent
  parent = parent.parent while parent && !indices.key?(parent.object_id)
  attrs = {}
  %w[language style role target alt].each do |name|
    value = node.attr(name, nil, false)
    attrs[name] = value.to_s unless value.nil?
  end
  attrs['style'] = node.style.to_s if node.respond_to?(:style) && node.style
  if node.respond_to?(:level) && node.context == :section
    attrs['level'] = node.level
  end
  if node.context == :image && node.respond_to?(:target)
    attrs['target'] = node.target
  end
  if node.context == :listing
    attrs['source'] = node.source
  elsif node.context == :image
    imagesdir = node.attr('imagesdir')
    attrs['imagesdir'] = imagesdir.to_s unless imagesdir.nil?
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
diagnostics = logger.messages.map do |entry|
  { severity: entry[:severity].to_s.upcase, message: entry[:message].to_s }
end
puts JSON.pretty_generate({
  schema_version: 1,
  format: 'asciidoc',
  entry: entry.relative_path_from(root).to_s,
  nodes: nodes,
  diagnostics: diagnostics
})
