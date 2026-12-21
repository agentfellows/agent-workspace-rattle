// Matched-work Go control for session.rt. The full upstream gateway is
// separately exercised by the oracle, outside the timed region.
package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

func main() {
	b, err := os.ReadFile("session.txt")
	if err != nil {
		panic(err)
	}
	fields := strings.Fields(string(b))
	next := func() string { v := fields[0]; fields = fields[1:]; return v }
	num := func() uint64 {
		n, e := strconv.ParseUint(next(), 10, 64)
		if e != nil {
			panic(e)
		}
		return n
	}
	real := func() float64 {
		n, e := strconv.ParseFloat(next(), 64)
		if e != nil {
			panic(e)
		}
		return n
	}
	deadline, cap, costCap, all := num(), num(), real(), next() == "true"
	models := make([]string, num())
	for i := range models {
		models[i] = next()
	}
	type rule struct {
		host string
		port uint64
		wild bool
	}
	rules := make([]rule, num())
	for i := range rules {
		rules[i] = rule{next(), num(), next() == "true"}
	}
	var requests, tokens uint64
	cost := 0.0
	revoked := false
	for seq := 1; len(fields) > 0; seq++ {
		t, action := num(), next()
		reason := ""
		if revoked {
			reason = "revoked"
		} else if t >= deadline {
			reason = "expired"
		}
		switch action {
		case "revoke":
			revoked = true
			reason = "revoked"
		case "net":
			host, port, literal := next(), num(), next() == "true"
			if reason != "" {
				break
			}
			if literal {
				reason = "ip_literal"
				break
			}
			if all {
				reason = "allow"
				break
			}
			h := strings.TrimSuffix(strings.ToLower(host), ".")
			reason = "not_allowed"
			for _, r := range rules {
				if (r.port == 0 && port != 80 && port != 443) || (r.port != 0 && r.port != port) {
					continue
				}
				i := len(h) - len(r.host)
				if (!r.wild && h == r.host) || (r.wild && i > 0 && h[i-1] == '.' && h[i:] == r.host) {
					reason = "allow"
					break
				}
			}
		case "call":
			model := next()
			var u [5]uint64
			var rates [5]float64
			for i := range u {
				u[i] = num()
			}
			for i := range rates {
				rates[i] = real()
			}
			switch {
			case reason != "":
			case cap > 0 && tokens >= cap:
				reason = "tokens"
			case costCap > 0 && cost >= costCap:
				reason = "cost"
			case len(models) > 0 && !slices.Contains(models, model):
				reason = "model"
			default:
				tokens += u[0] + u[1] + u[3] + u[4]
				price := 0.0
				for i, v := range u {
					price += float64(v) * rates[i] / 1e6
				}
				cost += price
				requests++
				reason = "consumed"
			}
		default:
			panic(action)
		}
		fmt.Println(seq, t/1000000, action, reason, requests, tokens, uint64(math.Round(cost*1e9)))
	}
}
