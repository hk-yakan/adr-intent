package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Persist digests, never the conversation or the ADR body. Concurrent sessions
// in the same workspace invalidate one another instead of sharing a verdict.
type gateState struct {
	Session string
	Before  map[string]string
	Checked map[string]receipt
}
type receipt struct{ Digest, History string }

func gateFile() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	base, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "gate-"+fingerprint([]byte(wd))+".json"), nil
}
func readGate() (gateState, error) {
	var s gateState
	path, err := gateFile()
	if err != nil {
		return s, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	if err == nil && (s.Before == nil || s.Checked == nil || s.Session == "") {
		err = errors.New("Hook の記録が不完全です")
	}
	return s, err
}
func writeGate(s gateState) error {
	p, err := gateFile()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".gate-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), p)
}
func snapshot() (map[string]string, error) {
	out := map[string]string{}
	dir := "docs/adr"
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "index.md" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("ADR の参照先を確認できません")
		}
		b, err := readInput(p)
		if err != nil {
			return nil, err
		}
		out[p] = fingerprint(b)
	}
	return out, nil
}
func beginCheck(path string) (string, error) {
	s, err := readGate()
	if err != nil {
		return "", err
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(wd, abs)
	if err != nil || filepath.Dir(rel) != "docs/adr" || !strings.HasSuffix(rel, ".md") || filepath.Base(rel) == "index.md" {
		return "", errors.New("Hook の対象外です")
	}
	delete(s.Checked, rel)
	delete(s.Before, rel)
	return s.Session, writeGate(s)
}

func issueReceipt(session, adrPath, inputPath string, adr, history []byte) error {
	s, err := readGate()
	if err != nil || s.Session != session {
		return errors.New("Hook の対象セッションが変更されました")
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	p, err := filepath.Abs(adrPath)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(wd, p)
	if err != nil {
		return err
	}
	input, err := filepath.Abs(inputPath)
	if err != nil {
		return err
	}
	if filepath.Dir(rel) != "docs/adr" || !strings.HasSuffix(rel, ".md") || filepath.Base(rel) == "index.md" {
		return errors.New("Hook の監視対象外です")
	}
	s.Checked[rel] = receipt{fingerprint(adr, history), input}
	return writeGate(s)
}
func hook(event string, in io.Reader, out io.Writer) error {
	var input struct {
		Session string `json:"session_id"`
	}
	if json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&input) != nil || input.Session == "" {
		if event == "start" {
			_ = writeGate(gateState{})
		}
		return warnHook(out, "Hook 入力を確認できません。")
	}
	session := fingerprint([]byte(input.Session))
	now, err := snapshot()
	if err != nil {
		if event == "start" {
			// A failed start must not reuse receipts from the previous prompt.
			_ = writeGate(gateState{})
		}
		return warnHook(out, "docs/adr の本文またはリンク先を確認できません。")
	}
	if event == "start" {
		if err := writeGate(gateState{session, now, map[string]receipt{}}); err != nil {
			return warnHook(out, "ADR の検証記録を保存できません。")
		}
		return nil
	}
	if event != "stop" {
		return warnHook(out, "Hook イベントを確認できません。")
	}
	s, err := readGate()
	if err != nil || s.Session != session {
		return warnHook(out, "今回の ADR 検証記録を確認できません。")
	}
	for path, digest := range now {
		r, checked := s.Checked[path]
		if !checked && s.Before[path] == digest {
			continue
		}
		if !checked {
			return warnHook(out, "変更された ADR は未検証または未合意です。")
		}
		h, he := readInput(r.History)
		a, ae := readInput(path)
		if he != nil || ae != nil || r.Digest != fingerprint(a, h) {
			return warnHook(out, "検証後の ADR または履歴を照合できません。")
		}
	}
	return nil
}

func warnHook(out io.Writer, reason string) error {
	return json.NewEncoder(out).Encode(map[string]string{
		"systemMessage": reason + "対象の ADR は Draft を維持し、未評価または NO を報告してください。自動再送は禁止です。",
	})
}
