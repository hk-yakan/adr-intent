package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func isolatedLogs(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", wd)
	t.Setenv("CODEX_HOME", filepath.Join(wd, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(wd, ".claude"))
	return wd
}

func codexLog(wd, text string) string {
	return fmt.Sprintf(`{"timestamp":"2026-01-02T00:00:00Z","type":"session_meta","payload":{"id":"one","cwd":%q,"cli_version":"1"}}
{"type":"event_msg","payload":{"type":"user_message","message":%q}}
{"type":"response_item","payload":{"type":"function_call_output","output":"hidden"}}
{"type":"event_msg","payload":{"type":"agent_message","message":"OK"}}
`, wd, text)
}

func TestProjectConversations(t *testing.T) {
	wd := isolatedLogs(t)
	put(t, ".codex/sessions/2026/01/02/one.jsonl", codexLog(wd, "docs/adr/001.md を撤回"))
	put(t, ".codex/sessions/other.jsonl", codexLog(wd+"-other", "001.md unrelated"))
	put(t, filepath.Join(".claude/projects", projectEscape.ReplaceAllString(wd, "-"), "two.jsonl"),
		fmt.Sprintf(`{"type":"user","timestamp":"2026-01-01T00:00:00Z","sessionId":"two","version":"1","cwd":%q,"message":{"role":"user","content":"合意します"}}
{"type":"assistant","sessionId":"two","version":"1","cwd":%q,"message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"docs/adr/001.md","content":"hidden"}}]}}
`, wd, wd))
	sessions, err := projectConversations()
	if err != nil || len(sessions) != 2 {
		t.Fatal(err, len(sessions))
	}
	raw, err := historyFor("docs/adr/001.md", sessions)
	if err != nil || bytes.Contains(raw, []byte("hidden")) || bytes.Contains(raw, []byte("unrelated")) {
		t.Fatal(err)
	}
	h, err := adrintent.DecodeLive(bytes.NewReader(raw))
	if err != nil || len(h.Messages) != 3 || h.Messages[0].Text != "合意します" || h.Messages[1].Text != "docs/adr/001.md を撤回" {
		t.Fatal(err, h.Messages)
	}
	if _, err := historyFor("docs/adr/01.md", sessions); err != errNoHistory {
		t.Fatal(err)
	}
	var record map[string]any
	if json.Unmarshal(raw, &record) != nil || record["schema_version"] != float64(1) {
		t.Fatal("履歴形式が不正です")
	}
}
