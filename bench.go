// Run with ./bench.sh. The manifest package comes directly from the pinned Go tree.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"pilot/manifest"
)

type rule = manifest.AllowRule
type query struct {
	host string
	port int
}

func upstream(rules []rule, q query) bool {
	for _, r := range rules {
		if r.Matches(q.host, q.port) {
			return true
		}
	}
	return false
}

func once(rules []rule, q query) bool {
	h := strings.TrimSuffix(strings.ToLower(q.host), ".")
	for _, r := range rules {
		if r.MatchesNormalized(h, q.port) {
			return true
		}
	}
	return false
}

// Same algorithm as the Rattle candidate. The pilot only accepts ASCII DNS inputs.
func direct(rules []rule, q query) bool {
	h := strings.TrimSuffix(strings.ToLower(q.host), ".")
	for _, r := range rules {
		if r.Port == 0 {
			if q.port != 80 && q.port != 443 {
				continue
			}
		} else if r.Port != q.port {
			continue
		}
		if r.Wildcard {
			i := len(h) - len(r.Host)
			if i > 0 && h[i-1] == '.' && h[i:] == r.Host {
				return true
			}
		} else if h == r.Host {
			return true
		}
	}
	return false
}

func fixtures(n int) ([]rule, []query) {
	rules := make([]rule, n)
	for i := range rules {
		name := fmt.Sprintf("svc%d.test", i)
		if i%2 == 1 {
			name = "*." + name
		}
		if i%4 == 2 {
			name += ":8443"
		}
		r, err := manifest.ParseAllowRule(name)
		if err != nil {
			panic(err)
		}
		rules[i] = r
	}
	last := rules[n-1]
	hit := last.Host
	if last.Wildcard {
		hit = "cdn." + hit
	}
	qs := []query{
		{"svc0.test", 443}, {"SVC0.TEST.", 80}, {hit, 443}, {strings.ToUpper(hit) + ".", 80},
		{"unlisted.test", 443}, {"UNLISTED.TEST.", 443}, {"evil" + last.Host, 443}, {hit, 22},
	}
	return rules, qs
}

func main() {
	fmt.Println("traffic,rules,sample,engine,queries,ns_per_query")
	for _, n := range []int{1, 16, 128} {
		rules, qs := fixtures(n)
		run("mixed", rules, qs)
		for i := range qs {
			qs[i].host = strings.ToLower(qs[i].host)
		}
		run("lower", rules, qs)
	}
}

func run(traffic string, rules []rule, qs []query) {
	n := len(rules)
	// These extra checks are outside the timed workload.
	checks := append([]query{}, qs...)
	for _, r := range rules {
		for _, host := range []string{r.Host, "a." + r.Host, "a.b." + r.Host, "other" + r.Host, strings.ToUpper(r.Host) + "."} {
			for _, port := range []int{22, 80, 443, 8443} {
				checks = append(checks, query{host, port})
			}
		}
	}
	rounds := 1_000_000 / n
	var fixture bytes.Buffer
	fmt.Fprintln(&fixture, n, len(qs), rounds)
	for _, r := range rules {
		fmt.Fprintln(&fixture, r.Host, r.Port, r.Wildcard)
	}
	for _, q := range checks {
		want := upstream(rules, q)
		if once(rules, q) != want || direct(rules, q) != want {
			panic(fmt.Sprint("Go mismatch ", q))
		}
		fmt.Fprintln(&fixture, q.host, q.port, want)
	}
	if err := os.WriteFile("cases.txt", fixture.Bytes(), 0600); err != nil {
		panic(err)
	}
	fmt.Fprintf(os.Stderr, "%s, %d rules: %d reference decisions\n", traffic, n, len(checks))
	engines := append([]string{"go-upstream", "go-once", "go-direct"}, os.Args[1:]...)
	methods := map[string]func([]rule, query) bool{"go-upstream": upstream, "go-once": once, "go-direct": direct}
	for sample := 0; sample <= 5; sample++ {
		for j := range engines {
			name := engines[(sample+j)%len(engines)]
			var elapsed int64
			if match, ok := methods[name]; ok {
				hits := 0
				start := time.Now()
				for i := 0; i < rounds; i++ {
					for _, q := range qs {
						if match(rules, q) {
							hits++
						}
					}
				}
				elapsed = time.Since(start).Nanoseconds()
				if hits != rounds*4 {
					panic("unexpected Go hit count")
				}
			} else {
				cmd := exec.Command("./" + name)
				cmd.Stderr = os.Stderr
				out, err := cmd.Output()
				if err != nil {
					panic(err)
				}
				elapsed, err = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
				if err != nil || elapsed <= 0 {
					panic("invalid duration")
				}
			}
			if sample > 0 {
				count := rounds * len(qs)
				fmt.Printf("%s,%d,%d,%s,%d,%.2f\n", traffic, n, sample, name, count, float64(elapsed)/float64(count))
			}
		}
	}
}
