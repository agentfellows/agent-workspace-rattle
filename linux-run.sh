#!/usr/bin/env bash
# Run as an unprivileged user with Go, rustup, Bazelisk (bazel) and build tools installed.
set -euo pipefail
cd "$(dirname "$0")"
if [[ $(uname -sm) != "Linux x86_64" ]] || ! grep -qw avx2 /proc/cpuinfo; then
    echo "Rattle requires x86-64 Linux with AVX2." >&2
    exit 1
fi
for tool in git gcc go rustup bazel; do command -v "$tool" >/dev/null || { echo "Missing $tool" >&2; exit 1; }; done
out="results/linux-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$out"
exec > >(tee "$out/run.log") 2>&1
trap 'echo "Failed at line $LINENO. See $out/run.log" >&2' ERR
lscpu
free -h
df -h .
go version
rustc --version
export AW_SRC="${AW_SRC:-$PWD/../agent-workspace}"
if [[ ! -d "$AW_SRC" ]]; then
    git clone https://github.com/agentfellows/agent-workspace.git "$AW_SRC"
fi
git -C "$AW_SRC" cat-file -e 5b032ac788bffce2f275b263ba9032dc77ab727a^{commit}
rev=3237c1496bb7566637d2bacf51c67d8c984d4e56
if [[ ! -d toolchain ]]; then
    git clone https://github.com/anthropics/rattle.git toolchain
    git -C toolchain checkout --detach "$rev"
fi
[[ $(git -C toolchain rev-parse HEAD) = "$rev" ]] || { echo "Unexpected Rattle revision"; exit 1; }
if [[ ! -x toolchain/rattle/build/rattle ]]; then
    (cd toolchain/antt && rustup target add x86_64-unknown-linux-musl)
    (cd toolchain/rattle && time ./bootstrap.sh)
fi
time bazel build //:matcher //:session
for engine in rustc rattle; do
    ./bench.sh "$engine" > "$out/matcher-$engine.csv"
    ./medians.sh "$out/matcher-$engine.csv" > "$out/medians-$engine.csv"
    ./replay.sh "$engine" --bench > "$out/session-$engine.csv"
done
./replay.sh gateway > "$out/gateway.txt"
echo "Completed $out"
