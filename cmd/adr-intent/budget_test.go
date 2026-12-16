package main

import "testing"

func TestSharedBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	open := func() *reservation {
		t.Helper()
		r, err := acquireBudget("same", 3)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := open()
	if r.reserve(5, 2) == nil || r.reserve(6, 1) == nil {
		t.Fatal("insufficient budget allowed")
	}
	if err := r.reserve(6, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireBudget("same", 3); err == nil {
		t.Fatal("double reservation")
	}
	if err := r.settle(1, 0, 0); err != nil {
		t.Fatal(err)
	}
	r.lock.Close()
	r = open()
	if r.Spent != 3 || r.Attempts != 1 || r.Uncertain != 3 || r.reserve(6, 2) == nil {
		t.Fatal(r.budget)
	}
	if err := r.reserve(9, 3); err != nil {
		t.Fatal(err)
	}
	if err := r.settle(2, 2, 2200); err != nil {
		t.Fatal(err)
	}
	r.lock.Close()
	r = open()
	defer r.lock.Close()
	if r.Spent != 4 || r.Attempts != 3 || r.Uncertain != 3 {
		t.Fatal(r.budget)
	}
}
func TestInterruptedReservation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, err := acquireBudget("same", 27)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.reserve(54, 2); err != nil {
		t.Fatal(err)
	}
	r.lock.Close()
	r, err = acquireBudget("same", 27)
	if err != nil {
		t.Fatal(err)
	}
	defer r.lock.Close()
	if r.Spent != 54 || r.Uncertain != 54 || r.Attempts != 2 || r.reserve(54, 2) == nil {
		t.Fatal(r.budget)
	}
}
