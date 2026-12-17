package main

import "github.com/hk-yakan/adr-intent/internal/adrintent"

type evaluator func(provider string, history, adr []byte, match func() bool) adrintent.LiveReport

type verification struct {
	ADR string `json:"adr"`
	adrintent.LiveReport
}

func verify(adrPath, provider string, history []byte, evaluate evaluator) verification {
	result := verification{ADR: adrPath}
	fail := func(reason string) verification {
		result.LiveReport = unresolved(reason)
		return result
	}
	adr, err := readInput(adrPath)
	if err != nil {
		return fail("ADR を読み込めません")
	}
	match := func() bool { return unchanged(adrPath, adr) }
	result.LiveReport = evaluate(provider, history, adr, match)
	if !match() {
		result.Verdict = adrintent.StatusUnresolved
		result.Reason = "検証中に入力が変更されました"
	}
	return result
}
