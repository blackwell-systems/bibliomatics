# Test-only replacement for the fixed parser script in a disposable image.
# It is never packaged into or selected by the supported parser image.
require 'json'
root, entry = ARGV
abort 'wrong argument binding' unless root == '/input'
case entry
when 'stdout.adoc'
  140.times { STDOUT.write('x' * 65_536) }
  exit
when 'stderr.adoc'
  2.times { STDERR.write('x' * 65_536) }
  exit
when 'delay.adoc'
  # Only the Podman acceptance image provisions this original parser.
  sleep 12
  load '/opt/booktool/real_asciidoc_ast.rb'
when 'cancel.adoc'
  # A long-running child makes this a process-tree cancellation probe.
  fork { sleep 60 }
  sleep 60
when 'invalid.adoc'
  puts '{}'
  exit
when 'failed.adoc'
  exit 7
when 'probe.adoc'
  # No network reachability test against an external service is needed:
  # the isolated namespace must contain only loopback.
  abort 'network namespace exposed' unless Dir.children('/sys/class/net').sort == ['lo']
  status = File.read('/proc/self/status')
  abort 'effective capabilities present' unless status.match?(/^CapEff:\s+0+$/)
  abort 'privilege escalation enabled' unless status.match?(/^NoNewPrivs:\s+1$/)
  abort 'root user' unless Process.uid > 0 && Process.euid > 0
  abort 'host environment leaked' if ENV.key?('BOOKTOOL_PROBE_HOST_SECRET')
  abort 'daemon socket exposed' if File.exist?('/var/run/docker.sock')
  abort 'memory limit not enforced' unless File.read('/sys/fs/cgroup/memory.max').strip == '268435456'
  abort 'swap limit not enforced' unless File.read('/sys/fs/cgroup/memory.swap.max').strip == '0'
  abort 'PID limit not enforced' unless File.read('/sys/fs/cgroup/pids.max').strip == '64'
  quota, period = File.read('/sys/fs/cgroup/cpu.max').split.map { |n| Integer(n) }
  abort 'CPU limit not enforced' unless quota == period && quota > 0
  # The source file is owned by the same UID. A permission-denied write
  # alone would not demonstrate that the input mount is read-only.
  begin
    File.write('/input/probe.adoc', 'should not write')
    abort 'input mount writable'
  rescue Errno::EROFS
  end
  mountinfo = File.readlines('/proc/self/mountinfo').map { |line| line.split }
  root_mount = mountinfo.find { |fields| fields[4] == '/' }
  abort 'root mount not read-only' unless root_mount && root_mount[5].split(',').include?('ro')
  input_mount = mountinfo.find { |fields| fields[4] == '/input' }
  abort 'input mount not read-only' unless input_mount && input_mount[5].split(',').include?('ro')
  # Use two files below the individual file-size limit; the aggregate
  # tmpfs must refuse a total larger than 16 MiB.
  begin
    File.open('/tmp/a', 'wb') { |f| 10.times { f.write('a' * 1_048_576) } }
    File.open('/tmp/b', 'wb') { |f| 7.times { f.write('b' * 1_048_576) } }
    abort 'scratch quota not enforced'
  rescue Errno::ENOSPC
  ensure
    ['/tmp/a', '/tmp/b'].each { |p| File.delete(p) if File.exist?(p) }
  end
  puts JSON.generate({
    schema_version: 1, format: 'asciidoc', entry: entry,
    parser: {name: 'asciidoctor', version: '2.0.23'},
    nodes: [{kind: 'document', path: entry, line: 1}],
    diagnostics: [], includes: [], anchors: [], inline: []
  })
else
  abort 'unknown test fixture'
end
