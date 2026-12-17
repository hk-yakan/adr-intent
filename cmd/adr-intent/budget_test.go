package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunBudget(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, rate := range []int64{3, 27} {
		r := &reservation{rate: rate}
		if r.reserveRun(0) == nil || r.reserveRun(257) == nil {
			t.Fatal("invalid request count")
		}
		if err := r.reserveRun(2); err != nil || r.Limit != 2*rate || r.Requests != 2 || r.Uncertain != 2*rate {
			t.Fatal(r, err)
		}
		if r.reserveRun(2) == nil || r.settle(3, 3, 100) == nil || r.settle(1, 2, 100) == nil {
			t.Fatal("invalid reservation or usage")
		}
		if err := r.settle(1, 0, 0); err != nil || r.Spent != rate || r.Uncertain != rate || r.Attempts != 1 {
			t.Fatal(r, err)
		}
		next := &reservation{rate: rate}
		if err := next.reserveRun(2); err != nil || next.Spent != 2*rate {
			t.Fatal(next, err)
		}
		if err := next.settle(2, 2, 2200); err != nil || next.Spent != 1 || next.Uncertain != 0 {
			t.Fatal(next, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
		t.Fatal("判定時に設定ディレクトリを作成しました")
	}
}
