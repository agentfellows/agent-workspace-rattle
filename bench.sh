#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root=$PWD
aw=${AW_SRC:-../agent-workspace}
rev=5b032ac788bffce2f275b263ba9032dc77ab727a
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/manifest"
git -C "$aw" show "$rev:internal/manifest/network.go" > "$work/manifest/network.go"
# Isolate the cost of repeated normalization. Leave the original method intact.
sed -n '/^func (r AllowRule) Matches(/,$p' "$work/manifest/network.go" |
    sed -e 's/) Matches(/) MatchesNormalized(/' -e '/host = strings.TrimSuffix/d' > "$work/method"
cat "$work/method" >> "$work/manifest/network.go"
cp bench.go "$work/"
printf 'module pilot\n\ngo 1.26.0\n' > "$work/go.mod"
cd "$work"
go version >&2
go build -o driver .
case "${1:-go}" in
    go) ./driver ;;
    rustc)
        "$root/rust-control.sh" main
        ./driver rustc-control ;;
    rattle)
        if [[ $(uname -sm) != "Linux x86_64" ]] || ! grep -qw avx2 /proc/cpuinfo; then
            echo "Rattle requires x86-64 Linux with AVX2." >&2
            exit 1
        fi
        (cd "$root" && bazel build //:matcher >&2)
        cp "$root/bazel-bin/matcher" ./rattle
        ./driver rattle ;;
    *) echo "Usage: ./bench.sh [go|rustc|rattle]" >&2; exit 2 ;;
esac
