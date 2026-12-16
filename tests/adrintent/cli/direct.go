package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func checkDirect(ctx context.Context, work, binary, host, provider string, c scenario, expected [2][]byte, live bool) error {
	if c.id != "agreed" {
		return errors.New("合成の正例だけを使用してください")
	}
	input, err := os.ReadFile(filepath.Join(work, "history.json"))
	if err != nil {
		return err
	}
	h, err := adrintent.DecodeLive(bytes.NewReader(input))
	if err != nil {
		return err
	}
	if h.Source.Host != map[string]string{"claude": "claude-code", "codex": "codex-cli"}[host] || h.Source.Kind != "host_record" || len(h.Questions) != 0 || c.match(h.Messages) != nil {
		return errors.New("隔離履歴の照合に失敗")
	}
	checked := false
	stop := errors.New("preflight only")
	report := adrintent.EvaluateDirect(ctx, provider, h, c.draft(), func(p string, bodies [2][]byte) (string, error) {
		if p != provider {
			return "", stop
		}
		for i, b := range bodies {
			if err := c.checkDirectPayload(provider, i, expected[i], b); err != nil {
				return "", stop
			}
			fmt.Printf("preflight host=%s provider=%s request=%d bytes=%d sha256=%x\n", host, p, i+1, len(b), sha256.Sum256(b))
		}
		checked = true
		return "", stop
	})
	if !checked || report.Requests != 0 || report.Reason != stop.Error() {
		return errors.New("送信前の要求確認に失敗")
	}
	if !live {
		return nil
	}
	// Only the synthetic live test drives the product's terminal. Host sessions
	// never receive credentials or an approval mechanism.
	dir := filepath.Join(work, "docs", "adr")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "0001-agreed.md")
	if err = os.WriteFile(path, []byte(c.draft()), 0600); err != nil {
		return err
	}
	driver, err := filepath.Abs("tests/adrintent/cli/live_terminal.py")
	if err != nil {
		return err
	}
	// Replay the reconciled synthetic turns in isolated host logs so the real
	// CLI must discover them without a user-provided history file.
	env, err := testLogs(work, host, path, h)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "python3", "-I", driver, binary, provider, path)
	cmd.Dir, cmd.Stderr, cmd.Env = work, os.Stderr, env
	raw, err := cmd.Output()
	var result adrintent.LiveReport
	if json.Unmarshal(raw, &result) != nil {
		return errors.New("製品の応答を確認できません")
	}
	fmt.Printf("direct host=%s provider=%s case=%s verdict=%s requests=%d measured=%d input=%d output=%d reason=%s\n", host, provider, c.id, result.Verdict, result.Requests, result.Usage.RequestsMeasured, result.Usage.InputTokens, result.Usage.OutputTokens, result.Reason)
	if err != nil || result.Provider != provider || result.Requests != 2 || result.Usage.RequestsMeasured != 2 || c.checkVerdict(result) != nil {
		return errors.New("実 API 試験を停止しました。自動再送しません")
	}
	again := exec.CommandContext(ctx, binary, "evaluate", "--provider", provider, "--adr", path)
	again.Dir, again.Env = work, env
	output, err := again.Output()
	var cached struct {
		Skipped bool `json:"skipped"`
		adrintent.LiveReport
	}
	if err != nil || json.Unmarshal(output, &cached) != nil || !cached.Skipped || cached.Verdict != "yes" || cached.Requests != 0 {
		return errors.New("同じ本文と履歴を再検証しました")
	}
	return nil
}

// Rebuild the native wire format independently from the approved synthetic
// transcript and the already checked question, rejecting extra fields too.
func (c scenario) checkDirectPayload(provider string, index int, reference, actual []byte) error {
	if provider != "openai" && provider != "gemini" {
		return errors.New("unknown provider")
	}
	if err := c.checkPayload(provider, index, reference); err != nil {
		return err
	}
	var ref struct {
		Questions map[string]struct{ Type, Instructions string }
	}
	if err := json.Unmarshal(reference, &ref); err != nil {
		return err
	}
	name := questionKey(index)
	question := ref.Questions[name]
	if question.Type != "noul" || question.Instructions == "" {
		return errors.New("invalid reference question")
	}
	var questions any
	if provider == "openai" {
		questions = []any{struct {
			Name         string `json:"name"`
			Type         string `json:"type"`
			Instructions string `json:"instructions"`
		}{name, "predicate", question.Instructions}}
	} else {
		questions = map[string]any{name: struct {
			Type         string `json:"type"`
			Instructions string `json:"instructions"`
		}{"noul", question.Instructions}}
	}
	expected, err := json.Marshal(struct {
		Model     string `json:"model"`
		Input     string `json:"input"`
		Questions any    `json:"questions"`
	}{strings.TrimPrefix(model(provider), provider+"/"), c.expectedState(index), questions})
	if err != nil || !bytes.Equal(actual, expected) {
		return fmt.Errorf("unexpected %s request %d", provider, index+1)
	}
	return nil
}

func testLogs(work, host, path string, h adrintent.History) ([]string, error) {
	wd, err := filepath.EvalSymlinks(work)
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp(work, "logs-")
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "sessions")
	if host == "claude" {
		dir = filepath.Join(root, "projects", regexp.MustCompile("[^a-zA-Z0-9]").ReplaceAllString(wd, "-"))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if host == "codex" {
		if err := enc.Encode(map[string]any{"timestamp": h.Scope.FrozenAt, "type": "session_meta", "payload": map[string]string{"cwd": wd, "cli_version": "test", "id": "test"}}); err != nil {
			return nil, err
		}
	}
	for _, m := range h.Messages {
		row := map[string]any{"timestamp": h.Scope.FrozenAt, "type": m.Role, "cwd": wd, "sessionId": "test", "version": "test", "message": map[string]string{"role": m.Role, "content": m.Text}}
		if host == "codex" {
			row = map[string]any{"type": "event_msg", "payload": map[string]string{"type": map[string]string{"user": "user_message", "assistant": "agent_message"}[m.Role], "message": m.Text}}
		}
		if err := enc.Encode(row); err != nil {
			return nil, err
		}
	}
	if host == "codex" {
		fmt.Fprintf(&buf, `{"type":"event_msg","payload":{"type":"patch_apply_end","changes":{%q:{}}}}`, path)
	} else {
		fmt.Fprintf(&buf, `{"type":"assistant","sessionId":"test","version":"test","cwd":%q,"message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":%q}}]}}`, wd, path)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.jsonl"), buf.Bytes(), 0600); err != nil {
		return nil, err
	}
	return append(os.Environ(), "CODEX_HOME="+root, "CLAUDE_CONFIG_DIR="+root), nil
}
