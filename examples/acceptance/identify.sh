#!/usr/bin/env bash
# Measure the effective trusted Linux publishing environment.
set -euo pipefail
export LC_ALL=C TZ=UTC
export PATH="$(ruby -r rubygems -e 'print Gem.user_dir')/bin:$PATH"
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tool=$(realpath "${1:?bibliomatics binary required}")
renderer=$(realpath "${2:?Vivliostyle executable required}")
image=${BOOKTOOL_PARSER_IMAGE:-booktool-parser:local}
browser=${BOOKTOOL_BROWSER:-chrome@143.0.7499.192}
printf 'source_date_epoch=1767225600\nbrowser=%s\n' "$browser"
go version
go env GOOS GOARCH GOVERSION
ruby --version
asciidoctor --version
node --version
"$renderer" --version
docker image inspect --format '{{.Id}}' "$image"
pdfinfo -v 2>&1
qpdf --version
dpkg-query -W -f='${Package}=${Version}\n' poppler-utils qpdf fonts-dejavu-core
for name in bash go ruby asciidoctor node docker jq qpdf pdfinfo pdftotext pdffonts pdftoppm; do
  printf 'tool=%s\n' "$name"
  sha256sum "$(realpath "$(command -v "$name")")"
done
for font in 'DejaVu Sans' 'DejaVu Sans Mono'; do
  printf 'font=%s\n' "$font"
  sha256sum "$(fc-match -f '%{file}' "$font")"
done
sha256sum "$tool" "$renderer" "$here/package-lock.json"
