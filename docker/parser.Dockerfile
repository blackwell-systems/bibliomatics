# Bibliomatics parser image: Ruby and Asciidoctor, for `--parser-image`.
# The CLI runs it with no network, a read-only root, dropped capabilities and
# the invoking user's UID; it needs no entrypoint or extra packages.
FROM ruby:3.3-slim@sha256:cda9dadf8f3f78c2e0021dc2932170ddf461ff1269ab96e0f931320a315c7b7c
RUN gem install asciidoctor -v 2.0.23 --no-document
LABEL org.opencontainers.image.title="bibliomatics-parser" \
      org.opencontainers.image.description="Asciidoctor 2.0.23 parser image for Bibliomatics manuscript checks" \
      org.opencontainers.image.source="https://github.com/blackwell-systems/bibliomatics" \
      org.opencontainers.image.licenses="Apache-2.0"
