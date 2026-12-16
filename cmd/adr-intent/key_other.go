package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	secretspec "github.com/cachix/secretspec/secretspec-go"
)

var libraryHash, cliHash string

func verifiedFile(path, expected string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || expected == "" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	digest := sha256.New()
	_, err = io.Copy(digest, f)
	return err == nil && fmt.Sprintf("%x", digest.Sum(nil)) == expected
}
func fromKeyring(source *string) bool {
	return source != nil && strings.TrimSuffix(*source, "://") == "keyring"
}

// Use the product's declaration even when the calling project has its own.
func secretFiles(bin string) (string, string, error) {
	manifest := filepath.Join(filepath.Dir(bin), "secretspec.toml")
	raw, err := os.ReadFile(manifest)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != "4efd437004575b07eb720b7d2b9abecad921691ea0b9e4a408a7246d87c0bdde" {
		return "", "", errStore
	}
	lib := filepath.Join(bin, secretLibrary)
	if !verifiedFile(lib, libraryHash) || !verifiedFile(filepath.Join(bin, "secretspec"), cliHash) {
		return "", "", errStore
	}
	return manifest, lib, nil
}

var errKeyBusy = errors.New("別の adr-intent がキーを操作中です。新しい要求は開始しません")

func lockKeyring() (*os.File, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, errStore
	}
	f, err := os.OpenFile(filepath.Join(dir, "keyring.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, errStore
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errKeyBusy
		}
		return nil, errStore
	}
	return f, nil
}

func credential(provider, action string) (string, error) {
	name := map[string]string{"gemini": "GEMINI_API_KEY", "openai": "OPENAI_API_KEY"}[provider]
	if name == "" {
		return "", errStore
	}
	exe, err := os.Executable()
	if err != nil {
		return "", errStore
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", errStore
	}
	bin := filepath.Dir(exe)
	manifest, lib, err := secretFiles(bin)
	if err != nil {
		return "", err
	}
	lock, err := lockKeyring()
	if err != nil {
		return "", err
	}
	defer lock.Close()
	cli := secretCLI(bin)
	reason := "adr-intent: " + action + " " + provider
	if action == "set" || action == "remove" {
		op := "set"
		if action == "remove" {
			op = "delete"
		}
		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return "", errors.New("本人の端末で実行してください")
		}
		defer tty.Close()
		cmd := exec.Command(cli, op, "--file", manifest, "--provider", "keyring", "--profile", provider, "--reason", reason, name)
		cmd.Dir = filepath.Dir(manifest)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
		if cmd.Run() != nil {
			return "", errStore
		}
		return "", nil
	}
	return platformLookup(cli, lib, manifest, provider, reason, action, name)
}

func sdkLookup(lib, manifest, provider, reason, action, name string) (string, error) {
	if err := os.Setenv("SECRETSPEC_FFI_LIB", lib); err != nil {
		return "", errStore
	}
	b := secretspec.New().WithPath(manifest).WithProvider("keyring://").WithProfile(provider).WithReason(reason)
	return boundedLookup(30*time.Second, func() (string, error) { return resolve(b, name, provider, action) })
}

// An OS access prompt can outlive a noninteractive command. Never interpret
// a timeout as an absent key, and never start a second lookup after timeout.
func boundedLookup(limit time.Duration, fn func() (string, error)) (string, error) {
	type result struct {
		value string
		err   error
	}
	ch := make(chan result, 1)
	go func() { value, err := fn(); ch <- result{value, err} }()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.value, r.err
	case <-timer.C:
		return "", errKeyTimeout
	}
}

var errKeyTimeout = errors.New("SecretSpec の応答待ちが上限に達しました。OS のアクセス確認画面を確認してください")

func resolve(b *secretspec.Builder, name, provider, action string) (string, error) {
	switch action {
	case "status":
		report, err := b.WithNoValues(true).Report()
		if err != nil || report.Profile != provider {
			return "", errStore
		}
		for _, s := range report.Secrets {
			if s.Name == name {
				if s.Status == "resolved" && fromKeyring(s.SourceProvider) && !s.DefaultApplied && !s.AsPath {
					return "", nil
				}
				if s.Status == "missing_required" {
					return "", errMissing
				}
			}
		}
	case "get":
		resolved, err := b.Load()
		if err != nil {
			var missing *secretspec.MissingRequiredError
			if errors.As(err, &missing) {
				return "", errMissing
			}
			return "", errStore
		}
		if resolved.Profile != provider {
			return "", errStore
		}
		s, ok := resolved.Secrets[name]
		if !ok || s.Source != "provider" || !fromKeyring(s.SourceProvider) || s.AsPath || s.Get() == "" {
			return "", errMissing
		}
		return s.Get(), nil
	}
	return "", errStore
}
