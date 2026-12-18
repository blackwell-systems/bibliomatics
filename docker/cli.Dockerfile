# Bibliomatics CLI with the PDF tools its checks use (Poppler and qpdf).
# Manuscript checks still need a parser: they start the parser image through
# the host's Docker engine, so mount the Docker socket for those commands.
# The binary is the verified release build for the target platform.
#
# The base image digest, the Debian archive snapshot and the package versions
# are pinned, so a published image records exactly which Debian packages it
# contains and where their source is. Change them together, and update
# docker/cli-third-party.txt to match: the build fails if the notice does not
# name the installed versions and the snapshot.
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
ARG TARGETOS
ARG TARGETARCH
ARG VERSION
ARG DEBIAN_SNAPSHOT=20261123T000000Z
RUN printf '%s\n' \
      'Types: deb' "URIs: http://snapshot.debian.org/archive/debian/$DEBIAN_SNAPSHOT" \
      'Suites: bookworm bookworm-updates' 'Components: main' \
      'Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg' '' \
      'Types: deb' "URIs: http://snapshot.debian.org/archive/debian-security/$DEBIAN_SNAPSHOT" \
      'Suites: bookworm-security' 'Components: main' \
      'Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg' \
      > /etc/apt/sources.list.d/debian.sources \
 && apt-get -o Acquire::Check-Valid-Until=false update \
 && apt-get install -y --no-install-recommends \
      poppler-utils=22.12.0-2+deb12u3 qpdf=11.3.0-1+deb12u1 ca-certificates=20250419~deb12u2 \
 && rm -rf /var/lib/apt/lists/*
COPY dist/bibliomatics-${VERSION}-${TARGETOS}-${TARGETARCH} /usr/local/bin/bibliomatics
COPY dist/LICENSE.txt dist/NOTICE.txt dist/GO-LICENSE.txt dist/GO-SOURCE-NOTICES.txt dist/BUILD-INFO.txt /usr/share/doc/bibliomatics/
COPY docker/cli-third-party.txt /usr/share/doc/bibliomatics/THIRD-PARTY-NOTICES.txt
COPY docker/package-licenses.sh /tmp/package-licenses.sh
RUN sh /tmp/package-licenses.sh /usr/share/doc/bibliomatics/THIRD-PARTY-NOTICES.txt "$DEBIAN_SNAPSHOT" \
      > /usr/share/doc/bibliomatics/THIRD-PARTY-PACKAGES.txt \
 && rm /tmp/package-licenses.sh \
 && chmod 0755 /usr/local/bin/bibliomatics && bibliomatics commands >/dev/null \
 && mkdir -m 1777 /home/bibliomatics
# A writable home and cache for any --user, so Poppler's Fontconfig never
# reports "no writable cache directories" (which pdf-verify treats as fatal).
ENV HOME=/home/bibliomatics XDG_CACHE_HOME=/tmp
WORKDIR /work
ENTRYPOINT ["bibliomatics"]
LABEL org.opencontainers.image.title="bibliomatics" \
      org.opencontainers.image.description="Bibliomatics CLI with Poppler and qpdf for PDF verification" \
      org.opencontainers.image.source="https://github.com/blackwell-systems/bibliomatics" \
      org.opencontainers.image.licenses="Apache-2.0 AND (GPL-2.0-only OR GPL-3.0-only) AND LicenseRef-Debian-packages" \
      org.opencontainers.image.base.name="docker.io/library/debian:bookworm-slim" \
      org.opencontainers.image.base.digest="sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e" \
      io.github.blackwell-systems.bibliomatics.third-party-notice="/usr/share/doc/bibliomatics/THIRD-PARTY-NOTICES.txt"
