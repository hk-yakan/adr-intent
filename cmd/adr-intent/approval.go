package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func approve(provider string, bodies [2][]byte, history, adr []byte, match func() bool, active **reservation) (string, error) {
	id := fingerprint([]byte(provider), adr, history, bodies[0], bodies[1])
	return authorize(provider, bodies[:], id, match, active)
}

func authorize(provider string, bodies [][]byte, id string, match func() bool, active **reservation) (string, error) {
	if !match() {
		return "", errors.New("入力が変更されました")
	}
	// The budget covers the complete set of text requests.
	rate := int64(3)
	terms := "https://ai.google.dev/gemini-api/terms"
	if provider == "openai" {
		rate = 27
		terms = "https://developers.openai.com/api/docs/guides/your-data"
	}
	n := int64(len(bodies))
	cents := maxCost(n, rate)
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return "", errors.New("送信許可を確認できる端末がありません")
	}
	defer tty.Close()
	if _, err = fmt.Fprintf(tty, "送信先 %s ／ 保持条件 %s\n契約の保持条件と標準テキスト料金を確認してください。確認できない場合は中止してください。\n送信する%d要求\n", provider, terms, n); err != nil {
		return "", err
	}
	for _, body := range bodies {
		if _, err = fmt.Fprintf(tty, "%q\n", body); err != nil {
			return "", err
		}
	}
	r, err := acquireBudget(id, rate)
	if err != nil {
		return "", err
	}
	reserved := false
	defer func() {
		if !reserved {
			r.lock.Close()
		}
	}()
	fmt.Fprintf(tty, "同じ本文・履歴・提供者の累計 %d/%d 件、%d/%d 米セント（うち費用未確定 %d）。今回の予約は%d件、%d 米セントです。\n", r.Attempts, r.Requests, r.Spent, r.Limit, r.Uncertain, n, cents)
	value, err := prompt("送信を許可する場合は累計上限を「米セント 要求数」で入力（既存枠は use、空欄で中止）> ")
	if err != nil {
		return "", err
	}
	limit, count := r.Limit, r.Requests
	if value != "use" {
		fields := strings.Fields(value)
		if len(fields) != 2 {
			return "", errors.New("送信を中止しました")
		}
		limit, err = strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			return "", errors.New("金額が不正です")
		}
		count, err = strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return "", errors.New("要求数が不正です")
		}
	}
	if limit < r.Spent+int64(cents) || count < r.Attempts+n {
		return "", errors.New("上限不足。送信しません")
	}
	key, err := credential(provider, "get")
	if err != nil {
		return "", err
	}
	if !match() || strings.TrimSpace(key) == "" {
		return "", errors.New("入力の変更またはキー未登録")
	}
	if err = r.reserveBatch(limit, count, n); err != nil {
		return "", err
	}
	reserved = true
	*active = r
	return key, nil
}

func fingerprint(data ...[]byte) string {
	h := sha256.New()
	for _, v := range data {
		fmt.Fprintf(h, "%d:", len(v))
		h.Write(v)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func unchanged(path string, original []byte) bool {
	current, err := readInput(path)
	return err == nil && bytes.Equal(original, current)
}
func bindInputs(historyPath, adrPath string, history, adr []byte) func() bool {
	return func() bool { return unchanged(historyPath, history) && unchanged(adrPath, adr) }
}
