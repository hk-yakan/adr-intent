package adrintent_test

import (
	"strings"
	"testing"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func TestEvaluateReportsAgreedChoiceWithEvidence(t *testing.T) {
	history := validHistory()
	report := adrintent.Evaluate(history)
	if report.Status != adrintent.StatusEvaluated {
		t.Fatalf("status = %q, want %q; reasons: %v", report.Status, adrintent.StatusEvaluated, report.Reasons)
	}
	item := report.Items[0]
	if item.Status != adrintent.ItemAgreed {
		t.Fatalf("item status = %q, want %q", item.Status, adrintent.ItemAgreed)
	}
	if item.Choice != "採用する" || item.Reason == "" {
		t.Fatalf("expected selected choice and reason, got %#v", item)
	}
	if len(item.Evidence) != 2 || !strings.Contains(item.Evidence[1].Text, "採用する") {
		t.Fatalf("expected question and answer evidence, got %#v", item.Evidence)
	}
}

func TestEvaluateRequiresAgreementEvidenceToMatchAnswer(t *testing.T) {
	h := validHistory()
	h.Decisions[0].Events[0].MessageID = "m2"
	got := adrintent.Evaluate(h)
	if got.Status != adrintent.StatusUnresolved || got.Items[0].Status != adrintent.ItemUnresolved {
		t.Fatalf("mismatched agreement evidence was evaluated: %#v", got)
	}
}

func TestEvaluateLeavesUnpairedOrUnverifiedHistoryUnresolved(t *testing.T) {
	tests := []struct {
		name   string
		change func(*adrintent.History)
	}{
		{
			name: "question without answer",
			change: func(h *adrintent.History) {
				h.Questions[0].AnswerMessageID = ""
				h.Questions[0].AnsweredChoiceID = ""
				h.Questions[0].AnswerText = ""
			},
		},
		{
			name: "answer without question",
			change: func(h *adrintent.History) {
				h.Questions[0].QuestionMessageID = "missing"
			},
		},
		{
			name: "source not authorized as synthetic fixture",
			change: func(h *adrintent.History) {
				h.Source.Kind = "user_supplied_full"
			},
		},
		{
			name: "parent completeness unresolved",
			change: func(h *adrintent.History) {
				h.Completeness.Status = "unresolved"
				h.Completeness.Limitations = "parent did not reconcile all messages"
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := validHistory()
			tt.change(&h)
			got := adrintent.Evaluate(h)
			if got.Status != adrintent.StatusUnresolved {
				t.Fatalf("status = %q, want unresolved", got.Status)
			}
			if got.Items[0].Status != adrintent.ItemUnresolved || got.Items[0].Reason == "" {
				t.Fatalf("expected item-level unresolved reason, got %#v", got.Items[0])
			}
		})
	}
}

func TestEvaluatePreservesLaterCondition(t *testing.T) {
	h := validHistory()
	h.Messages = append(h.Messages, message("m5", 5, "user", "今回は試験期間だけに限る", "fixture:5"))
	h.Scope.Last = 5
	h.Completeness.SourceCount = 5
	h.Completeness.InputCount = 5
	h.Decisions[0].Events = append(h.Decisions[0].Events, adrintent.DecisionEvent{
		Kind: "condition", MessageID: "m5",
	})
	got := adrintent.Evaluate(h)
	if got.Items[0].Status != adrintent.ItemConditional {
		t.Fatalf("status = %q, want conditional", got.Items[0].Status)
	}
	if !strings.Contains(got.Items[0].Reason, "試験期間") || len(got.Items[0].Evidence) != 3 {
		t.Fatalf("condition reason/evidence missing: %#v", got.Items[0])
	}
}

func TestEvaluatePreservesLaterRescission(t *testing.T) {
	h := validHistory()
	h.Messages = append(h.Messages, message("m5", 5, "user", "先ほどの採用を撤回します", "fixture:5"))
	h.Scope.Last = 5
	h.Completeness.SourceCount = 5
	h.Completeness.InputCount = 5
	h.Decisions[0].Events = append(h.Decisions[0].Events, adrintent.DecisionEvent{
		Kind: "rescission", MessageID: "m5",
	})
	got := adrintent.Evaluate(h)
	if got.Items[0].Status != adrintent.ItemRescinded {
		t.Fatalf("status = %q, want rescinded", got.Items[0].Status)
	}
	if !strings.Contains(got.Items[0].Reason, "撤回") || len(got.Items[0].Evidence) != 3 {
		t.Fatalf("rescission reason/evidence missing: %#v", got.Items[0])
	}
}

func TestDecodeRejectsMissingQuestionAnswerPairingText(t *testing.T) {
	input := strings.NewReader(`{
		"schema_version": 1,
		"source": {"kind":"synthetic_fixture","host":"synthetic","host_version":"fixture","reference":"fixture.json","authorization_reference":"fixture declaration"},
		"scope": {"first":1,"last":1,"frozen_at":"2026-11-25T00:00:00Z"},
		"messages": [{"number":1,"id":"m1","role":"user","actor":"fixture","text":"Question","source_locator":"fixture:1"}],
		"questions": [{"request_id":"q1","question_message_id":"m1","prompt":"Question","proposal":"Proposal","options":[{"id":"yes","text":"Yes"}],"answer_message_id":"m1","answered_choice_id":"yes","answer_text":"","status":"answered"}],
		"completeness": {"status":"pass","reconciler":"parent","source_count":1,"input_count":1,"limitations":"synthetic only"},
		"decisions": [{"id":"d1","proposition":"decision","question_id":"q1","events":[{"kind":"agreement","message_id":"m1"}]}]
	}`)
	if _, err := adrintent.Decode(input); err == nil {
		t.Fatal("Decode accepted a question whose answer text is missing")
	}
}

func validHistory() adrintent.History {
	return adrintent.History{
		SchemaVersion: 1,
		Source: adrintent.Source{
			Kind: "synthetic_fixture", Host: "synthetic", HostVersion: "fixture",
			Reference: "fixtures/basic.json", AuthorizationReference: "test fixture declaration",
		},
		Scope: adrintent.Scope{First: 1, Last: 4, FrozenAt: "2026-11-25T00:00:00Z"},
		Messages: []adrintent.Message{
			message("m1", 1, "user", "案を決めたい", "fixture:1"),
			message("m2", 2, "assistant", "この案を採用しますか", "fixture:2"),
			message("m3", 3, "user", "採用する", "fixture:3"),
			message("m4", 4, "assistant", "決定を記録しました", "fixture:4"),
		},
		Questions: []adrintent.Question{{
			RequestID: "q1", QuestionMessageID: "m2", Prompt: "この案を採用しますか",
			Proposal: "案 A", Options: []adrintent.Choice{{ID: "yes", Text: "採用する"}, {ID: "no", Text: "採用しない"}},
			AnswerMessageID: "m3", AnsweredChoiceID: "yes", AnswerText: "採用する", Status: "answered",
		}},
		Completeness: adrintent.Completeness{
			Status: "pass", Reconciler: "parent", SourceCount: 4, InputCount: 4,
			Limitations: "synthetic fixture; not evidence of real conversation completeness",
		},
		Decisions: []adrintent.Decision{{
			ID: "decision-1", Proposition: "案 A を採用する", QuestionID: "q1",
			Events: []adrintent.DecisionEvent{{Kind: "agreement", MessageID: "m3"}},
		}},
	}
}

func message(id string, number int, role, text, locator string) adrintent.Message {
	return adrintent.Message{
		Number: number, ID: id, Role: role, Actor: role, Text: text,
		ParentID: "parent", SourceLocator: locator,
	}
}
