//go:build isolated_keyring

package main

import (
	"os"
	"testing"

	secretspec "github.com/cachix/secretspec/secretspec-go"
)

// Only the disposable, network-disabled test container creates these markers.
func TestIsolatedKeyring(t *testing.T) {
	if _, err := os.Stat("/.dockerenv"); err != nil || os.Getenv("HOME") != "/home/tester" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Fatal("private test container required")
	}
	phase := os.Getenv("FIXTURE_PHASE")
	if phase != "a" && phase != "c" {
		t.Fatal("invalid test phase")
	}
	t.Setenv("SECRETSPEC_FFI_LIB", "/opt/adr/bin/libsecretspec.so")
	for provider, name := range map[string]string{"gemini": "GEMINI_API_KEY", "openai": "OPENAI_API_KEY"} {
		suffix := phase
		if provider == "openai" {
			suffix = "b"
		}
		b := secretspec.New().WithPath("/opt/adr/secretspec.toml").WithProvider("keyring://").WithProfile(provider).WithReason("isolated synthetic marker check")
		value, err := resolve(b, name, provider, "get")
		if err != nil || value != "synthetic-not-a-credential-"+suffix {
			t.Fatalf("%s: unexpected synthetic marker", provider)
		}
	}
}
