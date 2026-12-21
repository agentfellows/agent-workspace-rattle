#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root=$PWD
aw=${AW_SRC:-../agent-workspace}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -C "$aw" archive 5b032ac788bffce2f275b263ba9032dc77ab727a go.mod go.sum internal | tar -xf - -C "$work"
cp replay/main.go "$work/"
(cd "$work" && go build -o oracle main.go)
if [[ ${1:-} == gateway ]]; then
    cp replay/gateway_test.go "$work/"
    cd "$work"
    exec_args=(-run=^$ -bench=BenchmarkMessages -cpu=1,4 -count=5 -benchtime=300ms)
    go test "${exec_args[@]}" main.go gateway_test.go
    exit
fi
case ${1:-rustc} in
  rustc) (cd "$work" && "$root/rust-control.sh" session && mv rustc-control candidate) ;;
  rattle) bazel build //:session >&2; cp bazel-bin/session "$work/candidate" ;;
  *) echo "usage: ./replay.sh gateway OR ./replay.sh rustc|rattle [--bench | manifest trace]" >&2; exit 2 ;;
esac
if [[ ${2:-} == --bench ]]; then
    (cd "$work" && go build -o control "$root/replay/control/main.go" && go build -o measure "$root/replay/measure/main.go" && bash "$root/replay/check.sh" "$root" "$1")
    exit
fi
manifest=${2:-examples/session.yaml}
trace=${3:-examples/session.trace}
[[ $manifest = /* ]] || manifest="$root/$manifest"
[[ $trace = /* ]] || trace="$root/$trace"
cd "$work"
./oracle "$manifest" "$trace" > expected
./candidate > actual
diff -u expected actual >&2
cat actual
