# Bibliomatics CLI with the PDF tools its checks use (Poppler and qpdf).
# Manuscript checks still need a parser: they start the parser image through
# the host's Docker engine, so mount the Docker socket for those commands.
# The binary is the verified release build for the target platform.
FROM debian:bookworm-slim
ARG TARGETOS
ARG TARGETARCH
ARG VERSION
RUN apt-get update \
 && apt-get install -y --no-install-recommends poppler-utils qpdf ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY dist/bibliomatics-${VERSION}-${TARGETOS}-${TARGETARCH} /usr/local/bin/bibliomatics
COPY dist/LICENSE.txt dist/GO-LICENSE.txt dist/GO-SOURCE-NOTICES.txt dist/BUILD-INFO.txt /usr/share/doc/bibliomatics/
RUN chmod 0755 /usr/local/bin/bibliomatics && bibliomatics commands >/dev/null \
 && mkdir -m 1777 /home/bibliomatics
# A writable home and cache for any --user, so Poppler's Fontconfig never
# reports "no writable cache directories" (which pdf-verify treats as fatal).
ENV HOME=/home/bibliomatics XDG_CACHE_HOME=/tmp
WORKDIR /work
ENTRYPOINT ["bibliomatics"]
LABEL org.opencontainers.image.title="bibliomatics" \
      org.opencontainers.image.description="Bibliomatics CLI with Poppler and qpdf for PDF verification" \
      org.opencontainers.image.source="https://github.com/blackwell-systems/bibliomatics" \
      org.opencontainers.image.licenses="Apache-2.0"
