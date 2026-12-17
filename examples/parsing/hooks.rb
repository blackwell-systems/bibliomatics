# frozen_string_literal: true
# Harness-only phase timers for the unmodified Bibliomatics extractor (#52 NP0).
#
#   ruby -r ./hooks.rb asciidoc_ast.rb ROOT ENTRY > document.json
#
# Each wrapper records monotonic marks and calls super with the original
# arguments, so the snapshot must stay byte-identical to an unhooked run.
# Only the first outermost call of each wrapped method is timed; nested and
# repeated calls are counted. One JSON line is written to standard error at
# exit, prefixed by MARKER. This file is not used by production parsing.
module BibliomaticsNP0
  MARKER = 'BIBLIOMATICS_NP0_PROFILE '

  class << self
    def now
      Process.clock_gettime(Process::CLOCK_MONOTONIC)
    end

    def reset(boot: true)
      @origin = now
      @boot = boot ? process_age : nil
      @marks = { 'hook' => 0.0 }
      @calls = Hash.new(0)
      @depth = Hash.new(0)
    end

    def mark(name)
      @marks[name] ||= now - @origin
    end

    def span(name)
      @calls[name] += 1
      outer = @depth[name].zero? && !@marks.key?("#{name}_start")
      @depth[name] += 1
      mark("#{name}_start") if outer
      begin
        yield
      ensure
        @depth[name] -= 1
        mark("#{name}_end") if outer
      end
    end

    # Seconds between process start and this hook (Linux, clock-tick resolution).
    def process_age
      stat = File.read('/proc/self/stat')
      start = stat[(stat.rindex(')') + 2)..-1].split[19].to_i
      require 'etc'
      uptime = File.read('/proc/uptime').split.first.to_f
      uptime - start.to_f / Etc.sysconf(Etc::SC_CLK_TCK)
    rescue StandardError
      nil
    end

    def peak_rss_kib
      line = File.foreach('/proc/self/status').find { |l| l.start_with?('VmHWM:') }
      line && line.split[1].to_i
    rescue StandardError
      nil
    end

    def report
      times = Process.times
      gc = GC.stat
      {
        schema_version: 1,
        ruby: RUBY_VERSION,
        ruby_platform: RUBY_PLATFORM,
        yjit: defined?(RubyVM::YJIT) && RubyVM::YJIT.respond_to?(:enabled?) ? RubyVM::YJIT.enabled? : false,
        asciidoctor: defined?(Asciidoctor::VERSION) ? Asciidoctor::VERSION : nil,
        json: defined?(JSON::VERSION) ? JSON::VERSION : nil,
        boot_seconds: @boot,
        marks: @marks,
        calls: @calls,
        cpu_user: times.utime,
        cpu_system: times.stime,
        gc_count: gc[:count],
        gc_time_ms: gc[:time],
        allocated_objects: gc[:total_allocated_objects],
        peak_rss_kib: peak_rss_kib
      }
    end

    def emit(io = $stderr)
      $stdout.flush
      mark('exit')
      io.write(MARKER + JSON.generate(report) + "\n")
      io.flush
    end
  end

  reset

  module LoadFile
    ruby2_keywords def load_file(*args, &block)
      BibliomaticsNP0.span('load_file') { super(*args, &block) }
    end
  end

  module Walk
    ruby2_keywords def find_by(*args, &block)
      BibliomaticsNP0.span('find_by') { super(*args, &block) }
    end
  end

  module Convert
    ruby2_keywords def convert(*args, &block)
      BibliomaticsNP0.span('convert') { super(*args, &block) }
    end
  end

  module Serialize
    ruby2_keywords def pretty_generate(*args, &block)
      BibliomaticsNP0.span('generate') { super(*args, &block) }
    end
  end
end

require 'asciidoctor'
require 'json'
BibliomaticsNP0.mark('loaded')
Asciidoctor.singleton_class.prepend(BibliomaticsNP0::LoadFile)
Asciidoctor::AbstractBlock.prepend(BibliomaticsNP0::Walk)
Asciidoctor::Document.prepend(BibliomaticsNP0::Convert)
JSON.singleton_class.prepend(BibliomaticsNP0::Serialize)
at_exit { BibliomaticsNP0.emit } unless defined?(BIBLIOMATICS_NP0_NO_EXIT_REPORT)
