# HTML5 converter extension for a paged-media index.
# Usage: asciidoctor -r ./print_index.rb -b html5 book.adoc
require 'asciidoctor'
require 'asciidoctor/extensions'
require 'cgi'
require 'digest'
require 'json'

module TechnicalBookPrintIndex
  STATE = :@technical_book_print_index

  def self.state(doc)
    doc.instance_variable_get(STATE) ||
      doc.instance_variable_set(STATE, { count: 0, entries: {}, anchors: {}, ordinals: {} })
  end

  # Occurrence anchor naming, chosen by the :tbk-index-anchors: document
  # attribute. "sequence" (the default) numbers occurrences document-wide.
  # "section" names each occurrence after its owning section and its ordinal
  # within that section (tbk-ix-<section id>-<k>; "front" outside any
  # section), so an edit renames anchors only inside the edited section, as
  # incremental layout units require. Section mode fails closed on a section
  # without an ID or an anchor that is already taken.
  def self.mode(doc)
    mode = doc.attr('tbk-index-anchors', 'sequence').to_s
    raise "tbk-index-anchors must be sequence or section, not #{mode}" unless %w[sequence section].include?(mode)
    mode
  end

  # Section-mode anchor names are bounded, because a paged-media renderer
  # names each PDF destination after the anchor and PDF names are limited to
  # 127 bytes: Vivliostyle uses viv-id- plus the document URL and the
  # anchor, with every UTF-16 code unit other than an ASCII letter, digit, -
  # or _ written as :xxxx (5 bytes). :tbk-index-anchor-max-bytes: is the
  # budget for the whole anchor (tbk-ix- and -k included) in that encoding
  # (default 40; set it to 127 minus the length of your renderer's
  # destination prefix). An anchor within the budget keeps its name; a
  # longer one becomes tbk-ix-<prefix of the section ID with every other
  # character replaced by _>-<first 8 hex digits of the SHA-256 of the full
  # section ID>-<k>, which uses only letters, digits, - and _, depends only
  # on the section ID and keeps section-local edit stability.
  DEFAULT_ANCHOR_BYTES = 40
  MIN_ANCHOR_BYTES = 24

  # The anchor's length in destination-name bytes: 1 for an ASCII letter,
  # digit, - or _, and 5 (:xxxx) for every other UTF-16 code unit.
  def self.name_bytes(text)
    text.each_char.sum { |c| c.match?(/\A[-A-Za-z0-9_]\z/) ? 1 : 5 * (c.ord > 0xFFFF ? 2 : 1) }
  end

  def self.anchor_budget(doc)
    raw = doc.attr('tbk-index-anchor-max-bytes', DEFAULT_ANCHOR_BYTES).to_s
    unless raw.match?(/\A[0-9]{1,5}\z/) && raw.to_i.between?(MIN_ANCHOR_BYTES, 4096)
      raise "tbk-index-anchor-max-bytes must be a whole number from #{MIN_ANCHOR_BYTES} to 4096, not #{raw}"
    end
    raw.to_i
  end

  def self.section_anchor(doc, state, section)
    owner = section ? section.id : 'front'
    raise 'section-local index anchors need an ID on every section that contains a term' if owner.nil? || owner.empty?
    k = state[:ordinals][owner] = (state[:ordinals][owner] || 0) + 1
    id = "tbk-ix-#{owner}-#{k}"
    budget = anchor_budget(doc)
    if name_bytes(id) > budget
      # Room for the readable prefix, with four ordinal digits reserved so
      # that every occurrence in the section shares it.
      room = budget - 'tbk-ix-'.length - 1 - 8 - 1 - 4
      # Only letters, digits, - and _ (others become _), so that the
      # shortened name's bytes are its destination-name bytes.
      readable = owner.gsub(/[^-A-Za-z0-9_]/, '_')[0, room]
      short = [readable, Digest::SHA256.hexdigest(owner)[0, 8]].reject(&:empty?).join('-')
      seen = (state[:shortened] ||= {})
      if (other = seen[short]) && other != owner
        raise "index anchors of sections #{other} and #{owner} would share the shortened name tbk-ix-#{short}-<k>; give one of them a different explicit ID"
      end
      seen[short] = owner
      id = "tbk-ix-#{short}-#{k}"
      raise "index anchor #{id} exceeds tbk-index-anchor-max-bytes (#{budget})" if name_bytes(id) > budget
    end
    raise "index anchor #{id} is already in use" if doc.catalog[:refs].key?(id) || state[:anchors].key?(id)
    state[:anchors][id] = true
    id
  end

  def self.anchor(doc, state)
    loop do
      state[:count] += 1
      id = "tbk-index-occurrence-#{state[:count]}"
      next if doc.catalog[:refs].key?(id) || state[:anchors].key?(id)
      state[:anchors][id] = true
      return id
    end
  end

  # The offset of the closing tag of the standalone HTML5 document's content
  # container (<div id="content">), found by matching nested div tags from
  # its opening tag; nil when there is none. The footer, when present, and
  # any docinfo follow it, so the index stays inside #content either way.
  def self.content_close(output)
    start = output.index('<div id="content">')
    return nil unless start
    depth = 0
    scanner = output[start..].to_enum(:scan, %r{<div\b|</div>}).map { Regexp.last_match }
    scanner.each do |m|
      depth += m[0] == '</div>' ? -1 : 1
      return start + m.begin(0) if depth.zero?
    end
    nil
  end

  def self.planned?(key)
    path = ENV["BOOKTOOL_PLANNED_DESTINATIONS"]
    entry = ENV["BOOKTOOL_PLANNED_ENTRY"]
    return false if !path || path.empty? || !entry || entry.empty?
    @planned ||= begin
      raw = File.read(path, 1_048_577)
      raise "destination plan exceeds byte limit" if raw.bytesize > 1_048_576
      plan = JSON.parse(raw)
      raise "invalid destination plan" unless [1, 2].include?(plan["schema_version"]) && plan["entries"].is_a?(Hash)
      ids = plan["entries"].fetch(entry, [])
      raise "invalid destination IDs" unless ids.is_a?(Array) && ids.length <= 10_000 && ids.uniq == ids && ids.all? { |id| id.is_a?(String) && id.match?(/\A[A-Za-z_][A-Za-z0-9_.:-]{0,255}\z/) }
      ids.to_h { |id| [id, true] }
    end
    @planned.key?(key)
  end

  class Converter < (Asciidoctor::Converter.for 'html5')
    register_for 'html5'

    # Explicit renderer opt-in only; manuscript attributes cannot supply a plan.
    def convert_inline_anchor(node)
      if node.type == :xref && !node.attr("path", nil, false)
        key = node.attr("refid", nil, false)
        if key && !node.document.catalog[:refs].key?(key) && TechnicalBookPrintIndex.planned?(key)
          label = node.text || CGI.escapeHTML(key)
          return %(<span class="tbk-planned-reference">#{label} <em>(forthcoming)</em></span>)
        end
      end
      super
    end

    def convert_inline_indexterm(node)
      doc = node.document
      state = TechnicalBookPrintIndex.state(doc)
      term = (node.attr('terms') || [node.text]).first.to_s
      return node.type == :visible ? node.text : '' if term.empty?

      section = node.parent
      section = section.parent while section && section.context != :section
      id = if TechnicalBookPrintIndex.mode(doc) == 'section'
             TechnicalBookPrintIndex.section_anchor(doc, state, section)
           else
             TechnicalBookPrintIndex.anchor(doc, state)
           end
      # Section identity, rather than title text, keeps distinct sections
      # with identical headings separate. No-section terms share a bucket.
      section_key = section ? section.object_id : :front_matter
      item = (state[:entries][term.downcase] ||= { term: term, refs: {} })
      item[:refs][section_key] ||= id
      span = %(<span id="#{id}" class="tbk-index-anchor"></span>)
      node.type == :visible ? "#{span}#{node.text}" : span
    end
  end

  Asciidoctor::Extensions.register do
    postprocessor do
      process do |doc, output|
        next output unless doc.backend == 'html5'
        state = doc.instance_variable_get(STATE)
        next output unless state && !state[:entries].empty?

        items = state[:entries].values.sort_by { |item| item[:term].downcase }.map do |item|
          term = CGI.escapeHTML(item[:term])
          refs = item[:refs].values.each_with_index.map do |id, index|
            # Numeric data-ref is an HTML fallback; CSS replaces it with a
            # real target page number when a paged-media renderer supports it.
            %(<a class="tbk-index-page" href="##{id}" data-ref="#{index + 1}" aria-label="#{term}, occurrence #{index + 1}"></a>)
          end.join(', ')
          %(<div class="tbk-index-entry"><span class="tbk-index-term">#{term}</span> #{refs}</div>)
        end.join("\n")
        heading = 'tbk-print-index'
        suffix = 0
        while doc.catalog[:refs].key?(heading) || state[:anchors].key?(heading)
          suffix += 1
          heading = "tbk-print-index-#{suffix}"
        end
        # Explicit caller opt-in; never write a sidecar merely from manuscript attributes.
        if (destination = ENV['BOOKTOOL_PRINT_INDEX_TARGETS']) && !destination.empty?
          manifest = {
            schema_version: 1,
            heading: heading,
            entries: state[:entries].values.sort_by { |item| item[:term].downcase }.map do |item|
              { term: item[:term], destinations: item[:refs].values }
            end
          }
          File.open(destination, File::WRONLY | File::CREAT | File::EXCL, 0600) do |file|
            file.write(JSON.pretty_generate(manifest) + "\n")
          end
        end
        index = %(<div class="sect1 tbk-print-index"><h2 id="#{heading}">Index</h2><div class="sectionbody">#{items}</div></div>\n)
        # Embedded output (no header or footer) gets the block appended.
        # Standalone HTML5 gets it inside the content container, just before
        # that container closes, whether or not a footer follows (nofooter).
        next output + "\n" + index if doc.attr?('embedded')
        close = TechnicalBookPrintIndex.content_close(output)
        raise 'print index: HTML5 content container not found' unless close
        output[0...close] + index + output[close..]
      end
    end
  end
end
