FROM klakegg/hugo:latest

COPY [".", "/src/"]
COPY entrypoint.sh /usr/local/bin/mythic-docs-entrypoint
HEALTHCHECK --interval=30s --timeout=10s --retries=5 --start-period=5s \
  CMD wget -nv -t1 -O /dev/null http://127.0.0.1:${DOCUMENTATION_PORT:-8090}/docs/ || exit 1

RUN hugo new site mythic_docs

ENTRYPOINT ["/bin/sh", "/usr/local/bin/mythic-docs-entrypoint"]
