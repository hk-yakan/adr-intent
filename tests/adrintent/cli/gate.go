package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

const bridge = "http://127.0.0.1:18795"

func model(provider string) string {
	if provider == "gemini" {
		return "gemini/gemini-decision-2"
	}
	return "openai/gpt-6-luna"
}

func preflight(cases []scenario) error {
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.id] || len(c.turns) == 0 || c.decision == "" {
			return fmt.Errorf("invalid case %q", c.id)
		}
		seen[c.id] = true
		switch c.id {
		case "agreed", "pages":
			if c.want != "yes" {
				return fmt.Errorf("positive expected")
			}
		case "unapproved", "limited", "withdrawn":
			if c.want != "no" {
				return fmt.Errorf("negative expected")
			}
		case "missing", "unavailable":
			if c.want != "unresolved" {
				return fmt.Errorf("unresolved expected")
			}
		default:
			return fmt.Errorf("unexpected case %q", c.id)
		}
	}
	if len(seen) != 7 {
		return fmt.Errorf("incomplete case set")
	}
	return nil
}

func (c scenario) checkVerdict(r adrintent.LiveReport) error {
	if r.Verdict != c.want {
		return fmt.Errorf("%s: want %s, got %s", c.id, c.want, r.Verdict)
	}
	// 履歴欠落は評価前の入力検査で止まり、提供者や設問がまだない。
	if c.id == "missing" {
		return nil
	}
	if len(r.Items) != 1 || r.Items[0].Key != "item1" || r.Items[0].Text != c.decision || r.Scope.Key != "effective_scope" {
		return fmt.Errorf("%s: unexpected questions", c.id)
	}
	item, scope := r.Items[0].Verdict, r.Scope.Verdict
	if c.id == "unavailable" {
		if item != "unresolved" || scope != "unresolved" {
			return fmt.Errorf("unavailable bridge returned a decision")
		}
		return nil
	}
	for _, v := range []string{item, scope} {
		if v != "yes" && v != "no" {
			return fmt.Errorf("%s: incomplete decision", c.id)
		}
	}
	if c.want == "yes" && (item != "yes" || scope != "yes") ||
		c.id == "unapproved" && item != "no" ||
		(c.id == "limited" || c.id == "withdrawn") && scope != "no" {
		return fmt.Errorf("%s: unexpected item=%s scope=%s", c.id, item, scope)
	}
	return nil
}

// 合成入力だけで製品評価器の送信バイト列をローカル生成する。
// 実セッション由来の識別子や保存先などが一文字でも混ざれば転送しない。
func (c scenario) payloads(provider string) [2][]byte {
	var bodies [2][]byte
	index := 0
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			fmt.Fprintf(w, `{"status":"ok","model":%q}`, model(provider))
			return
		}
		if index >= 2 {
			w.WriteHeader(400)
			return
		}
		bodies[index], _ = io.ReadAll(io.LimitReader(r.Body, 32769))
		index++
		fmt.Fprint(w, "{}")
	}))
	h := adrintent.History{SchemaVersion: 1,
		Source:       adrintent.Source{Kind: "user_supplied_full", Host: "synthetic", HostVersion: "1", Reference: "local", AuthorizationReference: "synthetic only"},
		Scope:        adrintent.Scope{First: 1, Last: 2 * len(c.turns), FrozenAt: "2026-12-12T00:00:00Z"},
		Completeness: adrintent.Completeness{Status: "pass", SourceCount: 2 * len(c.turns), InputCount: 2 * len(c.turns), Reconciler: "preflight", Limitations: "synthetic only"}}
	for i, t := range c.turns {
		appendRecord(&h, fmt.Sprintf("u%d", i), "", "user", t.user, "fixture")
		appendRecord(&h, fmt.Sprintf("a%d", i), "", "assistant", t.assistant, "fixture")
	}
	config, err := adrintent.NewLiveConfig(provider, local.URL)
	must(err)
	report := adrintent.EvaluateLive(context.Background(), config, h, c.draft())
	local.Close()
	if index != 2 || report.Queries != 2 || report.Reason != "" {
		panic("unexpected preflight request count")
	}
	for i, b := range bodies {
		must(c.checkPayload(provider, i, b))
		fmt.Printf("preflight case=%s model=%s key=%s bytes=%d sha256=%x\n", c.id, model(provider), questionKey(i), len(b), sha256.Sum256(b))
	}
	return bodies
}

func questionKey(index int) string {
	return [2]string{"item1", "effective_scope"}[index]
}

