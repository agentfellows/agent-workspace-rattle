#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C
# Five recorded samples per traffic, rule count and implementation.
sort -t, -k1,1 -k2,2n -k4,4 -k6,6n "$1" | awk -F, '
BEGIN { print "traffic,rules,engine,median_ns_per_query" }
$1=="traffic" {next}
{
    key=$1 "," $2 "," $4
    if (++counts[key] == 3) print key "," $6
}
END {for (k in counts) if (counts[k]!=5) exit 1}'
