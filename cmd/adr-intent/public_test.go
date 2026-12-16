package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPublicCommands(t *testing.T) {
	for _, args := range [][]string{
		{"hook", "start"}, {"hook", "stop"}, {"evaluate", "--mode", "fixture", "--input", "f"},
		{"evaluate", "--mode", "live", "--input", "h", "--adr", "a", "--bridge", "http://127.0.0.1:1"},
		{"evaluate", "--mode", "raw", "--input", "f", "--adr", "a"},
	} {
		var out, err bytes.Buffer
		if run(args, &out, &err) == 0 || out.Len() > 0 {
			t.Fatal(args)
		}
	}
	var out bytes.Buffer
	run([]string{"evaluate", "--help"}, &out, &out)
	if strings.Contains(out.String(), "fixture") || strings.Contains(out.String(), "bridge") || !strings.Contains(out.String(), "raw") {
		t.Fatal(out.String())
	}
}

func TestRawBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, err := acquireBudget("raw", 3)
	if err != nil {
		t.Fatal(err)
	}
	defer r.lock.Close()
	if r.reserveBatch(314, 120, 120) == nil || r.reserveBatch(315, 119, 120) == nil {
		t.Fatal("accepted insufficient allowance")
	}
	if err = r.reserveBatch(315, 120, 120); err != nil {
		t.Fatal(err)
	}
	if err = r.settle(3, 2, 800); err != nil || r.Spent != 4 || r.Uncertain != 3 || r.Attempts != 3 {
		t.Fatal(r.budget, err)
	}
}