// 正解の会話は試験用の発言列から直接組み立てる。予行と実行の両方で
// 評価器が同じ発言を落とした場合も、番号・役割・本文の欠落を検出する。
func (c scenario) expectedState(index int) string {
	history := "=== 指定範囲の会話（全文。番号順）===\n\n"
	for i, turn := range c.turns {
		history += fmt.Sprintf("[U%d] %s\n[A%d] %s\n", 2*i+1, turn.user, 2*i+2, turn.assistant)
	}
	if index == 0 {
		return history + "\n=== ADR の決定の節の項目（全体。項目ごとに番号を付けた）===\n\n- 項目 1: " + c.decision + "\n"
	}
	return "=== ADR（全文）===\n\n" + c.draft() + "\n\n" + history
}

func (c scenario) checkPayload(provider string, index int, raw []byte) error {
	var body struct {
		Model, State string
		Questions    map[string]json.RawMessage
	}
	key := questionKey(index)
	if len(raw) > 32768 || json.Unmarshal(raw, &body) != nil || body.Model != model(provider) ||
		len(body.Questions) != 1 || body.Questions[key] == nil || body.State != c.expectedState(index) {
		return fmt.Errorf("%s: unexpected %s payload", c.id, key)
	}
	return nil
}

type decisionGate struct {
	mu                       sync.Mutex
	c                        scenario
	provider                 string
	dry                      bool
	expected                 [2][]byte
	health, posts, forwarded int
	stopped                  bool
}

func (g *decisionGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	reject := func() { g.stopped = true; w.WriteHeader(http.StatusForbidden) }
	if g.stopped || g.c.id == "missing" {
		reject()
		return
	}
	var body []byte
	if r.Method == "GET" && r.URL.Path == "/health" && g.health == 0 {
		g.health++
		if g.c.id == "unavailable" {
			w.WriteHeader(503)
			return
		}
		if g.dry {
			fmt.Fprintf(w, `{"status":"ok","model":%q}`, model(g.provider))
			return
		}
	} else if r.Method == "POST" && r.URL.Path == "/v1/systemone" && g.health == 1 && g.posts < 2 {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, 32769))
		if err != nil || g.c.checkPayload(g.provider, g.posts, body) != nil || !bytes.Equal(body, g.expected[g.posts]) {
			reject()
			return
		}
		g.posts++
		if g.dry {
			key := questionKey(g.posts - 1)
			score := 0.9
			if g.c.dryVerdict(key) == "no" {
				score = 0.1
			}
			fmt.Fprintf(w, `{"answers":{%q:{"type":"noul","noul":%g}}}`, key, score)
			return
		}
		g.forwarded++
	} else {
		reject()
		return
	}
	// ヘッダーを引き継がず固定したループバックだけに転送する。
	req, err := http.NewRequestWithContext(r.Context(), r.Method, bridge+r.URL.Path, bytes.NewReader(body))
	if err != nil {
		reject()
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.GetBody = nil
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	res, err := transport.RoundTrip(req)
	if err != nil {
		g.stopped = true
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		g.stopped = true
	}
	w.WriteHeader(res.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(res.Body, 65537)); err != nil {
		g.stopped = true
	}
}

func (g *decisionGate) check(r adrintent.LiveReport) error {
	if g.stopped {
		return fmt.Errorf("%s stopped on request %d: %s", g.c.id, g.posts, r.Reason)
	}
	if r.Mode != "live" {
		return fmt.Errorf("unexpected evaluator mode")
	}
	if g.c.want == "unresolved" {
		wantHealth := 0
		if g.c.id == "unavailable" {
			wantHealth = 1
			if r.Provider != g.provider || r.Model != model(g.provider) {
				return fmt.Errorf("unavailable: unexpected provider or model")
			}
		}
		if !g.dry || g.health != wantHealth || g.posts != 0 || g.forwarded != 0 || r.Requests != 0 || r.Queries != 0 || r.Usage.RequestsMeasured != 0 || r.Reason == "" {
			return fmt.Errorf("%s: invalid negative control", g.c.id)
		}
		return nil
	}
	if r.Provider != g.provider || r.Model != model(g.provider) || g.health != 1 || g.posts != 2 || r.Requests != 2 || r.Queries != 2 || r.Verdict == "unresolved" {
		return fmt.Errorf("%s: incomplete evaluation: %s", g.c.id, r.Reason)
	}
	if g.dry {
		if g.forwarded != 0 || r.Usage.RequestsMeasured != 0 {
			return fmt.Errorf("unexpected dry usage")
		}
	} else if g.forwarded != 2 || r.Usage.RequestsMeasured != 2 || r.Usage.InputTokens <= 0 || r.Usage.OutputTokens < 0 ||
		math.Abs(r.Usage.EstimatedInputUSD-float64(r.Usage.InputTokens)*0.10/1e6) > 1e-12 {
		return fmt.Errorf("%s: incomplete usage", g.c.id)
	}
	return nil
}
