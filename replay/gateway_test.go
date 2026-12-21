package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/agentfellows/agent-workspace/internal/gateway"
)

// One independent session per worker. The provider replies in memory.
func BenchmarkMessages(b *testing.B) {
	previous := http.DefaultTransport
	defer func() { http.DefaultTransport = previous }()
	http.DefaultTransport = &provider{model: "claude-haiku-4-5", usage: gateway.Usage{InputTokens: 100, CacheReadInputTokens: 500, OutputTokens: 20}}
	prices := gateway.BuiltinPrices()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		g := gateway.New(gateway.Config{Upstream: &url.URL{Scheme: "http", Host: "fixture.invalid"}, SessionToken: "offline", Prices: prices, AllowedModels: []string{"claude-haiku-4-5"}})
		var calls int64
		for pb.Next() {
			req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"claude-haiku-4-5","messages":[]}`))
			req.Header.Set("x-api-key", "offline")
			w := httptest.NewRecorder()
			g.ServeHTTP(w, req)
			if w.Code != 200 {
				b.Error(w.Code)
				return
			}
			io.Copy(io.Discard, w.Body)
			calls++
		}
		if g.Totals().Tokens != calls*120 {
			b.Error("meter mismatch")
		}
	})
}
