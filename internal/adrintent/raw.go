package adrintent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

var errRaw = errors.New("raw は指定した提供者の model、テキスト input、questions を含む要求 JSON を指定してください")

// Reject duplicate object members before interpreting a budget or provider.
func uniqueJSON(d *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	tok, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return true
	}
	if delim != '{' && delim != '[' {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			t, e := d.Token()
			k, ok := t.(string)
			if e != nil || !ok || seen[k] {
				return false
			}
			seen[k] = true
		}
		if !uniqueJSON(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func validRawQuestion(q map[string]json.RawMessage, openai bool) bool {
	var kind, instructions string
	if json.Unmarshal(q["type"], &kind) != nil || json.Unmarshal(q["instructions"], &instructions) != nil || strings.TrimSpace(instructions) == "" {
		return false
	}
	switch kind {
	case "predicate":
		return openai
	case "noul":
		return !openai
	case "choice", "score":
		if openai {
			field := "choices"
			if kind == "score" {
				field = "levels"
			}
			var list []map[string]json.RawMessage
			if json.Unmarshal(q[field], &list) != nil || len(list) < 2 {
				return false
			}
			for _, v := range list {
				if kind == "choice" && len(v["value"]) == 0 || kind == "score" && len(v["label"]) == 0 {
					return false
				}
			}
			return true
		}
		if kind == "choice" {
			var values map[string]string
			return json.Unmarshal(q["criteria"], &values) == nil && len(values) >= 2
		}
		var values []string
		return json.Unmarshal(q["criteria"], &values) == nil && len(values) >= 2
	}
	return false
}

// RawBodies keeps the provider's wire representation, including question order.
func RawBodies(provider string, data []byte) ([][]byte, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || !utf8.Valid(data) || !json.Valid(data) || !uniqueJSON(json.NewDecoder(bytes.NewReader(data)), 0) {
		return nil, errRaw
	}
	raw := []json.RawMessage{data}
	if data[0] == '[' {
		raw = nil // Decode into independent storage, never into the approved input.
		if json.Unmarshal(data, &raw) != nil || len(raw) == 0 || len(raw) > 256 {
			return nil, errRaw
		}
	}
	var out [][]byte
	for _, b := range raw {
		var obj map[string]json.RawMessage
		var model, input string
		if len(b) > maxRequestBytes || json.Unmarshal(b, &obj) != nil || len(obj) != 3 || json.Unmarshal(obj["model"], &model) != nil || json.Unmarshal(obj["input"], &input) != nil || strings.TrimSpace(input) == "" {
			return nil, errRaw
		}
		switch provider {
		case "gemini":
			if model != "gemini-decision-2" {
				return nil, errors.New("Gemini の model には gemini-decision-2 を指定してください")
			}
			var qs map[string]map[string]json.RawMessage
			if json.Unmarshal(obj["questions"], &qs) != nil || len(qs) < 1 || len(qs) > 1000 {
				return nil, errRaw
			}
			for name, q := range qs {
				if name == "" || !validRawQuestion(q, false) {
					return nil, errRaw
				}
			}
		case "openai":
			if model != "gpt-6-luna" {
				return nil, errRaw
			}
			var qs []map[string]json.RawMessage
			if json.Unmarshal(obj["questions"], &qs) != nil || len(qs) == 0 {
				return nil, errRaw
			}
			seen := map[string]bool{}
			for _, q := range qs {
				var name string
				if json.Unmarshal(q["name"], &name) != nil || name == "" || seen[name] || !validRawQuestion(q, true) {
					return nil, errRaw
				}
				seen[name] = true
			}
		default:
			return nil, errRaw
		}
		out = append(out, b)
	}
	return out, nil
}

// RunRaw emits one native JSON response per line. It cannot issue an ADR receipt.
func RunRaw(ctx context.Context, provider string, bodies [][]byte, key string, dest io.Writer) (int, int, int, error) {
	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 65 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return rawCalls(ctx, client, provider, bodies, key, dest)
}

func rawCalls(ctx context.Context, client *http.Client, provider string, bodies [][]byte, key string, dest io.Writer) (int, int, int, error) {
	tokens := 0
	for i, b := range bodies {
		if err := ctx.Err(); err != nil {
			return i, i, tokens, err
		}
		raw, err := postDecision(ctx, client, key, provider == "openai", b)
		if err != nil {
			return i + 1, i, tokens, err
		}
		var req struct{ Model string }
		var reply struct {
			Model   string
			Answers json.RawMessage
			Usage   map[string]json.RawMessage
		}
		if json.Unmarshal(b, &req) != nil || !uniqueJSON(json.NewDecoder(bytes.NewReader(raw)), 0) || json.Unmarshal(raw, &reply) != nil || reply.Model != "" && reply.Model != req.Model || len(reply.Answers) == 0 || bytes.Contains(raw, []byte(key)) {
			return i + 1, i, tokens, invalidDecision
		}
		prefix := "total_"
		cap := 262144
		if provider == "openai" {
			prefix = ""
			cap = 1050000
		}
		var in, out int
		out = -1
		if json.Unmarshal(reply.Usage[prefix+"input_tokens"], &in) != nil || json.Unmarshal(reply.Usage[prefix+"output_tokens"], &out) != nil || in <= 0 || in > cap || out != 0 {
			return i + 1, i, tokens, invalidDecision
		}
		tokens += in
		var line bytes.Buffer
		if err := json.Compact(&line, raw); err != nil {
			return i + 1, i + 1, tokens, invalidDecision
		}
		line.WriteByte('\n')
		if _, err := line.WriteTo(dest); err != nil {
			return i + 1, i + 1, tokens, err
		}
	}
	return len(bodies), len(bodies), tokens, nil
}
