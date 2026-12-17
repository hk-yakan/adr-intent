package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestManualTargetRequired(t *testing.T) {
	isolatedLogs(t)
	put(t, "docs/adr/example.md", "example")
	for _, args := range [][]string{
		{"evaluate"}, {"evaluate", "--adr", "docs/adr/index.md"},
		{"evaluate", "--adr", "../example.md"}, {"evaluate", "--adr", "docs/adr/sub/example.md"},
	} {
		var out, stderr bytes.Buffer
		if run(args, &out, &stderr) == 0 || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatal(args, out.String(), stderr.String())
		}
	}
}

func TestManualEvaluatesOnlyRequestedADREveryTime(t *testing.T) {
	wd := isolatedLogs(t)
	const path = "docs/adr/001.md"
	historyText := "承認します"
	put(t, "target", "first")
	put(t, "docs/adr/002.md", "other")
	if err := os.Symlink("../../target", path); err != nil {
		t.Fatal(err)
	}
	calls := 0
	check := func(want string, change bool) {
		t.Helper()
		var out, stderr bytes.Buffer
		before := calls
		code := runManual(filepath.Join(wd, path), "gemini", bytes.NewBufferString(historyText), &out, &stderr, func(_ string, history, adr []byte, match func() bool) adrintent.LiveReport {
			calls++
			if !match() || string(history) != historyText || string(adr) != "first" {
				t.Fatal("指定した ADR と履歴が一致しません")
			}
			if change {
				put(t, "target", "modified")
				return adrintent.LiveReport{Verdict: "yes", Requests: 2}
			}
			return adrintent.LiveReport{Verdict: want, Requests: 2}
		})
		var result verification
		if calls != before+1 || (code == 0) != (want == "yes") || json.Unmarshal(out.Bytes(), &result) != nil ||
			result.ADR != path || result.Verdict != want || result.Requests != 2 || bytes.Contains(out.Bytes(), []byte("skipped")) {
			t.Fatal(code, calls, out.String(), stderr.String())
		}
	}
	check("yes", false)
	if _, err := os.Stat(".adr-intent"); !os.IsNotExist(err) {
		t.Fatal("検証記録が作成されました")
	}
	put(t, ".adr-intent/"+fingerprint([]byte(path))+".sha256", fingerprint([]byte("first"))+"\n")
	check("yes", false)
	historyText = "撤回します"
	check("no", false)
	check("unresolved", true)
}

func TestManualMissingHistory(t *testing.T) {
	isolatedLogs(t)
	const path = "docs/adr/001.md"
	put(t, path, "first")
	put(t, ".codex/sessions/test.jsonl", "invalid")
	var out, stderr bytes.Buffer
	code := runWithInput([]string{"evaluate", "--adr", path}, bytes.NewReader(nil), &out, &stderr)
	var v verification
	if code != 1 || json.Unmarshal(out.Bytes(), &v) != nil || v.Verdict != "unresolved" || v.Requests != 0 || v.Reason != "会話履歴が渡されていません" {
		t.Fatal(code, out.String(), stderr.String())
	}
}
