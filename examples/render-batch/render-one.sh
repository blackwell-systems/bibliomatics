#!/usr/bin/env bash
# Public fixture. The artifact contains the PDF and its independently checked expectations.
set -euo pipefail
renderer=$1; browser=$2; theme=$3; port=$4; output=$5
root=$PWD
tmp=$(mktemp -d "$root/scratch/one.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cp -R source/chapters source/example "$tmp/"
cp source/book.adoc "$tmp/book.adoc"
cat build/indexes.adoc >> "$tmp/book.adoc"
cat source/layout.css source/assets/print_index.css source/index-layout.css "source/$theme.css" > "$tmp/layout.css"
(
  cd "$tmp"
  BOOKTOOL_PRINT_INDEX_TARGETS="$tmp/index-targets.json" asciidoctor \
    -r "$root/source/assets/print_index.rb" -b html5 -a stylesheet=layout.css -a linkcss \
    -a 'webfonts!' -o book.html book.adoc
  "$renderer" build book.html --browser "$browser" --port "$port" -o book.pdf
)
qpdf --check "$tmp/book.pdf"
pdftotext -layout "$tmp/book.pdf" "$tmp/extracted.txt"
page=$(awk 'BEGIN { RS="\f" } { n=split($0,lines,"\n"); for(i=1;i<=n;i++) if(lines[i] ~ /^[[:space:]]*Index[[:space:]]*$/) print NR }' "$tmp/extracted.txt")
[[ "$page" =~ ^[1-9][0-9]*$ ]]
prefix="viv-id-http:003a:002f:002flocalhost:003a$port:002fvivliostyle:002fbook:002ehtml:0023"
jq --argjson page "$page" --arg prefix "$prefix" '{schema_version:1,embedded_fonts:true,internal_links:true,min_internal_links:3,print_index:{first_numbered_page:1,first_label:1,entries:[.entries[]|.+{page:$page}|.destinations|=map($prefix+.)]}}' "$tmp/index-targets.json" > "$tmp/expectations.json"
tar -C "$tmp" -cf "$output" book.pdf expectations.json
