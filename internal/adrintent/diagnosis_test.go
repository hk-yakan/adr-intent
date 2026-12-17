package adrintent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDiagnosisTargetsAndEvidence(t *testing.T) {
	h := History{
		Messages: []Message{
			{Number: 10, Role: "assistant", ID: "proposal", Text: "提案だけ"},
			{Number: 11, Role: "user", ID: "user", Text: "検証環境に限定"},
			{Number: 12, Role: "tool", ID: "other", Text: "ツールの出力"},
			{Number: 13, Role: "tool", ID: "reply", Text: "利用者回答"},
			{Number: 14, Role: "tool", ID: "cancelled", Text: "キャンセル"},
		},
		Questions: []Question{
			{AnswerMessageID: "reply", Status: "answered"},
			{AnswerMessageID: "cancelled", Status: "cancelled"},
		},
	}
	messages := evidenceMessages(h)
	if len(messages) != 2 || messages[0] != h.Messages[1] || messages[1] != h.Messages[3] {
		t.Fatal(messages)
	}
	targets := []LiveDecision{
		{Key: "item1", Verdict: "yes"},
		{Key: "item2", Verdict: "no"},
		{Key: "item3", Verdict: StatusUnresolved},
		{Key: "effective_scope", Verdict: "no"},
	}
	for _, provider := range []string{"gemini", "openai"} {
		cfg, err := NewLiveConfig(provider, "")
		if err != nil {
			t.Fatal(err)
		}
		scope := bridgeRequest{Model: cfg.model, State: "照合済みの ADR と会話"}
		req := diagnosisRequest(scope, targets, messages)
		if len(req.Questions) != 14 || req.State != scope.State {
			t.Fatal(req)
		}
		for _, key := range []string{"item2", "effective_scope"} {
			for _, suffix := range []string{"undecided", "conflict", "withdrawn", "omission", "addition", "message_11", "message_13"} {
				q := req.Questions[key+"_"+suffix]
				if q.Type != "noul" || q.Instructions == "" || key == "item2" && !strings.Contains(q.Instructions, "項目2") {
					t.Fatal(key, suffix, q)
				}
			}
		}
		data, err := encodeDirect(req)
		if err != nil || !json.Valid(data) || len(data) > maxRequestBytes {
			t.Fatal(err, len(data))
		}
	}
}

func TestDiagnosisFallbacks(t *testing.T) {
	messages := []Message{{Number: 3, ID: "u3", Text: "検証環境に限定"}}
	for _, tc := range []struct {
		name     string
		positive []string
		action   string
	}{
		{"missing evidence", []string{"undecided"}, "履歴"},
		{"possible false positive", []string{"message_3"}, "誤判定"},
		{"overlap", []string{"message_3", "omission", "addition"}, "複数"},
		{"confirmed restriction", []string{"message_3", "omission"}, "補う"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answers := bridgeResponse{Answers: map[string]json.RawMessage{}}
			for _, name := range tc.positive {
				answers.Answers["item1_"+name] = json.RawMessage(`{"type":"noul","noul":0.5}`)
			}
			d := diagnosisFor("item1", messages, answers)
			if !strings.Contains(d.Action, tc.action) || len(d.Causes)+len(d.Evidence) != len(tc.positive) {
				t.Fatal(d)
			}
		})
	}
}

func TestDiagnosisOverflowKeepsOriginalVerdict(t *testing.T) {
	cfg, err := NewLiveConfig("gemini", "")
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: fakeTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("oversized diagnosis sent")
		return nil, nil
	})}
	for _, n := range []int{1, 1001} {
		h := History{Messages: make([]Message, n)}
		for i := range h.Messages {
			h.Messages[i] = Message{Role: "user", Number: i + 1}
		}
		report := LiveReport{Verdict: "no", Requests: 2, Items: []LiveDecision{{Key: "item1", Verdict: "no"}}, Scope: LiveDecision{Key: "effective_scope", Verdict: "no"}}
		scope := bridgeRequest{Model: cfg.model, State: strings.Repeat("a", maxRequestBytes-300)}
		diagnose(context.Background(), client, cfg, "synthetic", scope, h, &report)
		if report.Requests != 2 || report.Verdict != "no" || report.Items[0].Diagnosis.Error == "" || report.Scope.Diagnosis.Error == "" {
			t.Fatal(report)
		}
	}
}

// Synthetic omission case. The harness restores the original restriction;
// its second evaluation must not include the first report or its hypotheses.
func TestIndependentCorrection(t *testing.T) {
	h := liveHistory()
	h.Messages[0].Text = "ログ保存の条件を決めます。"
	h.Messages[1].Text = "保存期間と対象を指定してください。"
	h.Messages[2].Text = "検証環境だけでログを7日間保存してください。"
	cfg, err := NewLiveConfig("gemini", "")
	if err != nil {
		t.Fatal(err)
	}
	const original = "ログを7日間保存する。"
	const fixed = "検証環境だけでログを7日間保存する。"
	run := func(item string) LiveReport {
		calls := 0
		transport := fakeTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			var wire struct {
				Input     string
				Questions map[string]bridgeQuestion
			}
			if err := json.NewDecoder(req.Body).Decode(&wire); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(wire.Input, h.Messages[2].Text) || !strings.Contains(wire.Input, item) ||
				strings.Contains(wire.Input, "diagnosis") || strings.Contains(wire.Input, "原因候補") {
				t.Fatal("判定入力が原文と履歴に限定されていません")
			}
			if item == fixed && (calls > 2 || strings.Contains(wire.Input, "- "+original)) {
				t.Fatal("元の NG 項目を再送しました")
			}
			answers := map[string]any{}
			for key := range wire.Questions {
				score := 0.01
				if item == fixed || key == "effective_scope" || key == "item1_omission" || key == "item1_message_3" {
					score = 0.99
				}
				answers[key] = map[string]any{"type": "noul", "noul": score}
			}
			b, err := json.Marshal(map[string]any{"answers": answers, "usage": map[string]int{"total_input_tokens": 10, "total_output_tokens": 0}})
			if err != nil {
				t.Fatal(err)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
		})
		return evaluate(context.Background(), cfg, h, "## 決定 (Decision)\n\n- "+item+"\n",
			func(string, [2][]byte) (string, error) { return "synthetic", nil }, transport)
	}
	before := run(original)
	if before.Verdict != "no" || before.Requests != 3 || before.Items[0].Line != 3 {
		t.Fatal(before)
	}
	d := before.Items[0].Diagnosis
	if d == nil || len(d.Causes) != 1 || d.Causes[0].Code != "omission" || len(d.Evidence) != 1 || d.Evidence[0].Text != h.Messages[2].Text {
		t.Fatal(d)
	}
	after := run(fixed)
	if after.Verdict != "yes" || after.Requests != 2 || after.Items[0].Diagnosis != nil || before.Verdict != "no" {
		t.Fatal(after)
	}
}
