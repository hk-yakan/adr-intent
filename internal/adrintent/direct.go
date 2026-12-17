package adrintent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Permit is called after the initial requests pass local validation.
// A NO may trigger one diagnostic request with the exact same scope input.
type Permit func(provider string, bodies [2][]byte) (string, error)

type directRequest struct {
	Model     string `json:"model"`
	Input     string `json:"input"`
	Questions any    `json:"questions"`
}
type predicate struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
}

func encodeDirect(q bridgeRequest) ([]byte, error) {
	_, model, _ := strings.Cut(q.Model, "/")
	wire := directRequest{model, q.State, q.Questions}
	if strings.HasPrefix(q.Model, "openai/") {
		questions := make([]predicate, 0, len(q.Questions))
		for k, v := range q.Questions {
			questions = append(questions, predicate{k, "predicate", v.Instructions})
		}
		sort.Slice(questions, func(i, j int) bool { return questions[i].Name < questions[j].Name })
		wire.Questions = questions
	}
	return json.Marshal(wire)
}

var invalidDecision = errors.New("回答または使用量を確認できません。追加送信を停止しました")

func decodeDirect(raw []byte, q bridgeRequest) (bridgeResponse, error) {
	var out bridgeResponse
	var wire struct {
		Model   string
		Answers json.RawMessage
		Usage   struct {
			Input       *int `json:"input_tokens"`
			Output      *int `json:"output_tokens"`
			TotalInput  *int `json:"total_input_tokens"`
			TotalOutput *int `json:"total_output_tokens"`
		}
	}
	if json.Unmarshal(raw, &wire) != nil {
		return out, invalidDecision
	}
	provider, model, _ := strings.Cut(q.Model, "/")
	if wire.Model != "" && wire.Model != model {
		return out, invalidDecision
	}
	in, output := wire.Usage.TotalInput, wire.Usage.TotalOutput
	out.Answers = map[string]json.RawMessage{}
	if provider == "openai" {
		in, output = wire.Usage.Input, wire.Usage.Output
		var answers []struct {
			Name, Type  string
			Probability *float64
		}
		if json.Unmarshal(wire.Answers, &answers) != nil {
			return out, invalidDecision
		}
		for _, a := range answers {
			if a.Type != "predicate" || a.Probability == nil || out.Answers[a.Name] != nil {
				return out, invalidDecision
			}
			out.Answers[a.Name], _ = json.Marshal(map[string]any{"type": "noul", "noul": *a.Probability})
		}
	} else {
		dec := json.NewDecoder(bytes.NewReader(wire.Answers))
		if t, _ := dec.Token(); t != json.Delim('{') {
			return out, invalidDecision
		}
		for dec.More() {
			t, err := dec.Token()
			k, ok := t.(string)
			var answer json.RawMessage
			if err != nil || !ok || out.Answers[k] != nil || dec.Decode(&answer) != nil {
				return out, invalidDecision
			}
			out.Answers[k] = answer
		}
	}
	if in == nil || output == nil || *in <= 0 || *in > 1050000 || *output != 0 || len(out.Answers) != len(q.Questions) {
		return out, invalidDecision
	}
	for k := range q.Questions {
		d := LiveDecision{Key: k}
		d.apply(out)
		if d.Score == nil {
			return out, invalidDecision
		}
	}
	out.Usage = &struct {
		Input  *int `json:"input_tokens"`
		Output *int `json:"output_tokens"`
	}{in, output}
	return out, nil
}

func directCall(ctx context.Context, client *http.Client, key string, q bridgeRequest, body []byte) (bridgeResponse, error) {
	raw, err := postDecision(ctx, client, key, strings.HasPrefix(q.Model, "openai/"), body)
	if err != nil {
		return bridgeResponse{}, err
	}
	return decodeDirect(raw, q)
}

func postDecision(ctx context.Context, client *http.Client, key string, openai bool, body []byte) ([]byte, error) {
	url := "https://generativelanguage.googleapis.com/v1beta/decisions"
	if openai {
		url = "https://api.openai.com/v1/decisions"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil || key == "" {
		return nil, errors.New("接続設定が不正です")
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	if openai {
		req.Header.Set("Authorization", "Bearer "+key)
	} else {
		req.Header.Set("x-goog-api-key", key)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("通信障害。費用未確定のため停止しました")
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		return nil, errors.New("レート制限のため停止しました")
	}
	if res.StatusCode != 200 {
		return nil, errors.New("判定 API エラー。追加送信を停止しました")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil || len(raw) > maxResponseBytes {
		return nil, invalidDecision
	}
	return raw, nil
}

func EvaluateDirect(ctx context.Context, provider string, h History, md string, permit Permit) LiveReport {
	cfg, err := NewLiveConfig(provider, "")
	if err != nil || permit == nil {
		return LiveReport{Verdict: StatusUnresolved, Reason: "提供者または送信許可が不正です"}
	}
	return evaluate(ctx, cfg, h, md, permit, nil)
}
