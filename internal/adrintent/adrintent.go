package adrintent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	StatusEvaluated  = "evaluated"
	StatusUnresolved = "unresolved"
	ItemAgreed       = "agreed"
	ItemConditional  = "conditional"
	ItemRescinded    = "rescinded"
	ItemUnresolved   = "unresolved"
)

// History is a parent-supplied record consumed by the deterministic fixture evaluator.
type History struct {
	SchemaVersion int          `json:"schema_version"`
	Source        Source       `json:"source"`
	Scope         Scope        `json:"scope"`
	Messages      []Message    `json:"messages"`
	Questions     []Question   `json:"questions"`
	Completeness  Completeness `json:"completeness"`
	Decisions     []Decision   `json:"decisions"`
}
type Source struct {
	Kind                   string `json:"kind"`
	Host                   string `json:"host"`
	HostVersion            string `json:"host_version"`
	Reference              string `json:"reference"`
	AuthorizationReference string `json:"authorization_reference"`
}
type Scope struct {
	First    int    `json:"first"`
	Last     int    `json:"last"`
	FrozenAt string `json:"frozen_at"`
}
type Message struct {
	Number        int    `json:"number"`
	ID            string `json:"id"`
	Role          string `json:"role"`
	Actor         string `json:"actor"`
	ParentID      string `json:"parent_id"`
	Text          string `json:"text"`
	SourceLocator string `json:"source_locator"`
}
type Choice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type Question struct {
	RequestID         string   `json:"request_id"`
	QuestionMessageID string   `json:"question_message_id"`
	Prompt            string   `json:"prompt"`
	Proposal          string   `json:"proposal"`
	Options           []Choice `json:"options"`
	AnswerMessageID   string   `json:"answer_message_id"`
	AnsweredChoiceID  string   `json:"answered_choice_id"`
	AnswerText        string   `json:"answer_text"`
	Status            string   `json:"status"`
}
type Completeness struct {
	Status      string `json:"status"`
	Reconciler  string `json:"reconciler"`
	SourceCount int    `json:"source_count"`
	InputCount  int    `json:"input_count"`
	Limitations string `json:"limitations"`
}
type Decision struct {
	ID          string          `json:"id"`
	Proposition string          `json:"proposition"`
	QuestionID  string          `json:"question_id"`
	Events      []DecisionEvent `json:"events"`
}
type DecisionEvent struct {
	Kind      string `json:"kind"`
	MessageID string `json:"message_id"`
}
type Report struct {
	Mode    string       `json:"mode"`
	Status  string       `json:"status"`
	Reasons []string     `json:"reasons,omitempty"`
	Items   []ItemResult `json:"items"`
}
type ItemResult struct {
	ID       string     `json:"id"`
	Status   string     `json:"status"`
	Choice   string     `json:"choice,omitempty"`
	Reason   string     `json:"reason"`
	Evidence []Evidence `json:"evidence"`
}
type Evidence struct {
	MessageID string `json:"message_id"`
	Number    int    `json:"number"`
	Text      string `json:"text"`
}

func Decode(input io.Reader) (History, error) {
	return decodeHistory(input, true)
}

// DecodeLive accepts direct approvals without a structured question or fixture decision.
func DecodeLive(input io.Reader) (History, error) {
	return decodeHistory(input, false)
}

func decodeHistory(input io.Reader, fixture bool) (History, error) {
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	var history History
	if err := decoder.Decode(&history); err != nil {
		return History{}, fmt.Errorf("decode history: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return History{}, errors.New("decode history: expected one JSON value")
		}
		return History{}, fmt.Errorf("decode history trailer: %w", err)
	}
	if err := history.validate(fixture); err != nil {
		return History{}, err
	}
	return history, nil
}

func (h History) Validate() error { return h.validate(true) }

