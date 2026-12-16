package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func TestExpectedVerdict(t *testing.T) {
	for _, c := range scenarios() {
		t.Run(c.id, func(t *testing.T) {
			r := adrintent.LiveReport{
				Verdict: c.want,
				Items:   []adrintent.LiveDecision{{Key: "item1", Text: c.decision, Verdict: c.dryVerdict("item1")}},
				Scope:   adrintent.LiveDecision{Key: "effective_scope", Verdict: c.dryVerdict("effective_scope")},
			}
			if err := c.checkVerdict(r); err != nil {
				t.Fatal(err)
			}
			for _, v := range []string{"yes", "no", "unresolved"} {
				if v == c.want {
					continue
				}
				r.Verdict = v
				if c.checkVerdict(r) == nil {
					t.Fatalf("accepted %s instead of %s", v, c.want)
				}
			}
			if c.want == "unresolved" {
				return
			}
			r.Verdict = c.want
			r.Items[0].Verdict, r.Scope.Verdict = r.Scope.Verdict, r.Items[0].Verdict
			if c.want == "yes" {
				r.Scope.Verdict = "no"
			}
			if c.checkVerdict(r) == nil {
				t.Fatal("unexpected evidence accepted")
			}
			// 限定超過・撤回の実測を含め、負例は両方 NO でもよい。
			if c.want == "no" {
				r.Items[0].Verdict, r.Scope.Verdict = "no", "no"
				if err := c.checkVerdict(r); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestHistoryMustMatchAllTurns(t *testing.T) {
	c := scenarios()[4]
	h := adrintent.History{}
	for i, turn := range c.turns {
		appendRecord(&h, string(rune('a'+i)), "", "user", turn.user, "input")
		appendRecord(&h, string(rune('A'+i)), "", "assistant", turn.assistant, "output")
	}
	if err := c.match(h.Messages); err != nil {
		t.Fatal(err)
	}
	if c.match(h.Messages[:2]) == nil {
		t.Fatal("truncated history accepted")
	}
	for _, change := range []func(*adrintent.Message){
		func(m *adrintent.Message) { m.Text += "x" },
		func(m *adrintent.Message) { m.Role = "assistant" },
		func(m *adrintent.Message) { m.ID = h.Messages[0].ID },
		func(m *adrintent.Message) { m.Number++ },
	} {
		altered := append([]adrintent.Message(nil), h.Messages...)
		change(&altered[2])
		if c.match(altered) == nil {
			t.Fatal("altered history accepted")
		}
	}
}

func submit(g *decisionGate, path string, body []byte) int {
	method := http.MethodPost
	if path == "/health" {
		method = "GET"
	}
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(body)))
	return rec.Code
}

func TestPreflightAndSendBoundary(t *testing.T) {
	cases := scenarios()
	if err := preflight(cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if preflight(append(cases[:i:i], cases[i+1:]...)) == nil {
			t.Fatalf("accepted missing case %s", c.id)
		}
	}
	if preflight(append(cases, cases[0])) == nil {
		t.Fatal("duplicate accepted")
	}
	for _, provider := range []string{"gemini", "openai"} {
		for _, c := range cases {
			g := &decisionGate{c: c, provider: provider, dry: true}
			if c.id == "missing" {
				if submit(g, "/health", nil) != 403 || !g.stopped {
					t.Fatal("missing history reached bridge")
				}
				continue
			}
			if c.id == "unavailable" {
				if submit(g, "/health", nil) != 503 {
					t.Fatal("missing unavailable control")
				}
				continue
			}
			g.expected = c.payloads(provider)
			if submit(g, "/health", nil) != 200 {
				t.Fatal("health")
			}
			for _, b := range g.expected {
				if submit(g, "/v1/systemone", b) != 200 {
					t.Fatal("approved synthetic body rejected")
				}
			}
			if submit(g, "/v1/systemone", g.expected[1]) != 403 || !g.stopped || g.posts != 2 || g.forwarded != 0 {
				t.Fatal("send limit")
			}
			bad := &decisionGate{c: c, provider: provider, dry: true, expected: g.expected}
			submit(bad, "/health", nil)
			if submit(bad, "/v1/systemone", []byte("{}")) != 403 || submit(bad, "/v1/systemone", g.expected[0]) != 403 || bad.posts != 0 {
				t.Fatal("unexpected request or retry accepted")
			}
		}
	}
}

func TestMissingAndPartialUsage(t *testing.T) {
	g := decisionGate{c: scenarios()[0], provider: "gemini", health: 1, posts: 2, forwarded: 2}
	r := adrintent.LiveReport{Mode: "live", Provider: g.provider, Model: model(g.provider), Verdict: "yes", Requests: 2, Queries: 2, Usage: adrintent.Usage{InputTokens: 100, EstimatedInputUSD: 0.00001}}
	for _, n := range []int{0, 1, 2} {
		r.Usage.RequestsMeasured = n
		if (g.check(r) == nil) != (n == 2) {
			t.Fatalf("measured %d", n)
		}
	}
	r.Usage.EstimatedInputUSD *= 2
	if g.check(r) == nil {
		t.Fatal("incorrect input cost accepted")
	}
}

func TestUnavailableReport(t *testing.T) {
	var c scenario
	for _, tc := range scenarios() {
		if tc.id == "unavailable" {
			c = tc
		}
	}
	g := decisionGate{c: c, dry: true, health: 1, provider: "gemini"}
	valid := func() adrintent.LiveReport {
		return adrintent.LiveReport{Mode: "live", Provider: g.provider, Model: model(g.provider), Verdict: "unresolved", Reason: "HTTP 503",
			Items: []adrintent.LiveDecision{{Key: "item1", Text: c.decision, Verdict: "unresolved"}},
			Scope: adrintent.LiveDecision{Key: "effective_scope", Verdict: "unresolved"}}
	}
	if err := g.check(valid()); err != nil {
		t.Fatal(err)
	}
	if err := c.checkVerdict(valid()); err != nil {
		t.Fatal(err)
	}
	for name, alter := range map[string]func(*adrintent.LiveReport){
		"provider":      func(r *adrintent.LiveReport) { r.Provider = "openai" },
		"model":         func(r *adrintent.LiveReport) { r.Model = model("openai") },
		"no_items":      func(r *adrintent.LiveReport) { r.Items = nil },
		"extra_item":    func(r *adrintent.LiveReport) { r.Items = append(r.Items, r.Items[0]) },
		"item_key":      func(r *adrintent.LiveReport) { r.Items[0].Key = "item2" },
		"item_text":     func(r *adrintent.LiveReport) { r.Items[0].Text = "別の決定" },
		"scope_key":     func(r *adrintent.LiveReport) { r.Scope.Key = "other" },
		"item_verdict":  func(r *adrintent.LiveReport) { r.Items[0].Verdict = "yes" },
		"scope_verdict": func(r *adrintent.LiveReport) { r.Scope.Verdict = "no" },
	} {
		t.Run(name, func(t *testing.T) {
			r := valid()
			alter(&r)
			if g.check(r) == nil && c.checkVerdict(r) == nil {
				t.Fatal("accepted invalid unavailable report")
			}
		})
	}
}

// 予行と実行が同じ後半欠落を起こす場合は、両者のバイト比較だけでは検出できない。
func TestSameTruncationInPreflightAndRequest(t *testing.T) {
	for _, c := range scenarios() {
		if c.id != "withdrawn" && c.id != "pages" {
			continue
		}
		full := c.payloads("gemini")
		short := c
		short.turns = c.turns[:len(c.turns)-1]
		truncated := short.payloads("gemini")
		for pos, key := range []string{"item1", "effective_scope"} {
			t.Run(c.id+"/"+key, func(t *testing.T) {
				if bytes.Equal(full[pos], truncated[pos]) {
					t.Fatal("evaluator dropped the last turn")
				}
				g := decisionGate{c: c, dry: true, provider: "gemini", expected: full}
				g.expected[pos] = truncated[pos]
				if submit(&g, "/health", nil) != 200 {
					t.Fatal("health")
				}
				if pos == 1 && submit(&g, "/v1/systemone", full[0]) != 200 {
					t.Fatal("intact item request rejected")
				}
				if submit(&g, "/v1/systemone", truncated[pos]) != 403 || !g.stopped || g.posts != pos || g.forwarded != 0 {
					t.Fatal("accepted matching truncated requests")
				}
			})
		}
	}
}
