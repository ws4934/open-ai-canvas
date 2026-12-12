#!/bin/sh
set -eu

if [ "$(id -u)" = 0 ]; then
    exec su-exec app "$0" "$@"
fi
root="${CANVAS_BACKEND_DATA_DIR:-/data}/system/inspiration-content"
case "$#:${1:-}" in
    0:) exec canvas-inspiration-store update "$root" "${INSPIRATION_CONTENT_REPOSITORY:-ddcat-ai/open-ai-canvas}" ;;
    2:install) exec canvas-inspiration-store install "$root" "$2" ;;
    1:rollback) exec canvas-inspiration-store rollback "$root" ;;
    *) echo 'Usage: canvas-inspiration-update [install <sha256> | rollback]' >&2; exit 2 ;;
esac
