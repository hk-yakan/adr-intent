package adrintent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiveEvaluation(t *testing.T) {
	for _, tc := range []struct {
		name, provider, model, expected                                       string
		oversize, incomplete, rateLimit, scopeNo, itemNo, missing, wrongModel bool
		posts                                                                 int
	}{
		{name: "Gemini by default", model: "gemini/gemini-decision-2", expected: "yes", posts: 2},
		{name: "OpenAI by explicit setting", provider: "openai", model: "openai/gpt-6-luna", expected: "yes", posts: 2},
		{name: "independent scope NO", model: "gemini/gemini-decision-2", scopeNo: true, expected: "no", posts: 2},
		{name: "item NO", model: "gemini/gemini-decision-2", itemNo: true, expected: "no", posts: 2},
		{name: "partial answer", model: "gemini/gemini-decision-2", missing: true, expected: "unresolved", posts: 2},
		{name: "rate limit stops immediately", model: "gemini/gemini-decision-2", rateLimit: true, expected: "unresolved", posts: 1},
		{name: "large input gets no POST", model: "gemini/gemini-decision-2", oversize: true, expected: "unresolved"},
		{name: "incomplete history gets no POST", model: "gemini/gemini-decision-2", incomplete: true, expected: "unresolved"},
		{name: "wrong bridge model gets no POST", model: "gemini/gemini-decision-2", wrongModel: true, expected: "unresolved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := make(chan struct{}, 32)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/health":
					model := tc.model
					if tc.wrongModel {
						model = "openai/gpt-6-luna"
					}
					fmt.Fprintf(w, `{"status":"ok","model":%q}`, model)
				case "/v1/systemone":
					requests <- struct{}{}
					var payload struct {
						Model     string                                         `json:"model"`
						State     string                                         `json:"state"`
						Questions map[string]struct{ Type, Instructions string } `json:"questions"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
						w.WriteHeader(400)
						return
					}
					if payload.Model != tc.model || !strings.Contains(payload.State, "[U1] 最初の明示発言") ||
						!strings.Contains(payload.State, "[A2] 提案の内容") || !strings.Contains(payload.State, "[U3] 最終発言") {
						t.Errorf("wrong model or incomplete numbered state: %+v", payload)
					}
					if tc.rateLimit {
						w.WriteHeader(429)
						return
					}
					if scope, ok := payload.Questions["effective_scope"]; ok {
						if len(payload.Questions) != 1 || !strings.Contains(scope.Instructions, "later change or withdrawal") ||
							!strings.Contains(payload.State, "## Context") {
							t.Errorf("scope was not asked independently with the full ADR: %+v", payload)
						}
						fmt.Fprintf(w, `{"answers":{"effective_scope":{"type":"noul","noul":%g}},"usage":{"input_tokens":100,"output_tokens":0}}`, probability(tc.scopeNo))
						return
					}
					if len(payload.Questions) != 2 || !strings.Contains(payload.Questions["item1"].Instructions, "サーバーで処理する。") ||
						!strings.Contains(payload.Questions["item2"].Instructions, "端末に保存する。") {
						t.Errorf("item questions did not cover the entire decision section: %+v", payload)
					}
					fmt.Fprintf(w, `{"answers":{"item1":{"type":"noul","noul":%g}`, probability(tc.itemNo))
					if tc.missing {
						fmt.Fprint(w, `},"unevaluated":["item2"],"usage":{"input_tokens":200,"output_tokens":2}}`)
						return
					}
					fmt.Fprint(w, `,"item2":{"type":"noul","noul":0.5}},"usage":{"input_tokens":200,"output_tokens":2}}`)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()

			history := liveHistory()
			if tc.oversize {
				history.Messages[2].Text += strings.Repeat("あ", 64000)
			}
			if tc.incomplete {
				history.Completeness.SourceCount++
			}
			config, err := NewLiveConfig(tc.provider, server.URL)
			if err != nil {
				t.Fatal(err)
			}
			report := EvaluateLive(context.Background(), config, history, "## Context\n\n目的\n\n## Decision\n\n- サーバーで処理する。\n- 端末に保存する。\n")
			if report.Verdict != tc.expected || len(requests) != tc.posts {
				t.Fatalf("verdict %q, %d POSTs, report %+v", report.Verdict, len(requests), report)
			}
			if tc.posts == 2 {
				if report.Queries != 3 || report.Usage.InputTokens != 300 || report.Usage.OutputTokens != 2 ||
					report.Usage.RequestsMeasured != 2 || report.Usage.EstimatedInputUSD != 0.00003 {
					t.Fatalf("wrong usage: %+v", report)
				}
				if tc.scopeNo && report.Scope.Verdict != "no" || tc.itemNo && report.Items[0].Verdict != "no" {
					t.Fatalf("missing NO evidence: %+v", report)
				}
			}
		})
	}
}

func TestLiveConfigRejectsNonLoopbackAndUnknownProvider(t *testing.T) {
	for _, url := range []string{"https://example.com", "http://127.0.0.1.example.com:18795", "http://127.0.0.1:18795/redirect"} {
		if _, err := NewLiveConfig("", url); err == nil {
			t.Errorf("undesired bridge URL accepted: %s", url)
		}
	}
	if _, err := NewLiveConfig("other", ""); err == nil {
		t.Error("unknown provider accepted")
	}
}

func probability(negative bool) float64 {
	if negative {
		return 0.1
	}
	return 0.9
}

func liveHistory() History {
	return History{
		SchemaVersion: 1,
		Source:        Source{Kind: "host_record", Host: "codex", HostVersion: "test", Reference: "isolated recording", AuthorizationReference: "synthetic acceptance test"},
		Scope:         Scope{First: 1, Last: 3, FrozenAt: "2026-12-03T06:00:00Z"},
		Messages: []Message{
			{Number: 1, ID: "u1", Role: "user", Actor: "user", Text: "最初の明示発言", SourceLocator: "1"},
			{Number: 2, ID: "a2", Role: "assistant", Actor: "assistant", Text: "提案の内容", SourceLocator: "2"},
			{Number: 3, ID: "u3", Role: "user", Actor: "user", Text: "最終発言", SourceLocator: "3"},
		},
		Completeness: Completeness{Status: "pass", Reconciler: "test", SourceCount: 3, InputCount: 3, Limitations: "isolated recording"},
	}
}
