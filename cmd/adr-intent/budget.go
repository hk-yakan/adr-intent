package main

import "errors"

// Counters belong to this invocation only.
type reservation struct {
	Limit, Requests, Spent, Attempts, Uncertain int64
	rate, batch                                 int64
}

func maxCost(n, rate int64) int64 {
	if rate == 3 {
		return (n*262144*10 + 999999) / 1000000
	}
	return n * rate
}

// One explicit invocation reserves only its own bounded request set.
func (r *reservation) reserveRun(n int64) error {
	return r.reserveBatch(r.Spent+maxCost(n, r.rate), r.Attempts+n, n)
}

func (r *reservation) reserveBatch(limit, requests, n int64) error {
	if r.batch != 0 || n < 1 || n > 256 {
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
	return nil
}
func (r *reservation) settle(attempted, measured, tokens int) error {
	if attempted < 0 || r.batch < 1 || int64(attempted) > r.batch || measured < 0 || measured > attempted || tokens < 0 {
		return errors.New("計測不正")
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
		return errors.New("料金を確定できません")
	}
	r.Attempts -= r.batch - int64(attempted)
	r.Uncertain -= reserved - unknown
	r.Spent -= reserved - min(reserved, unknown+charge)
	r.batch = 0
	return nil
}
