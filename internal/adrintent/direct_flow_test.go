package adrintent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Both requests must match the approved bytes and cover the same history.
// Return the OpenAI answers out of order to exercise name-based matching.
func TestDirectFlow(t *testing.T) {
	const draft = "## Decision\n\n- A を選ぶ。\n- B を試す。\n"
	for _, provider := range []string{"gemini", "openai"} {
		for _, tc := range []struct {
			name, want  string
			item, scope float64
			missing     bool
		}{
			{"agree", "yes", 0.9, 0.9, false},
			{"disagree", "no", 0.1, 0.9, false},
			{"limit", "no", 0.9, 0.1, false},
			{"diagnosis-error", "no", 0.1, 0.9, false},
			{"missing-scope-usage", StatusUnresolved, 0.9, 0.9, true},
		} {
			t.Run(provider+"/"+tc.name, func(t *testing.T) {
				cfg, err := NewLiveConfig(provider, "")
				if err != nil {
					t.Fatal(err)
				}
				var approved [2][]byte
				permits, calls := 0, 0
				permit := func(p string, b [2][]byte) (string, error) {
					permits++
					if p != provider {
						t.Fatal(p)
					}
					for i, raw := range b {
						approved[i] = bytes.Clone(raw)
						var wire struct {
							Input     string
							Questions json.RawMessage
						}
						if json.Unmarshal(raw, &wire) != nil {
							t.Fatal("invalid wire")
						}
						for _, m := range liveHistory().Messages {
							if !strings.Contains(wire.Input, m.Text) {
								t.Fatal("missing turn")
							}
						}
						if i == 1 && !strings.Contains(wire.Input, draft) {
							t.Fatal("missing draft")
						}
					}
					return "synthetic", nil
				}
				transport := fakeTransport(func(req *http.Request) (*http.Response, error) {
					b, err := io.ReadAll(req.Body)
					if err != nil || calls >= 3 || calls < 2 && !bytes.Equal(b, approved[calls]) {
						t.Fatal("unapproved request")
					}
					calls++
					scores := map[string]float64{"item1": 0.9, "item2": tc.item}
					keys := []string{"item2", "item1"}
					if calls == 2 {
						scores = map[string]float64{"effective_scope": tc.scope}
						keys = []string{"effective_scope"}
					}
					if calls == 3 {
						var initial, diagnostic struct{ Input string }
						if json.Unmarshal(approved[1], &initial) != nil || json.Unmarshal(b, &diagnostic) != nil || diagnostic.Input != initial.Input ||
							tc.want != "no" || req.URL.Scheme != "https" || !strings.HasSuffix(req.URL.Path, "/decisions") {
							t.Fatal("unexpected diagnosis input")
						}
						if tc.name == "diagnosis-error" {
							return nil, io.ErrUnexpectedEOF
						}
						target := "item2"
						if tc.scope < 0.5 {
							target = "effective_scope"
						}
						keys = nil
						scores = map[string]float64{}
						for _, suffix := range []string{"message_3", "message_1", "omission", "addition", "conflict", "undecided", "withdrawn"} {
							k := target + "_" + suffix
							if !bytes.Contains(b, []byte(k)) {
								t.Fatal("missing question", k)
							}
							keys = append(keys, k)
							scores[k] = 0.1
						}
						scores[target+"_message_3"] = 0.85
						scores[target+"_withdrawn"] = 0.91
					}
					response := map[string]any{}
					if provider == "gemini" {
						a := map[string]any{}
						for k, s := range scores {
							a[k] = map[string]any{"noul": s, "type": "noul"}
						}
						response["answers"] = a
						response["usage"] = map[string]int{"total_input_tokens": 10, "total_output_tokens": 0}
					} else {
						var a []map[string]any
						for _, k := range keys {
							a = append(a, map[string]any{"name": k, "type": "predicate", "probability": scores[k]})
						}
						response["answers"] = a
						response["usage"] = map[string]int{"input_tokens": 10, "output_tokens": 0}
					}
					if calls == 2 && tc.missing {
						delete(response, "usage")
					}
					raw, err := json.Marshal(response)
					if err != nil {
						t.Fatal(err)
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
				})
				r := evaluate(context.Background(), cfg, liveHistory(), draft, permit, transport)
				measured, requests, queries := 2, 2, 3
				if tc.want == "no" {
					measured, requests, queries = 3, 3, 10
					target := r.Items[1]
					if tc.scope < 0.5 {
						target = r.Scope
					}
					d := target.Diagnosis
					if tc.name == "diagnosis-error" {
						measured = 2
						if d == nil || d.Error == "" || d.Action == "" || target.Verdict != "no" {
							t.Fatal(target)
						}
					} else if d == nil || len(d.Causes) != 1 || d.Causes[0].Code != "withdrawn" || len(d.Evidence) != 1 ||
						d.Evidence[0].Number != 3 || d.Evidence[0].Text != "最終発言" || d.Action == "" {
						t.Fatal(d)
					}
				}
				if r.Items[0].Diagnosis != nil {
					t.Fatal("diagnosed an agreed item")
				}
				if tc.missing {
					measured = 1
				}
				if permits != 1 || calls != requests || r.Requests != requests || r.Queries != queries || r.Verdict != tc.want || r.Usage.RequestsMeasured != measured || r.Usage.InputTokens != 10*measured || r.Items[0].Verdict != "yes" {
					t.Fatalf("permits=%d calls=%d report=%+v", permits, calls, r)
				}
			})
		}
	}
}
