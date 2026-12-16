package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

type evaluator func(provider string, history, adr []byte, match func() bool) adrintent.LiveReport

type verification struct {
	ADR     string `json:"adr"`
	Skipped bool   `json:"skipped"`
	adrintent.LiveReport
}

func verify(adrPath, provider, record string, loadSessions func() ([]conversation, error), evaluate evaluator) verification {
	result := verification{ADR: adrPath}
	fail := func(reason string) verification {
		result.LiveReport = unresolved(reason)
		return result
	}
	adr, err := readInput(adrPath)
	if err != nil {
		return fail("ADR を読み込めません")
	}
	if info, err := os.Lstat(filepath.Dir(record)); err == nil && !info.IsDir() {
		return fail("検証記録の保存先がディレクトリではありません")
	}
	if info, err := os.Lstat(record); err == nil && !info.Mode().IsRegular() {
		return fail("検証記録が通常ファイルではありません")
	}
	previous, err := os.ReadFile(record)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail("検証記録を読み込めません")
	}
	digest := fingerprint(adr) + "\n"
	if string(previous) == digest {
		if !unchanged(adrPath, adr) {
			return fail("照合中に本文が変更されました")
		}
		result.Skipped = true
		result.LiveReport = adrintent.LiveReport{Mode: "live", Verdict: "yes", Reason: "検証済みの ADR 本文と一致しました（会話の再照合なし）"}
		return result
	}
	sessions, err := loadSessions()
	if err != nil {
		return fail("会話記録を取得できません")
	}
	history, err := historyFor(adrPath, sessions)
	if err != nil {
		return fail(err.Error())
	}
	match := func() bool {
		if !unchanged(adrPath, adr) {
			return false
		}
		current, err := projectConversations()
		if err != nil {
			return false
		}
		raw, err := historyFor(adrPath, current)
		return err == nil && bytes.Equal(raw, history)
	}
	if !match() {
		return fail("照合中に入力が変更されました")
	}
	result.LiveReport = evaluate(provider, history, adr, match)
	if !match() {
		result.Verdict = adrintent.StatusUnresolved
		result.Reason = "検証中に入力が変更されました"
	} else if result.Verdict == "yes" {
		if err := saveDigest(record, digest); err != nil {
			result.Verdict = adrintent.StatusUnresolved
			result.Reason = "検証記録を保存できません"
		}
	}
	return result
}

func saveDigest(path, digest string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".digest-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(digest)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
