// Offline oracle. Build inside the pinned upstream module using replay.sh.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/agentfellows/agent-workspace/internal/edge"
	"github.com/agentfellows/agent-workspace/internal/gateway"
	"github.com/agentfellows/agent-workspace/internal/manifest"
)

// The real reverse proxy calls this transport. No sockets or credentials.
type provider struct {
	model string
	usage gateway.Usage
}

func (p *provider) RoundTrip(r *http.Request) (*http.Response, error) {
	b, err := json.Marshal(map[string]any{"model": p.model, "usage": p.usage})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
}
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func number(s string, max int64) int64 {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n < 0 || n > max {
		check(fmt.Errorf("out of range: %q", s))
	}
	return n
}
func main() {
	data, e := os.ReadFile(os.Args[1])
	check(e)
	m, e := manifest.Parse(data)
	check(e)
	policy, e := edge.NewPolicy(m.Network.Egress, m.Network.Allow)
	check(e)
	f, e := os.Open(os.Args[2])
	check(e)
	defer f.Close()
	input, e := os.Create("session.txt")
	check(e)
	models := m.Agent.AllowedModels()
	for _, s := range models {
		if len(strings.Fields(s)) != 1 || strings.TrimSpace(s) != s {
			check(fmt.Errorf("model name must be one word"))
		}
	}
	deadline := m.Duration.Nanoseconds()
	fmt.Fprintln(input, deadline, m.Budget.Tokens, m.Budget.CostUSD, policy.AllowAll, len(models), strings.Join(models, " "), len(policy.Rules))
	for _, r := range policy.Rules {
		fmt.Fprintln(input, r.Host, r.Port, r.Wildcard)
	}
	p := &provider{}
	http.DefaultTransport = p
	now := time.Unix(0, 0)
	g := gateway.New(gateway.Config{Upstream: &url.URL{Scheme: "http", Host: "fixture.invalid"}, SessionToken: "offline", AllowedModels: models, TokenBudget: m.Budget.Tokens, CostBudget: m.Budget.CostUSD, ExpiresAt: now.Add(m.Duration.Duration), Now: func() time.Time { return now }})
	revoked := false
	s := bufio.NewScanner(f)
	seq := 0
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) < 2 {
			check(fmt.Errorf("missing action"))
		}
		t := number(fields[0], math.MaxInt64/1000000) * 1e6
		if t < now.UnixNano() {
			check(fmt.Errorf("trace timestamps must increase or stay equal"))
		}
		now = time.Unix(0, t)
		seq++
		action := fields[1]
		fmt.Fprint(input, t, " ", action, " ")
		result := ""
		switch {
		case action == "revoke" && len(fields) == 2:
			revoked = true
			g.Idle()
			result = "revoked"
		case action == "net" && len(fields) == 4:
			host := fields[2]
			port := int(number(fields[3], 65535))
			if port == 0 || strings.ContainsFunc(host, func(r rune) bool { return r > 127 }) {
				check(fmt.Errorf("expected ASCII host and nonzero port"))
			}
			fmt.Fprint(input, host, " ", port, " ", net.ParseIP(host) != nil)
			result = policy.Check(host, port)
			if result == "" {
				result = "allow"
			}
			if revoked {
				result = "revoked"
			} else if t >= deadline {
				result = "expired"
			}
		case action == "call" && len(fields) == 8:
			p.model = fields[2]
			var v [5]int64
			for i, x := range fields[3:] {
				v[i] = number(x, 1_000_000_000)
			}
			p.usage = gateway.Usage{InputTokens: v[0], OutputTokens: v[1], CacheReadInputTokens: v[2], CacheCreationInputTokens: v[3] + v[4], CacheCreation: &gateway.CacheCreation{Ephemeral5m: v[3], Ephemeral1h: v[4]}}
			r, _ := gateway.BuiltinPrices().RatesFor(p.model)
			fmt.Fprint(input, p.model, " ", v[0], v[1], v[2], v[3], v[4], r.Input, r.Output, r.CacheRead, r.CacheWrite5m, r.CacheWrite1h)
			body, e := json.Marshal(map[string]string{"model": p.model})
			check(e)
			req := httptest.NewRequest("POST", "/v1/messages", bytes.NewReader(body))
			req.Header.Set("x-api-key", "offline")
			w := httptest.NewRecorder()
			g.ServeHTTP(w, req)
			switch {
			case w.Code == 200:
				result = "consumed"
			case w.Code != 403:
				check(fmt.Errorf("unexpected response %d: %s", w.Code, w.Body))
			case revoked:
				result = "revoked"
			case strings.Contains(w.Body.String(), "session expired"):
				result = "expired"
			case strings.Contains(w.Body.String(), "token budget exhausted"):
				result = "tokens"
			case strings.Contains(w.Body.String(), "cost budget exhausted"):
				result = "cost"
			case strings.Contains(w.Body.String(), "is not allowed"):
				result = "model"
			default:
				check(fmt.Errorf("unknown rejection: %s", w.Body))
			}
		default:
			check(fmt.Errorf("invalid trace row: %s", s.Text()))
		}
		fmt.Fprintln(input)
		totals := g.Totals()
		fmt.Println(seq, t/1e6, action, result, totals.Requests, totals.Tokens, int64(math.Round(totals.CostUSD*1e9)))
	}
	check(s.Err())
	check(input.Close())
}
