package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ADR_INTENT_PROVIDER", "")
	if p, e := providerName(""); p != "gemini" || e != nil {
		t.Fatal(p, e)
	}
	var out bytes.Buffer
	if run([]string{"config", "set", "provider", "openai"}, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	if p, e := providerName(""); p != "openai" || e != nil {
		t.Fatal(p, e)
	}
	if p, e := providerName("gemini"); p != "gemini" || e != nil {
		t.Fatal(p, e)
	}
	if saveProvider("other") == nil {
		t.Fatal("invalid provider")
	}
	f := filepath.Join(home, ".config", "adr-intent", "config.toml")
	if err := os.WriteFile(f, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := providerName(""); err == nil {
		t.Fatal("invalid config")
	}
}
func TestBindInputs(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	for _, f := range []string{a, b} {
		if err := os.WriteFile(f, []byte("1"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	match := bindInputs(a, b, []byte("1"), []byte("1"))
	if !match() {
		t.Fatal("initial")
	}
	if err := os.WriteFile(b, []byte("2"), 0600); err != nil {
		t.Fatal(err)
	}
	if match() {
		t.Fatal("changed")
	}
}
