# Agent Workspace × Rattle

An experimental implementation of selected [Agent Workspace](https://github.com/agentfellows/agent-workspace) policy and accounting functions using [Anthropic's Rattle](https://github.com/anthropics/rattle). The repository contains an offline session replay, a network rule matcher, two checked functional contracts, Go and Rust comparison programs, and raw benchmark results.

## Native Rattle results · 20 December 2026

On a Hetzner CCX43 running Ubuntu 26.04 x86-64 with 16 dedicated AMD EPYC vCPUs, Rattle replayed 10,000 synthetic events in **5.425 ms**, compared with **11.384 ms** for the matched Go control. That is 2.10× the throughput on this fixture. The original Go gateway supplied expected decisions outside the timer. This measures offline parsing, admission, accounting and ledger formatting, with process startup included. It cannot predict a production session's speed.

| Median of five timed runs | Go control | Rust control | Native Rattle |
|---|---:|---:|---:|
| One process, 10,000 events | 11.384 ms | 8.081 ms | 5.425 ms |
| One process, events/s | 878,454 | 1,237,483 | 1,843,192 |
| Four processes, aggregate events/s | 3,289,603 | 4,831,938 | 7,181,131 |
| One process, peak resident memory | 5.32 MiB | 2.56 MiB | 2.51 MiB |
| Executable bytes, as built | 2,557,951 | 4,538,448 | 236,632 |

The [Rattle comparison](results/linux-20261220T200546Z/session-rattle.csv) supplies the Go and Rattle columns. The [Rust comparison](results/linux-20261220T200546Z/session-rustc.csv) had its own Go baseline of 11.604 ms. All three ran on the same host. Parsing strategies, output buffering, runtime startup, linking and debug symbols may affect the figures. Each sample is short. The four processes replay independent sessions, with no concurrent calls inside a session.

The [network check](results/linux-20261220T200546Z/medians-rattle.csv) tells a different story. With 128 lowercase rules, upstream Go took 1,800.95 ns per lookup, optimized Go took 119.66 ns and native Rattle took 131.10 ns. On mixed traffic optimized Go and Rattle were close at 132.62 and 131.03 ns. Prioritize the Go optimization for the existing product. Evaluate Rattle for its ability to check small policy contracts.

### What was checked

- The native binaries matched the Go reference on 5,848 network cases including repeats, the sample ledger, boundary fixtures and every row of the 10,000-event trace. See the [run log](results/linux-20261220T200546Z/run.log) and [native ledger](results/linux-20261220T200546Z/native.ledger).
- Rattle checked two explicit total functions. A zero rule port permits only 80 or 443 and an explicit port permits exactly itself. A zero token limit is unlimited and a positive cap is exhausted at or above the cap. Hostname semantics, session transitions and cost calculations have no equivalent functional proof here.
- The [initial attempt](results/linux-20261220T200546Z/initial-attempt.log) needed a proof tactic. Enabling [the default tactic](proofs/Lib.antt) let both targets [build with proof checking](results/linux-20261220T200546Z/proof.log). That retry took 129 seconds including library checks and cached work. It is not a clean build timing. The [bootstrap](results/linux-20261220T200546Z/bootstrap.log) took about 2 hours 24 minutes and produced identical stages 4 and 5. The compiler itself remains trusted.
- Run `./linux-run.sh` with the prerequisites below to reproduce. The [source and binary hashes](results/linux-20261220T200546Z/hashes.txt) identify the exact build. The compiler, executable archives and build caches are excluded from version control.

## Session replay

Run `./replay.sh rustc` to replay [this manifest](examples/session.yaml) and [trace](examples/session.trace). The script compiles the pinned Go reference in a temporary directory and compares each output row with the [session candidate](src/session.rt). The first run needs the Go dependencies or a populated module cache. See the checkout instructions below.

The [example ledger](examples/session.ledger) shows why a session with a 100-token budget can reach 105 tokens. The first call consumes 40 tokens and the second adds 65. The gateway admits the second call because the prior total is below the limit. It blocks the third. Cache reads count toward dollars only. Output columns are sequence, elapsed milliseconds, action, outcome, cumulative accepted requests, charged tokens and cost in billionths of a US dollar.

| Input after elapsed milliseconds | Meaning |
|---|---|
| `net HOST PORT` | Check an ASCII hostname or IP literal against network policy |
| `call MODEL INPUT OUTPUT READ WRITE5M WRITE1H` | Attempt a model call with an immediate synthetic reply |
| `revoke` | Stop admitting requests for this replay |

Use nondecreasing integer timestamps and nonnegative usage counts up to one billion per field. Use `./replay.sh rustc examples/session.yaml examples/session.trace` to substitute another file pair. The default checkout is `../agent-workspace`. Relative paths are resolved from this project.

### What runs where

The [reference adapter](replay/main.go) uses upstream YAML validation, rule parsing, model rates, IP classification, edge policy and the actual Go gateway with an in-memory HTTP transport. It supplies normalized inputs and rates to the candidate. The candidate makes its own admission, token, pricing, expiry and network decisions. The adapter maps revocation to gateway idle and applies the same terminal state to network checks. The emitted text ledger is a replay format. The project does not launch agents, isolate processes, proxy live traffic, implement streaming, persist SQLite events or model overlapping requests within one session.

The Linux proof run checked the two contracts described above. The local Rust control removes those annotations.

### Measurements on Apple M5 Pro, ARM64 macOS

`./replay.sh rustc --bench` checks the 12-event example, exact limits, cache-only charges, invalid input and revocation. It compares two replay implementations against upstream for all 10,000 events in a separate synthetic session. Each group of five events has two network checks, one rejected model and two accepted calls. The replay programs read the same normalized file and emit the same ledger. Measurements include process startup, parsing, accounting and formatting to the null device. Five samples follow a warm-up with alternating order.

| [Replay measurements](results/session.csv) | Go control | Rust control |
|---|---:|---:|
| One process, median elapsed for 10,000 events | 8.76 ms | 7.98 ms |
| One process, median events/s | 1.14 million | 1.25 million |
| Four independent processes, median aggregate events/s | 1.72 million | 1.79 million |
| One process, median peak resident memory | 7.28 MiB | 2.16 MiB |
| Executable size without extra stripping | 2,498,834 B | 502,912 B |
| [Warm build command](results/builds.txt), median | 0.08 s | 0.18 s |

The [Go control](replay/control/main.go) is a purpose-built replay program. Both controls skip YAML and HTTP processing. Go splits the input into a slice of fields up front while Rust iterates lazily, which affects memory. The build commands in `./builds.sh` have different caching behavior. Go reuses cached compilation and Rust recompiles the source including a small preparation script. Results describe these programs and build commands only.

`./replay.sh gateway` measures the [upstream Go gateway separately](results/gateway.txt). Median throughput was about 88,300 requests/s with one worker and 148,400 requests/s with four independent sessions. Each synthetic request includes HTTP test setup, a JSON reply, token metering and pricing. No sockets, remote model latency or persistent ledger writes are involved. There is no equivalent Rattle HTTP benchmark yet.

## Network matcher experiment

This experiment asks whether a small piece of Agent Workspace's network policy is a good candidate for formal verification. It measures the hostname and port scan in [Policy.Check](https://github.com/agentfellows/agent-workspace/blob/5b032ac788bffce2f275b263ba9032dc77ab727a/internal/edge/policy.go) using the original [AllowRule.Matches](https://github.com/agentfellows/agent-workspace/blob/5b032ac788bffce2f275b263ba9032dc77ab727a/internal/manifest/network.go#L64-L77). The Go checkout stays untouched.

**Recommendation** — Keep the runtime in Go. First test whether verifying the policy is worth the engineering effort. A small Go change already removes much of the cost of long scans on this workload. Even with 128 rules the absolute saving is about 1.4–2.1 µs per lookup. Measure the proxy under realistic traffic before drawing conclusions about session latency.

## Results on ARM64 macOS

Median nanoseconds per lookup over five samples, with Go 1.27.1 and rustc 1.96.0. See [raw samples](results/local.csv). Lower is faster.

| Traffic | Rules | Upstream Go | Go normalize once | Go direct suffix | rustc control |
|---|---:|---:|---:|---:|---:|
| Lowercase | 1 | 11.19 | 11.08 | 10.46 | 14.93 |
| Lowercase | 16 | 186.02 | 67.94 | 20.61 | 20.96 |
| Lowercase | 128 | 1511.39 | 410.10 | 77.96 | 64.98 |
| Mixed | 1 | 18.25 | 17.47 | 16.93 | 14.63 |
| Mixed | 16 | 275.78 | 75.87 | 27.96 | 21.36 |
| Mixed | 128 | 2215.14 | 426.82 | 86.30 | 66.49 |

[src/network.rt](src/network.rt) uses the [Rust dialect](https://github.com/anthropics/rattle/blob/main/rattle/tests/dialect/README.md). The rustc control strips the dialect declaration, totality annotation and postcondition from a temporary copy. It checks the executable logic only.

## Method

- The driver loads the pinned Go source from git. It derives a second method by moving lowercasing and removal of one trailing dot outside the scan. The third Go version also compares the wildcard suffix directly and checks the preceding dot, avoiding construction of a dotted suffix. That third version is the algorithmic control for Rattle.
- Eight synthetic queries per batch cover first and last hits, misses, a near suffix and a rejected port. Half match. Three use uppercase letters in the mixed batch. Half the rules are wildcards in the larger lists. Query order is fixed and repetitive. Each engine warms up once, then the driver rotates their order over five recorded samples. Timers exclude startup, parsing, file IO and validation. The Go loop uses a function value and the candidate uses black_box, so small differences include harness overhead.
- Each candidate must agree with upstream on 2,924 checks per traffic profile, including repeated cases, before timing. Cases include nested subdomains, apexes, suffix boundaries and explicit ports. Hit counts are checked again after timing.
- Scope is pre-parsed rules and ASCII DNS names. No IP filtering, DNS resolution, dialing, proxying, sandbox startup, model calls or cross-language invocation is timed. The candidate uses ASCII casing while upstream supports Unicode. This is a research fixture and should never replace the full policy.

## Reproduce

Use Go 1.26+ and Git with a checkout of [Agent Workspace](https://github.com/agentfellows/agent-workspace) containing commit `5b032ac788bffce2f275b263ba9032dc77ab727a`. It defaults to `../agent-workspace`. Set `AW_SRC` to select another checkout.

```sh
git clone https://github.com/agentfellows/agent-workspace.git ../agent-workspace
./bench.sh go > results/go.csv
./bench.sh rustc > results/control.csv  # optional, needs a Rust 2024 compiler
./medians.sh results/control.csv
./replay.sh rustc --bench
```

### Reproducing the Rattle run on x86-64 Linux

Follow the [official setup and bootstrap guide](https://github.com/anthropics/rattle/blob/main/rattle/README.md) for AVX2, Bazelisk, gcc, rustup and the remaining prerequisites. Upstream estimates 32 GiB RAM and four to six hours for a source bootstrap on 12 cores. From this directory, the intended commands are

```sh
git clone https://github.com/anthropics/rattle.git toolchain
git -C toolchain checkout --detach 3237c1496bb7566637d2bacf51c67d8c984d4e56
(cd toolchain/antt && rustup target add x86_64-unknown-linux-musl)
(cd toolchain/rattle && ./bootstrap.sh)
./bench.sh rattle > results/linux.csv
./medians.sh results/linux.csv
```

The Bazel target requests O3 with normal proof checking. Compare only rows produced on the same Linux host. [Anthropic describes Rattle as a research preview](https://github.com/anthropics/rattle#readme) and advises against production use.
