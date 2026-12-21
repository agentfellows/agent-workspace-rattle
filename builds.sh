#!/usr/bin/env bash
# Local build observations, with installed toolchains and warm dependency caches.
set -euo pipefail
cd "$(dirname "$0")"
root=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
go version
rustc --version
for i in 0 1 2 3 4 5; do
    echo "sample $i"
    echo "go-control"
    /usr/bin/time -p go build -o "go-$i" "$root/replay/control/main.go"
    echo "rustc-control"
    /usr/bin/time -p "$root/rust-control.sh" session
done
