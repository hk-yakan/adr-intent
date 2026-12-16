package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// The ledger stores only aggregate counters. Crash recovery keeps the full
// reservation. Amounts are whole US cents, rounded up per request.
type budget struct {
	Limit, Requests, Spent, Attempts, Uncertain int64
}
type reservation struct {
	budget
	path  string
	lock  *os.File
	rate  int64
	batch int64
}

func acquireBudget(id string, rate int64) (*reservation, error) {
	dir, e := configDir()
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	lock, e := os.OpenFile(filepath.Join(dir, "budget.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		lock.Close()
		return nil, errors.New("別の検証が上限を確認中です。送信しません")
	}
	r := &reservation{path: filepath.Join(dir, "budget-"+id+".json"), lock: lock, rate: rate}
	b, e := os.ReadFile(r.path)
	if errors.Is(e, os.ErrNotExist) {
		return r, nil
	}
	if e != nil || json.Unmarshal(b, &r.budget) != nil || r.Limit < 0 || r.Limit > 1e9 || r.Spent < 0 || r.Spent > r.Limit || r.Attempts < 0 || r.Attempts > r.Requests || r.Requests > 1e9 || r.Uncertain < 0 || r.Uncertain > r.Spent {
		lock.Close()
		return nil, errors.New("課金記録が不正です。送信しません")
	}
	return r, nil
}
func (r *reservation) save() error {
	f, e := os.CreateTemp(filepath.Dir(r.path), ".budget-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(r.budget)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), r.path)
}
func (r *reservation) reserve(limit, requests int64) error {
	return r.reserveBatch(limit, requests, 2)
}

func maxCost(n, rate int64) int64 {
	if rate == 3 {
		return (n*262144*10 + 999999) / 1000000
	}
	return n * rate
}

func (r *reservation) reserveBatch(limit, requests, n int64) error {
	if n < 1 || n > 256 {
		return errors.New("要求数が範囲外です")
	}
	cost := maxCost(n, r.rate)
	if limit < r.Spent+cost || requests < r.Attempts+n || limit > 1e9 || requests > 1e9 {
		return errors.New("要求数または金額の上限不足。送信しません")
	}
	r.Limit, r.Requests = limit, requests
	r.batch = n
	r.Attempts += n
	r.Spent += cost
	r.Uncertain += cost
	return r.save()
}
func (r *reservation) settle(attempted, measured, tokens int) error {
	if attempted < 0 || r.batch < 1 || int64(attempted) > r.batch || measured < 0 || measured > attempted || tokens < 0 {
		return errors.New("計測不正。予約額を保持します")
	}
	reserved := maxCost(r.batch, r.rate)
	unknown := maxCost(int64(attempted-measured), r.rate)
	// Upper bound at the highest standard input rate, no cache discount.
	units := int64(10)
	if r.rate == 27 {
		units = 25
	}
	charge := (int64(tokens)*units + 999999) / 1000000
	if charge > int64(measured)*r.rate {
		return errors.New("料金を確定できません。予約額を保持します")
	}
	r.Attempts -= r.batch - int64(attempted)
	r.Uncertain -= reserved - unknown
	r.Spent -= reserved - min(reserved, unknown+charge)
	r.batch = 0
	return r.save()
}
