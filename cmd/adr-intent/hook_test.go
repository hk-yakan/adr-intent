package main

import (
	"bytes"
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
	invoke := func(event string, wantBlock bool) {
		t.Helper()
		var out bytes.Buffer
		err := hook(event, strings.NewReader(`{"session_id":"test"}`), &out)
		if err != nil || strings.Contains(out.String(), `"block"`) != wantBlock {
			t.Fatal(err, out.String())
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
