package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestDecodeTranscriptRejectsInvalidInput(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("{}"), make([]byte, maxInputFileBytes+1)} {
		if _, err := decodeTranscript(data); err == nil {
			t.Fatal("不正な入力を受理しました")
		}
	}
}

func TestLiveRejectsInvalidStdinBeforeSending(t *testing.T) {
	isolatedLogs(t)
	const path = "docs/adr/test.md"
	put(t, path, "## 決定 (Decision)\n\n- 記録を共有する。\n")
	for _, test := range []struct{ input, reason string }{
		{"", "渡されていません"},
		{"{} {}", "構造または境界"},
		{"\xff", "UTF-8"},
		{strings.Repeat("x", maxInputFileBytes+10), "256 KiB"},
	} {
		var out, stderr bytes.Buffer
		in := strings.NewReader(test.input)
		code := runWithInput([]string{"evaluate", "--adr", path}, in, &out, &stderr)
		var report verification
		if code != 1 || json.Unmarshal(out.Bytes(), &report) != nil || report.Verdict != "unresolved" ||
			report.Requests != 0 || !strings.Contains(report.Reason, test.reason) {
			t.Fatal(code, out.String(), stderr.String())
		}
		if len(test.input) > maxInputFileBytes && in.Len() != 9 {
			t.Fatal("上限を超えて標準入力を読み込みました")
		}
	}
}
