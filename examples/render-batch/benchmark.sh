#!/usr/bin/env bash
# Linux CI benchmark of a small redistributable real-render workload. Not a release receipt.
set -euo pipefail
export LC_ALL=C TZ=UTC
export PATH="$(ruby -r rubygems -e 'print Gem.user_dir')/bin:$PATH"
here=$(cd "$(dirname "$0")" && pwd)
fixture="$here/../acceptance"
tool=$(realpath "${1:?built bibliomatics binary}")
renderer=$(realpath "${2:?Vivliostyle executable}")
out=$(realpath -m "${3:?new output directory}")
image=${BOOKTOOL_PARSER_IMAGE:-booktool-parser:local}
browser=${BOOKTOOL_BROWSER:-chrome@143.0.7499.192}
mkdir "$out"
mkdir -p "$out/work/source" "$out/work/scratch" "$out/reports"
cp -R "$fixture/chapters" "$fixture/example" "$out/work/source/"
cp "$fixture/"{book.adoc,concepts.json,subjects.json,layout.css,index-layout.css,light.css,dark.css} "$out/work/source/"
cp "$here/render-one.sh" "$out/work/source/"
"$tool" assets --dir "$out/work/source/assets"
cd "$out/work"
# The copied source tree is immutable during each batch; identity includes the
# external toolchain and renderer supplied by the trusted CI installation.
{
  sha256sum "$tool" "$renderer" "$fixture/package-lock.json"
  docker image inspect --format '{{.Id}}' "$image"
  "$renderer" --version
  asciidoctor --version
  node --version
  qpdf --version
  pdftotext -v 2>&1
  printf '%s\n' "$browser"
  fc-list | LC_ALL=C sort
  uname -sm
} > source/toolchain.txt
identity=$(sha256sum source/toolchain.txt | cut -d' ' -f1)
cat > source/index.sh <<'INDEX'
#!/usr/bin/env bash
set -euo pipefail
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
"$1" index --input build/document.json --concepts source/concepts.json --subjects source/subjects.json --json "$tmp" --adoc "$2"
INDEX
# Two native preparation stages, one source; six independent actual PDF jobs.
# Stable per-job ports keep exact destination names comparable across runs.
jq -n --arg tool "$tool" --arg image "$image" --arg identity "$identity" --arg renderer "$renderer" --arg browser "$browser" '
  {schema_version:1,stages:(
    [{id:"parse",inputs:["source/book.adoc","source/chapters","source/example","source/toolchain.txt"],output:"build/document.json",command:[$tool,"parse","--root",".","--entry","source/book.adoc","--image",$image,"--output","{output}"],identity:$identity},
     {id:"index",depends_on:["parse"],inputs:["source/concepts.json","source/subjects.json","source/index.sh","source/toolchain.txt"],output:"build/indexes.adoc",command:["bash","source/index.sh",$tool,"{output}"],identity:$identity}] +
    [range(0;6) as $i | (if $i%2==0 then "light" else "dark" end) as $theme |
      {id:("pdf-"+($i|tostring)),depends_on:["index"],inputs:["source/book.adoc","source/chapters","source/example","source/assets","source/layout.css","source/index-layout.css",("source/"+$theme+".css"),"source/render-one.sh","source/toolchain.txt"],output:("build/pdf-"+($i|tostring)+".tar"),command:["bash","source/render-one.sh",$renderer,$browser,$theme,(14000+$i|tostring),"{output}"],identity:$identity,timeout_seconds:240}])}' > plan.json
run() {
  local name=$1 workers=$2; shift 2
  /usr/bin/time -v -o "$out/reports/$name.time" "$tool" render-cache --root . --plan plan.json --workers "$workers" "$@" > "$out/reports/$name.json" 2> "$out/reports/$name.log"
  jq -e '.stages|length==8' "$out/reports/$name.json" >/dev/null
}
verify() {
  local name=$1 i dir
  for i in $(seq 0 5); do
    dir="$out/reports/$name-$i"
    mkdir "$dir"
    tar -C "$dir" -xf "build/pdf-$i.tar"
    qpdf --check "$dir/book.pdf" >/dev/null
    "$tool" pdf-verify --input "$dir/book.pdf" --manifest "$dir/expectations.json" --report "$dir/verification.json" >/dev/null
    jq -e 'any(.print_index[]; .term=="Wrapping" and .passed)' "$dir/verification.json" >/dev/null
  done
}
run sequential 1
jq -e 'all(.stages[]; .status=="rendered")' "$out/reports/sequential.json"
verify sequential
run warm 3
jq -e 'all(.stages[]; .status=="cache-hit")' "$out/reports/warm.json"
verify warm
run parallel 3 --force
jq -e 'all(.stages[]; .status=="rendered")' "$out/reports/parallel.json"
verify parallel
for i in $(seq 0 5); do
  "$tool" pdf-compare --mode edition --reference "$out/reports/sequential-$i/book.pdf" --candidate "$out/reports/parallel-$i/book.pdf" --report "$out/reports/parity-$i.json" >/dev/null
  "$tool" visual --reference "$out/reports/sequential-$i/book.pdf" --candidate "$out/reports/parallel-$i/book.pdf" --report "$out/reports/visual-$i.json" >/dev/null
done
# A theme-only edit must not redo the two shared preparation stages or dark jobs.
printf '\n/* identity-only theme change */\n' >> source/light.css
run edit 3
jq -e '[.stages[] | select(.status=="rendered") | .id]==["pdf-0","pdf-2","pdf-4"] and ([.stages[]|select(.status=="cache-hit")]|length)==5' "$out/reports/edit.json"
verify edit
jq -n --slurpfile s "$out/reports/sequential.json" --slurpfile p "$out/reports/parallel.json" --slurpfile w "$out/reports/warm.json" --slurpfile e "$out/reports/edit.json" '{schema_version:1,fixture_pdf_count:6,sequential_ms:$s[0].elapsed_ms,parallel_ms:$p[0].elapsed_ms,warm_ms:$w[0].elapsed_ms,theme_edit_ms:$e[0].elapsed_ms,scope:"public synthetic fixture; not consumer performance or release acceptance"}' | tee "$out/reports/summary.json"
