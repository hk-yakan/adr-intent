package adrintent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDirectFormat(t *testing.T) {
	for _, provider := range []string{"openai", "gemini"} {
		config, _ := NewLiveConfig(provider, "")
		q := bridgeRequest{config.model, "sample", map[string]bridgeQuestion{"item0": {"noul", "agree?"}}}
		body, err := encodeDirect(q)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			data, _ := io.ReadAll(r.Body)
			if string(data) != string(body) || r.Method != "POST" || r.GetBody != nil {
				t.Fatal("unexpected request")
			}
			response := `{"answers":{"item0":{"type":"noul","noul":0.75}},"usage":{"total_input_tokens":99,"total_output_tokens":0}}`
			var request struct {
				Input, Model string
				Questions    json.RawMessage
			}
			if json.Unmarshal(data, &request) != nil || request.Input != "sample" || provider+"/"+request.Model != q.Model {
				t.Fatal("invalid input")
			}
			if provider == "openai" {
				var questions []predicate
				if r.URL.String() != "https://api.openai.com/v1/decisions" || r.Header.Get("Authorization") != "Bearer sample" || json.Unmarshal(request.Questions, &questions) != nil || len(questions) != 1 || questions[0] != (predicate{"item0", "predicate", "agree?"}) {
					t.Fail()
				}
				response = `{"model":"gpt-6-luna","answers":[{"type":"predicate","name":"item0","probability":0.75}],"usage":{"input_tokens":99,"output_tokens":0}}`
			} else if questions := map[string]bridgeQuestion{}; r.URL.String() != "https://generativelanguage.googleapis.com/v1beta/decisions" || r.Header.Get("x-goog-api-key") != "sample" || json.Unmarshal(request.Questions, &questions) != nil || len(questions) != 1 || questions["item0"] != q.Questions["item0"] {
				t.Fail()
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		})}
		out, err := directCall(context.Background(), client, "sample", q, body)
		if err != nil || *out.Usage.Input != 99 {
			t.Fatalf("usage: %v", err)
		}
		d := LiveDecision{Key: "item0"}
		d.apply(out)
		if d.Verdict != "yes" || *d.Score != 0.75 {
			t.Fatal(d)
		}
	}
}
func TestRejectDirect(t *testing.T) {
	q := bridgeRequest{"gemini/gemini-decision-2", "text", map[string]bridgeQuestion{"a": {"noul", "?"}}}
	for _, bad := range []string{
		`{"answers":{"a":{"type":"noul","noul":1}}}`,
		`{"answers":{"b":{"type":"noul","noul":1}},"usage":{"total_input_tokens":2,"total_output_tokens":0}}`,
		`{"answers":{"a":{"type":"noul","noul":2}},"usage":{"total_input_tokens":2,"total_output_tokens":0}}`,
		`{"answers":{"a":null,"a":{"type":"noul","noul":1}},"usage":{"total_input_tokens":2,"total_output_tokens":0}}`,
	} {
		if _, err := decodeDirect([]byte(bad), q); err == nil {
			t.Error("accepted malformed response")
		}
	}
}
func TestGrantBeforeNetwork(t *testing.T) {
	calls := 0
	permit := func(_ string, bodies [2][]byte) (string, error) {
		calls++
		for _, b := range bodies {
			if !json.Valid(b) {
				t.Fail()
			}
		}
		return "", errors.New("denied")
	}
	for _, md := range []string{"## Decision\n", "## Decision\n\n- test\n"} {
		r := EvaluateDirect(context.Background(), "openai", liveHistory(), md, permit)
		if r.Requests != 0 || r.Verdict != StatusUnresolved {
			t.Fatal(r)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestDirectStopsOnFailure(t *testing.T) {
	cfg, _ := NewLiveConfig("gemini", "")
	for _, tc := range []struct {
		name   string
		status int
		raw    string
	}{
		{"missing usage", 200, `{"answers":{"item1":{"type":"noul","noul":1}}}`},
		{"bad JSON", 200, "{"},
		{"rate limit", 429, ""},
		{"redirect", 307, ""},
		{"connection lost", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			rt := fakeTransport(func(r *http.Request) (*http.Response, error) {
				attempts++
				if tc.status == 0 {
					return nil, errors.New("network")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.raw)), Header: http.Header{"Location": []string{"https://invalid.example"}}}, nil
			})
			report := evaluate(context.Background(), cfg, liveHistory(), "## Decision\n\n- test\n", func(string, [2][]byte) (string, error) { return "sample", nil }, rt)
			if attempts != 1 || report.Requests != 1 || report.Verdict != StatusUnresolved {
				t.Fatalf("attempts %d report %+v", attempts, report)
			}
		})
	}
}
