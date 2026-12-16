//go:build isolated_keyring

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVMKeyring(t *testing.T) {
	home := os.Getenv("HOME")
	wd, _ := os.Getwd()
	root := os.Getenv("TEST_ENV_PLUGIN_DIR")
	if !strings.HasPrefix(home, "/Users/t") || root != filepath.Join(home, "plugin") || wd != filepath.Join(home, "work") || !strings.HasPrefix(os.Args[0], "/Users/Shared/dual-ports-test-env/tests/") {
		t.Fatal("requires the isolated Dual-Ports guest")
	}
	suffix := os.Getenv("FIXTURE_PHASE")
	if suffix != "a" && suffix != "c" {
		t.Fatal("invalid phase")
	}
	for provider, name := range map[string]string{"gemini": "GEMINI_API_KEY", "openai": "OPENAI_API_KEY"} {
		expected := suffix
		if provider == "openai" {
			expected = "b"
		}
		got, err := platformLookup(filepath.Join(root, "bin", "secretspec"), "", filepath.Join(root, "secretspec.toml"), provider, "isolated synthetic marker check", "get", name)
		if err != nil || got != "synthetic-not-a-credential-"+expected {
			t.Fatalf("%s: wrong synthetic marker", provider)
		}
	}
}
