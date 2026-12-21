#!/usr/bin/env bash
set -euo pipefail
src=$(cd "$(dirname "$0")/src" && pwd)
for module in network "$1"; do
    sed -e '/^#!\[dialect(Rust)\]/d' -e '/^#\[total\]/d' -e '/^    ensures /d' \
        "$src/$module.rt" > "$module.rs"
done
rustc --version >&2
rustc --edition 2024 -O -C overflow-checks=yes "$1.rs" -o rustc-control