func (h History) validate(fixture bool) error {
	if h.SchemaVersion != 1 {
		return errors.New("schema_version must be 1")
	}
	if !oneOf(h.Source.Kind, "host_record", "user_supplied_full", "synthetic_fixture") {
		return errors.New("source.kind is unsupported")
	}
	required := []struct{ name, value string }{
		{"source.host", h.Source.Host},
		{"source.host_version", h.Source.HostVersion},
		{"source.reference", h.Source.Reference},
		{"source.authorization_reference", h.Source.AuthorizationReference},
		{"completeness.reconciler", h.Completeness.Reconciler},
		{"completeness.limitations", h.Completeness.Limitations},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s is required", field.name)
		}
	}
	if h.Scope.First < 1 || h.Scope.Last < h.Scope.First {
		return errors.New("scope first and last are invalid")
	}
	if _, err := time.Parse(time.RFC3339, h.Scope.FrozenAt); err != nil {
		return fmt.Errorf("scope.frozen_at must be RFC3339: %w", err)
	}
	if len(h.Messages) == 0 || fixture && (len(h.Questions) == 0 || len(h.Decisions) == 0) {
		return errors.New("messages are required; fixtures also require questions and decisions")
	}
	messageByID := make(map[string]Message, len(h.Messages))
	for index, message := range h.Messages {
		if message.Number != h.Scope.First+index || message.Number > h.Scope.Last {
			return fmt.Errorf("messages must be contiguous within scope at index %d", index)
		}
		if strings.TrimSpace(message.ID) == "" || strings.TrimSpace(message.Text) == "" ||
			strings.TrimSpace(message.Role) == "" || strings.TrimSpace(message.Actor) == "" ||
			strings.TrimSpace(message.SourceLocator) == "" {
			return fmt.Errorf("message %d is missing required fields", message.Number)
		}
		if _, exists := messageByID[message.ID]; exists {
			return fmt.Errorf("duplicate message id %q", message.ID)
		}
		messageByID[message.ID] = message
	}
	if h.Messages[len(h.Messages)-1].Number != h.Scope.Last {
		return errors.New("scope.last must match final message number")
	}
	if h.Completeness.SourceCount < 0 || h.Completeness.InputCount != len(h.Messages) {
		return errors.New("completeness counts do not match supplied messages")
	}
	if !oneOf(h.Completeness.Status, "pass", "unresolved") {
		return errors.New("completeness.status must be pass or unresolved")
	}
	questionByID := make(map[string]Question, len(h.Questions))
	for _, question := range h.Questions {
		if strings.TrimSpace(question.RequestID) == "" || strings.TrimSpace(question.Prompt) == "" ||
			strings.TrimSpace(question.Proposal) == "" ||
			!oneOf(question.Status, "answered", "unanswered", "cancelled", "chat_requested") {
			return errors.New("question is missing required metadata or has invalid status")
		}
		if _, exists := questionByID[question.RequestID]; exists {
			return fmt.Errorf("duplicate question request_id %q", question.RequestID)
		}
		questionByID[question.RequestID] = question
		if question.QuestionMessageID != "" {
			if _, exists := messageByID[question.QuestionMessageID]; !exists {
				return fmt.Errorf("question %q refers to a missing question message", question.RequestID)
			}
		}
		if len(question.Options) == 0 {
			return fmt.Errorf("question %q must include option ids and text", question.RequestID)
		}
		choiceIDs := make(map[string]struct{}, len(question.Options))
		for _, option := range question.Options {
			if strings.TrimSpace(option.ID) == "" || strings.TrimSpace(option.Text) == "" {
				return fmt.Errorf("question %q has incomplete option", question.RequestID)
			}
			if _, exists := choiceIDs[option.ID]; exists {
				return fmt.Errorf("question %q has duplicate choice id %q", question.RequestID, option.ID)
			}
			choiceIDs[option.ID] = struct{}{}
		}
		if question.Status == "answered" {
			if question.AnswerMessageID == "" || question.AnsweredChoiceID == "" || strings.TrimSpace(question.AnswerText) == "" {
				return fmt.Errorf("answered question %q must include answer message, choice id, and text", question.RequestID)
			}
			if _, exists := messageByID[question.AnswerMessageID]; !exists {
				return fmt.Errorf("answered question %q refers to missing answer message", question.RequestID)
			}
			if _, exists := choiceIDs[question.AnsweredChoiceID]; !exists {
				return fmt.Errorf("answered question %q refers to missing choice", question.RequestID)
			}
		}
	}
	decisionIDs := make(map[string]struct{}, len(h.Decisions))
	for _, decision := range h.Decisions {
		if strings.TrimSpace(decision.ID) == "" || strings.TrimSpace(decision.Proposition) == "" || decision.QuestionID == "" {
			return errors.New("decision is missing required metadata")
		}
		if _, exists := decisionIDs[decision.ID]; exists {
			return fmt.Errorf("duplicate decision id %q", decision.ID)
		}
		decisionIDs[decision.ID] = struct{}{}
		question, exists := questionByID[decision.QuestionID]
		if !exists {
			return fmt.Errorf("decision %q refers to missing question", decision.ID)
		}
		if len(decision.Events) == 0 {
			return fmt.Errorf("decision %q must include events", decision.ID)
		}
		if question.Status == "answered" &&
			(decision.Events[0].Kind != "agreement" || decision.Events[0].MessageID != question.AnswerMessageID) {
			return fmt.Errorf("decision %q agreement evidence must be the paired answer message", decision.ID)
		}
		lastNumber := 0
		for index, event := range decision.Events {
			if index > 0 && event.Kind == "agreement" {
				return fmt.Errorf("decision %q has a duplicate agreement event", decision.ID)
			}
			if !oneOf(event.Kind, "agreement", "condition", "rescission") {
				return fmt.Errorf("decision %q has unsupported event kind %q", decision.ID, event.Kind)
			}
			message, exists := messageByID[event.MessageID]
			if !exists {
				return fmt.Errorf("decision %q event refers to missing message", decision.ID)
			}
			if message.Number <= lastNumber {
				return fmt.Errorf("decision %q events must follow message order", decision.ID)
			}
			lastNumber = message.Number
		}
	}
	return nil
}

