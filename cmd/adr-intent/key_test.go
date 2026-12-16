package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKeyringLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first, err := lockKeyring()
	if err != nil {
		t.Fatal(err)
	}
	if second, err := lockKeyring(); second != nil || err != errKeyBusy {
		t.Fatal("concurrent access was not blocked", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := lockKeyring()
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}

func TestStatusCalls(t *testing.T) {
	t.Setenv("ADR_INTENT_PROVIDER", "openai")
	for _, tc := range []struct {
		args    []string
		result  error
		want    string
		wantErr error
	}{
		{[]string{"config", "show"}, nil, "", nil},
		{[]string{"version"}, nil, "", nil},
		{[]string{"doctor"}, nil, "openai", nil},
		{[]string{"doctor"}, errMissing, "openai", errMissing},
		{[]string{"auth", "status"}, nil, "geminiopenai", nil},
		{[]string{"auth", "status"}, errMissing, "geminiopenai", nil},
		{[]string{"auth", "status"}, errKeyBusy, "gemini", errKeyBusy},
		{[]string{"auth", "status"}, errStore, "gemini", errStore},
		{[]string{"auth", "status"}, errKeyTimeout, "gemini", errKeyTimeout},
	} {
		var calls string
		err := manageWithStatus(tc.args, io.Discard, func(provider string) error {
			calls += provider
			return tc.result
		})
		if err != tc.wantErr || calls != tc.want {
			t.Errorf("%v: calls=%q err=%v", tc.args, calls, err)
		}
	}
}

func TestLookupTimeout(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	v, err := boundedLookup(time.Millisecond, func() (string, error) { <-release; return "late", nil })
	if err != errKeyTimeout || v != "" {
		t.Fatal("missing or successful lookup reported on timeout")
	}
}
func TestKeyringSource(t *testing.T) {
	for _, p := range []string{"keyring", "keyring://", "env", "dotenv", "file", ""} {
		if fromKeyring(&p) != (p == "keyring" || p == "keyring://") {
			t.Fatal(p)
		}
	}
	if fromKeyring(nil) {
		t.Fatal("unknown source")
	}
}
func TestDistributionIntegrity(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile("../../secretspec.toml")
	if err != nil {
		t.Fatal(err)
	}
	put := func(p string, b []byte) {
		t.Helper()
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(root, "secretspec.toml"), schema)
	oldLib, oldCLI := libraryHash, cliHash
	defer func() { libraryHash, cliHash = oldLib, oldCLI }()
	for f, target := range map[string]*string{secretLibrary: &libraryHash, "secretspec": &cliHash} {
		put(filepath.Join(bin, f), []byte(f))
		*target = fmt.Sprintf("%x", sha256.Sum256([]byte(f)))
	}
	t.Chdir(t.TempDir())
	put("secretspec.toml", []byte("wrong project"))
	if _, _, e := secretFiles(bin); e != nil {
		t.Fatal(e)
	}
	put(filepath.Join(bin, secretLibrary), []byte("changed"))
	if _, _, e := secretFiles(bin); e == nil {
		t.Fatal("accepted modified library")
	}
	put(filepath.Join(bin, secretLibrary), []byte(secretLibrary))
	put(filepath.Join(root, "secretspec.toml"), []byte("changed"))
	if _, _, e := secretFiles(bin); e == nil {
		t.Fatal("accepted modified manifest")
	}
}
