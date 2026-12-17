package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

func authorize(provider string, requests int, match func() bool, active **reservation) (string, error) {
	if !match() {
		return "", errors.New("入力が変更されました")
	}
	// The budget covers the complete set of text requests.
	rate := int64(3)
	if provider == "openai" {
		rate = 27
	}
	n := int64(requests)
	r := &reservation{rate: rate}
	if err := r.reserveRun(n); err != nil {
		return "", err
	}
	key, err := credential(provider, "get")
	if err != nil {
		return "", err
	}
	if !match() || strings.TrimSpace(key) == "" {
		return "", errors.New("入力の変更またはキー未登録")
	}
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
