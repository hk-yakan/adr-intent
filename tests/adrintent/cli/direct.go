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
	run := func(stdin string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(binary), "adr-intent-hook"), args...)
		cmd.Dir = work
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	session := `{"session_id":"synthetic-product-acceptance"}`
	if _, err = run(session, "start"); err != nil {
		return err
	}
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
	cmd := exec.CommandContext(ctx, "python3", "-I", driver, binary, provider, path)
	cmd.Dir, cmd.Stderr = work, os.Stderr
	raw, err := cmd.Output()
	var result adrintent.LiveReport
	if json.Unmarshal(raw, &result) != nil {
		return errors.New("製品の応答を確認できません")
	}
	fmt.Printf("direct host=%s provider=%s case=%s verdict=%s requests=%d measured=%d input=%d output=%d reason=%s\n", host, provider, c.id, result.Verdict, result.Requests, result.Usage.RequestsMeasured, result.Usage.InputTokens, result.Usage.OutputTokens, result.Reason)
	if err != nil || result.Provider != provider || result.Requests != 2 || result.Usage.RequestsMeasured != 2 || c.checkVerdict(result) != nil {
		return errors.New("実 API 試験を停止しました。自動再送しません")
	}
	output, err := run(session, "stop")
	if err != nil || len(bytes.TrimSpace(output)) != 0 {
		return errors.New("Hook の承認前照合に失敗")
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
