#!/bin/sh
# Writes THIRD-PARTY-PACKAGES.txt for the CLI image to standard output: every
# installed Debian package with its version, source package and the License
# of the "Files: *" paragraph of its machine-readable copyright file (or a
# pointer to the copyright file when it has none). Fails if the notice given
# as $1 does not name the installed version of each package bibliomatics
# installs, or the archive snapshot given as $2, so the two cannot drift.
set -eu
notice=$1
snapshot=$2
for pkg in poppler-utils qpdf ca-certificates; do
	version=$(dpkg-query -W -f='${Version}' "$pkg")
	if ! grep -qF "$pkg $version " "$notice"; then
		echo "package-licenses: $notice does not name $pkg $version" >&2
		exit 1
	fi
done
if ! grep -qF "snapshot: $snapshot" "$notice"; then
	echo "package-licenses: $notice does not name snapshot $snapshot" >&2
	exit 1
fi
echo "Debian packages in the bibliomatics CLI image (archive snapshot $snapshot)"
echo "package version (source package source version): license"
echo
tab=$(printf '\t')
dpkg-query -W -f='${Package}\t${Version}\t${source:Package}\t${source:Version}\n' | sort |
	while IFS=$tab read -r pkg version src srcversion; do
		copyright=/usr/share/doc/$pkg/copyright
		license=$(awk '
			/^Files:[ \t]*\*[ \t]*$/ { all = 1; next }
			all && /^License:/ { sub(/^License:[ \t]*/, ""); print; exit }
			/^[ \t]*$/ { all = 0 }
		' "$copyright" 2>/dev/null || true)
		if [ -z "$license" ]; then
			license="see $copyright"
		fi
		printf '%s %s (%s %s): %s\n' "$pkg" "$version" "$src" "$srcversion" "$license"
	done
