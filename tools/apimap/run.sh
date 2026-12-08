#!/usr/bin/env bash
set -euo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$dir/bin/apimap"

if [[ ! -x "$bin" || "$dir/main.go" -nt "$bin" || "$dir/go.mod" -nt "$bin" ]]; then
  mkdir -p "$dir/bin"
  (cd "$dir" && go build -o "$bin" .)
fi

exec "$bin" "$@"
