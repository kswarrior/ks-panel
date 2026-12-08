#!/usr/bin/env bash
set -euo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$dir/target/release/pagemap"

if [[ ! -x "$bin" ]]; then
  cargo build --release --quiet --manifest-path "$dir/Cargo.toml" >&2
fi

exec "$bin" "$@"
