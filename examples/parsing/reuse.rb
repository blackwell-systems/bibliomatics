# frozen_string_literal: true
# Process-reuse baselines for #52 NP0. Harness-only; production never uses this.
#
#   ruby reuse.rb api  ITERATIONS ROOT ENTRY [ROOT ENTRY ...]
#   ruby reuse.rb fork ITERATIONS EXTRACTOR ROOT ENTRY [ROOT ENTRY ...]
#
# api:  one Ruby process loads Asciidoctor once, then converts each document
#       ITERATIONS times through the public API with standalone HTML5 output
#       and an Asciidoctor::Timings object (separate read, parse and convert).
#       Output is kept in memory and hashed, not written.
# fork: one Ruby process preloads the libraries the extractor requires and the
#       phase timers, then forks a fresh child per document and iteration that
#       loads the unmodified extractor. The extractor is a one-shot script with
#       global state, so it is never run twice in one process. Child standard
#       output is captured in memory and hashed.
#
# A JSON report is written to standard output.
require 'digest'
require 'json'
require 'stringio'

def monotonic
  Process.clock_gettime(Process::CLOCK_MONOTONIC)
end

mode = ARGV.shift
iterations = Integer(ARGV.shift)
abort 'iterations must be positive' unless iterations.positive?
results = []
started = monotonic

case mode
when 'api'
  abort 'usage: reuse.rb api ITERATIONS ROOT ENTRY...' if ARGV.empty? || ARGV.length.odd?
  require 'asciidoctor'
  preload = monotonic - started
  ARGV.each_slice(2) do |root, entry|
    iterations.times do |iteration|
      timings = Asciidoctor::Timings.new
      begin
        begin_at = monotonic
        html = Asciidoctor.convert_file(File.join(root, entry), safe: :unsafe, standalone: true,
                                        to_file: false, timings: timings)
        seconds = monotonic - begin_at
        results << { root: root, entry: entry, iteration: iteration, ok: true, seconds: seconds,
                     read: timings.read, parse: timings.parse, convert: timings.convert,
                     bytes: html.bytesize, sha256: Digest::SHA256.hexdigest(html) }
      rescue StandardError => e
        results << { root: root, entry: entry, iteration: iteration, ok: false,
                     error: "#{e.class}: #{e.message}"[0, 2000] }
      end
    end
  end
when 'fork'
  extractor = ARGV.shift
  abort 'usage: reuse.rb fork ITERATIONS EXTRACTOR ROOT ENTRY...' if extractor.nil? || ARGV.empty? || ARGV.length.odd?
  BIBLIOMATICS_NP0_NO_EXIT_REPORT = true
  require_relative 'hooks'
  %w[asciidoctor/logging pathname optparse asciidoctor/converter/html5].each { |name| require name }
  preload = monotonic - started
  pairs = ARGV.each_slice(2).to_a
  pairs.each do |root, entry|
    iterations.times do |iteration|
      reader, writer = IO.pipe
      begin_at = monotonic
      pid = fork do
        reader.close
        result = begin
          BibliomaticsNP0.reset(boot: false)
          captured = StringIO.new
          $stdout = captured
          ARGV.replace([root, entry])
          load extractor
          BibliomaticsNP0.mark('exit')
          $stdout = STDOUT
          text = captured.string
          { ok: true, bytes: text.bytesize, sha256: Digest::SHA256.hexdigest(text),
            profile: BibliomaticsNP0.report }
        rescue Exception => e # rubocop:disable Lint/RescueException -- abort raises SystemExit
          { ok: false, error: "#{e.class}: #{e.message}"[0, 2000] }
        end
        writer.write(JSON.generate(result))
        writer.close
        exit!(result[:ok] ? 0 : 1)
      end
      writer.close
      payload = reader.read
      reader.close
      _, status = Process.wait2(pid)
      seconds = monotonic - begin_at
      child = payload.empty? ? { ok: false, error: 'no child result' } : JSON.parse(payload, symbolize_names: true)
      child[:ok] = false unless status.success?
      results << { root: root, entry: entry, iteration: iteration, seconds: seconds,
                   exitstatus: status.exitstatus }.merge(child)
    end
  end
else
  abort 'mode must be api or fork'
end

puts JSON.generate({
  schema_version: 1,
  mode: mode,
  iterations: iterations,
  ruby: RUBY_VERSION,
  asciidoctor: Asciidoctor::VERSION,
  preload_seconds: preload,
  total_seconds: monotonic - started,
  results: results
})
