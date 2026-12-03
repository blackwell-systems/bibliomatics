# HTML5 converter extension for a paged-media index.
# Usage: asciidoctor -r ./print_index.rb -b html5 book.adoc
require 'asciidoctor'
require 'asciidoctor/extensions'
require 'cgi'
require 'json'

module TechnicalBookPrintIndex
  STATE = :@technical_book_print_index

  def self.state(doc)
    doc.instance_variable_get(STATE) ||
      doc.instance_variable_set(STATE, { count: 0, entries: {}, anchors: {} })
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

  class Converter < (Asciidoctor::Converter.for 'html5')
    register_for 'html5'

    def convert_inline_indexterm(node)
      doc = node.document
      state = TechnicalBookPrintIndex.state(doc)
      term = (node.attr('terms') || [node.text]).first.to_s
      return node.type == :visible ? node.text : '' if term.empty?

      id = TechnicalBookPrintIndex.anchor(doc, state)
      section = node.parent
      section = section.parent while section && section.context != :section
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
            file.write(JSON.pretty_generate(manifest) + "\\n")
          end
        end
        index = %(<div class="sect1 tbk-print-index"><h2 id="#{heading}">Index</h2><div class="sectionbody">#{items}</div></div>\n)
        # Standalone HTML5: insert just before the closing content container,
        # not after the footer. For embedded output append the generated block.
        if output.match?(%r{</div>\s*<div id="footer">})
          output.sub(%r{(</div>\s*<div id="footer">)}) { index + Regexp.last_match(1) }
        elsif !doc.options[:header_footer]
          output + "\n" + index
        else
          raise 'print index: HTML5 content insertion point not found'
        end
      end
    end
  end
end
