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
	digests := map[string][2]string{
		"gemini": {"20b4dba8a7efb993e8f1c0707b87659aeed2327c9058c443090a76be09026f6f", "55aa66f045471dbe76ee7e85c69eaabbd41872c153b0d474973beabafb9cbdbf"},
		"openai": {"179e804a890e62096e21b93a81ae8362ffbccad2873d9c1c26aa29bfd8d61094", "0fe5a52157b90bda5c92866399b2370707cbb7944e62eb4c429d0dd14b009a89"},
	}
	checked := false
	stop := errors.New("preflight only")
	report := adrintent.EvaluateDirect(ctx, provider, h, c.draft(), func(p string, bodies [2][]byte) (string, error) {
		if p != provider {
			return "", stop
		}
		for i, b := range bodies {
			if err := c.checkDirectPayload(provider, i, expected[i], b); err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != digests[provider][i] {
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
	dir := filepath.Join(work, "docs", "adr")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "0001-agreed.md")
	if err = os.WriteFile(path, []byte(c.draft()), 0600); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, binary, "evaluate", "--provider", provider, "--adr", filepath.Join("docs", "adr", filepath.Base(path)))
	cmd.Dir, cmd.Stderr = work, os.Stderr
	cmd.Stdin = bytes.NewReader(input)
	raw, err := cmd.Output()
	var result adrintent.LiveReport
	if json.Unmarshal(raw, &result) != nil {
		return errors.New("製品の応答を確認できません")
	}
	fmt.Printf("direct host=%s provider=%s case=%s verdict=%s requests=%d measured=%d input=%d output=%d reason=%s\n", host, provider, c.id, result.Verdict, result.Requests, result.Usage.RequestsMeasured, result.Usage.InputTokens, result.Usage.OutputTokens, result.Reason)
	if err != nil || result.Provider != provider || result.Requests != 2 || result.Usage.RequestsMeasured != 2 || c.checkVerdict(result) != nil {
		return errors.New("実 API 試験を停止しました。自動再送しません")
	}
	if _, err := os.Stat(filepath.Join(work, ".adr-intent")); !os.IsNotExist(err) {
		return errors.New("プロジェクトに検証記録が作成されました")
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
