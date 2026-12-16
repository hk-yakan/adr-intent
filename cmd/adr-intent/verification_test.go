package main

import (
	"bytes"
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

func TestVerification(t *testing.T) {
	wd := isolatedLogs(t)
	put(t, "target", "first")
	if err := os.Symlink("target", "draft.md"); err != nil {
		t.Fatal(err)
	}
	const log = ".codex/sessions/a.jsonl"
	put(t, log, codexLog(wd, "draft.md private history"))
	const record = "cache/record"
	calls := 0
	check := func(want string, skipped bool, change bool) {
		t.Helper()
		before := calls
		v := verify("draft.md", "gemini", record, projectConversations, func(_ string, history, adr []byte, match func() bool) adrintent.LiveReport {
			calls++
			if !match() {
				t.Fatal("input mismatch")
			}
			if change {
				put(t, "target", "edited during evaluation")
				return adrintent.LiveReport{Verdict: "yes", Requests: 2}
			}
			return adrintent.LiveReport{Verdict: want, Requests: 2}
		})
		if v.Skipped != skipped || (before == calls) != skipped || v.Verdict != want || (!skipped && v.Requests != 2) {
			t.Fatal(v, calls)
		}
	}
	check("yes", false, false)
	check("yes", true, false)
	original, err := os.ReadFile(record)
	if err != nil || len(original) != 65 || bytes.Contains(original, []byte("private")) {
		t.Fatal("検証記録が不正です")
	}
	put(t, "target", "changed")
	check("no", false, false)
	check("unresolved", false, false)
	data, err := os.ReadFile(record)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("成功時のハッシュ以外が保存されました", err)
	}
	check("yes", false, false)
	put(t, log, codexLog(wd, "draft.md revoked"))
	check("yes", true, false)
	put(t, "target", "revision")
	check("unresolved", false, true)
	check("yes", false, false)
	check("yes", true, false)
	put(t, record, "corrupt")
	check("yes", false, false)
}

func TestManualBatch(t *testing.T) {
	wd := isolatedLogs(t)
	var out, stderr bytes.Buffer
	calls := 0
	check := func(wantCode, wantCalls int) {
		t.Helper()
		out.Reset()
		code := runManual("", "gemini", &out, &stderr, func(_ string, _, _ []byte, _ func() bool) adrintent.LiveReport {
			calls++
			return adrintent.LiveReport{Verdict: "yes"}
		})
		if code != wantCode || calls != wantCalls {
			t.Fatal(code, calls, out.String(), stderr.String())
		}
	}
	check(0, 0)
	put(t, "docs/adr/index.md", "ignored")
	put(t, "docs/adr/1.md", "first")
	put(t, "docs/adr/2.md", "second")
	check(1, 0)
	put(t, ".codex/sessions/a.jsonl", codexLog(wd, "1.md 2.md"))
	check(0, 2)
	check(0, 2)
	put(t, "docs/adr/2.md", "second modified")
	check(0, 3)
	put(t, ".codex/sessions/b.jsonl", codexLog(wd, "2.md withdrawn"))
	check(0, 3)
	put(t, "docs/adr/3.md", "third")
	check(1, 3)
	put(t, ".codex/sessions/a.jsonl", "invalid")
	check(1, 3)
}

func TestSharedSuccessWithoutLocalHistory(t *testing.T) {
	wd := isolatedLogs(t)
	const path = "docs/adr/001.md"
	put(t, path, "approved")
	put(t, ".codex/sessions/test.jsonl", codexLog(wd, "001.md"))
	var out, stderr bytes.Buffer
	if runManual("", "gemini", &out, &stderr, func(_ string, _, _ []byte, _ func() bool) adrintent.LiveReport {
		return adrintent.LiveReport{Verdict: "yes"}
	}) != 0 {
		t.Fatal(out.String(), stderr.String())
	}
	data, err := os.ReadFile(recordPath(path))
	if err != nil {
		t.Fatal(err)
	}
	isolatedLogs(t)
	put(t, path, "approved")
	put(t, recordPath(path), string(data))
	check := func(want int) {
		t.Helper()
		out.Reset()
		code := run([]string{"evaluate"}, &out, &stderr)
		if code != want || !bytes.Contains(out.Bytes(), []byte(`"requests_attempted": 0`)) {
			t.Fatal(code, out.String(), stderr.String())
		}
		if want == 0 && (!bytes.Contains(out.Bytes(), []byte(`"skipped": true`)) || !bytes.Contains(out.Bytes(), []byte("会話の再照合なし"))) {
			t.Fatal(out.String())
		}
	}
	check(0)
	put(t, path, "changed")
	check(1)
	put(t, path, "approved")
	put(t, recordPath(path), string(data[:32])+"invalid\n")
	check(1)
	put(t, recordPath(path), string(data))
	put(t, ".codex/sessions/broken.jsonl", "invalid")
	check(0)
	t.Setenv("HOME", "")
	check(0)
	put(t, path, "modified")
	check(1)
}
