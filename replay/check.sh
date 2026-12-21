#!/usr/bin/env bash
# Called from replay.sh in a private temporary directory.
set -euo pipefail
root=$1
engine=$2
verify() {
    ./oracle "$1" "$2" > expected
    ./candidate > actual
    ./control > baseline
    diff -u expected actual >&2
    diff -u expected baseline >&2
}
verify "$root/examples/session.yaml" "$root/examples/session.trace"
diff -u "$root/examples/session.ledger" expected >&2
cat > test.yaml <<'YAML'
version: 1
name: boundary
duration: 1m
budget: {tokens: 10}
YAML
cat > test.trace <<'TRACE'
0 call unknown 0 0 9999 0 0
1 call unknown 2 3 0 2 3
2 call unknown 1 0 0 0 0
3 revoke
4 call unknown 1 0 0 0 0
TRACE
verify test.yaml test.trace
grep -q '^3 2 call tokens 2 10 ' actual
grep -q '^5 4 call revoked 2 10 ' actual
sed 's/tokens: 10/cost_usd: 0.000001/' test.yaml > cost.yaml
verify cost.yaml test.trace
grep -q '^2 1 call cost 1 0 ' actual
echo '0 call bad -1 0 0 0 0' > bad.trace
if ./oracle test.yaml bad.trace >/dev/null 2>&1; then exit 1; fi
echo 'version: 999' > bad.yaml
if ./oracle bad.yaml test.trace >/dev/null 2>&1; then exit 1; fi
sed '/^budget:/,$d' "$root/examples/session.yaml" > load.yaml
awk 'BEGIN {for(i=0;i<10000;i++) {
 if(i%5==0) print i,"net registry.npmjs.org 443"
 else if(i%5==1) print i,"net blocked.test 443"
 else if(i%5==2) print i,"call other 1 1 0 0 0"
 else print i,"call claude-haiku-4-5",i%47,i%9,i%73,i%7,i%3
}}' > load.trace
verify load.yaml load.trace
grep -q '^10000 9999 call consumed 4000 ' actual
echo "All replay checks passed. Timing 10,000 events per process." >&2
./measure "$engine"