func Evaluate(h History) Report {
	report := Report{Mode: "fixture", Status: StatusEvaluated, Items: make([]ItemResult, 0, len(h.Decisions))}
	if err := h.Validate(); err != nil {
		report.Status = StatusUnresolved
		report.Reasons = append(report.Reasons, "history validation failed: "+err.Error())
		for _, decision := range h.Decisions {
			report.Items = append(report.Items, ItemResult{
				ID: decision.ID, Status: ItemUnresolved,
				Reason: "history metadata is incomplete or inconsistent",
			})
		}
		return report
	}
	byMessage := make(map[string]Message, len(h.Messages))
	for _, message := range h.Messages {
		byMessage[message.ID] = message
	}
	byQuestion := make(map[string]Question, len(h.Questions))
	for _, question := range h.Questions {
		byQuestion[question.RequestID] = question
	}
	if h.Source.Kind != "synthetic_fixture" {
		report.Status = StatusUnresolved
		report.Reasons = append(report.Reasons, "live production evaluator is unavailable; only synthetic fixtures are evaluated")
	}
	if h.Completeness.Status != "pass" {
		report.Status = StatusUnresolved
		report.Reasons = append(report.Reasons, "parent-declared history completeness is unresolved")
	}
	if h.Completeness.SourceCount != h.Completeness.InputCount || h.Completeness.InputCount != len(h.Messages) {
		report.Status = StatusUnresolved
		report.Reasons = append(report.Reasons, "source and input message counts do not reconcile")
	}
	inputReady := report.Status == StatusEvaluated
	unresolvedItems := false
	for _, decision := range h.Decisions {
		item := ItemResult{ID: decision.ID, Status: ItemUnresolved, Reason: "fixture lacks a complete authorized question and answer pair"}
		question, exists := byQuestion[decision.QuestionID]
		if inputReady && exists && question.Status == "answered" &&
			question.QuestionMessageID != "" && question.AnswerMessageID != "" &&
			messageHasText(byMessage[question.QuestionMessageID], question.Prompt) &&
			messageHasText(byMessage[question.AnswerMessageID], question.AnswerText) {
			choice := choiceFor(question.Options, question.AnsweredChoiceID)
			if choice.Text != "" && strings.TrimSpace(choice.Text) == strings.TrimSpace(question.AnswerText) {
				item.Choice = choice.Text
				item.Status = ItemAgreed
				item.Reason = "the supplied answer selects the recorded choice"
				item.Evidence = append(item.Evidence,
					evidenceFor(byMessage[question.QuestionMessageID]),
					evidenceFor(byMessage[question.AnswerMessageID]))
				for _, event := range decision.Events {
					switch event.Kind {
					case "condition":
						item.Status = ItemConditional
						item.Reason = "later record limits the decision: " + byMessage[event.MessageID].Text
						item.Evidence = append(item.Evidence, evidenceFor(byMessage[event.MessageID]))
					case "rescission":
						item.Status = ItemRescinded
						item.Reason = "later record rescinds the decision: " + byMessage[event.MessageID].Text
						item.Evidence = append(item.Evidence, evidenceFor(byMessage[event.MessageID]))
					}
				}
			}
		}
		if !inputReady {
			item.Status = ItemUnresolved
			item.Reason = "input provenance or parent-declared completeness is not verified for this fixture"
		}
		if item.Status == ItemUnresolved {
			unresolvedItems = true
		}
		report.Items = append(report.Items, item)
	}
	if unresolvedItems && report.Status == StatusEvaluated {
		report.Status = StatusUnresolved
		report.Reasons = append(report.Reasons, "one or more items lack a complete question and answer pairing")
	}
	return report
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}
func messageHasText(message Message, expected string) bool {
	return strings.TrimSpace(message.ID) != "" && strings.TrimSpace(message.Text) == strings.TrimSpace(expected)
}
func choiceFor(options []Choice, id string) Choice {
	for _, option := range options {
		if option.ID == id {
			return option
		}
	}
	return Choice{}
}
func evidenceFor(message Message) Evidence {
	return Evidence{MessageID: message.ID, Number: message.Number, Text: message.Text}
}
