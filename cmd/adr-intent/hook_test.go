package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestHookLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	if err := os.MkdirAll("docs/adr", 0700); err != nil {
		t.Fatal(err)
	}
	invoke := func(event string, wantWarning bool) {
		t.Helper()
		var out bytes.Buffer
		err := hook(event, strings.NewReader(`{"session_id":"test"}`), &out)
		if err != nil {
			t.Fatal(err)
		}
		if wantWarning {
			assertWarning(t, out.Bytes())
		} else if out.Len() != 0 {
			t.Fatal(out.String())
		}
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const path = "docs/adr/0001-test.md"
	const history = "history.json"
	invoke("start", false)
	invoke("stop", false)
	write(path, "first")
	write(history, "private conversation")
	invoke("stop", true)
	s, err := readGate()
	if err != nil {
		t.Fatal(err)
	}
	if err := issueReceipt(s.Session, path, history, []byte("first"), []byte("private conversation")); err != nil {
		t.Fatal(err)
	}
	invoke("stop", false)
	file, _ := gateFile()
	raw, err := os.ReadFile(file)
	if err != nil || bytes.Contains(raw, []byte("private conversation")) {
		t.Fatal("history leaked")
	}
	if _, err := beginCheck(path); err != nil {
		t.Fatal(err)
	}
	invoke("stop", true)
	if err := issueReceipt(s.Session, path, history, []byte("first"), []byte("private conversation")); err != nil {
		t.Fatal(err)
	}
	write(history, "updated")
	invoke("stop", true)
	write(history, "private conversation")
	write(path, "second")
	invoke("stop", true)
	invoke("start", false)
	if err := issueReceipt("wrong", path, history, nil, nil); err == nil {
		t.Fatal("session mismatch")
	}
}

func assertWarning(t *testing.T, data []byte) {
	t.Helper()
	var msg map[string]string
	if json.Unmarshal(data, &msg) != nil || len(msg) != 1 || !strings.Contains(msg["systemMessage"], "Draft") {
		t.Fatalf("警告のみを期待しました: %s", data)
	}
}

func TestHookRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	const session = `{"session_id":"test"}`
	check := func(event, input string, warning bool) {
		t.Helper()
		var out bytes.Buffer
		if err := hook(event, strings.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		if warning {
			assertWarning(t, out.Bytes())
		} else if out.Len() != 0 {
			t.Fatal(out.String())
		}
	}
	check("stop", session, true)
	check("start", session, false)
	check("stop", session, false)
	if err := os.MkdirAll("docs/adr", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", "docs/adr/link.md"); err != nil {
		t.Fatal(err)
	}
	check("start", session, true)
	check("stop", session, true)
	writeTarget := func(body string) {
		t.Helper()
		if err := os.WriteFile("docs/adr/missing", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeTarget("first")
	if _, err := readGate(); err == nil {
		t.Fatal("開始失敗後に以前の記録が残っています")
	}
	check("stop", session, true)
	check("start", session, false)
	check("stop", session, false)
	writeTarget("second")
	check("stop", session, true)
	check("stop", `{"session_id":"other","stop_hook_active":true}`, true)
	check("start", "{}", true)
	check("stop", "{}", true)
	t.Setenv("HOME", "")
	check("start", session, true)
	check("stop", session, true)
}
