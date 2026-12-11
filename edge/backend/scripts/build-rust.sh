#!/usr/bin/env bash
# Builds the static Rust library linked into ksedge.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CRATE="$HERE/../rust/ksedge-ffi"

if ! command -v cargo >/dev/null 2>&1; then
    echo "[build-rust] ERR cargo is required to build ksedge" >&2
    exit 1
fi

echo "[build-rust] cargo build --release ($CRATE)"
cargo build --manifest-path "$CRATE/Cargo.toml" --release --locked
echo "[build-rust] OK -> $CRATE/target/release/libksedge_ffi.a"
