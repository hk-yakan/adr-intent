package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const secretLibrary = "libsecretspec.dylib"

// The existing SecretSpec 0.20.0 package and the release CLI have separate
// signing identities. Select once, never retry a denial with another identity.
const existingCLIHash = "d6870cb57202985b73c5470aa29244602c87a134cc1f0e124b9273b82b03b1f0"

func secretCLI(bin string) string {
	if path, err := exec.LookPath("secretspec"); err == nil && filepath.IsAbs(path) {
		real, err := filepath.EvalSymlinks(path)
		if err == nil && strings.HasPrefix(real, "/nix/store/") && verifiedFile(real, existingCLIHash) {
			return real
		}
	}
	return filepath.Join(bin, "secretspec")
}

// SecretSpec macOS items belong to the executable that registered them.
// Keep the child output private. Never attach stdout or stderr to the caller.
func platformLookup(cli, _, manifest, provider, reason, action, name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := []string{"--file", manifest, "--provider", "keyring", "--profile", provider, "--reason", reason}
	switch action {
	case "status":
		args = append([]string{"check", "--no-prompt"}, args...)
	case "get":
		args = append(append([]string{"get"}, args...), name)
	default:
		return "", errStore
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Dir = filepath.Dir(manifest)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", errKeyTimeout
	}
	if action == "status" {
		if err == nil && strings.Contains(out.String(), "1 found, 0 missing") {
			return "", nil
		}
		if strings.Contains(out.String(), "0 found, 1 missing") {
			return "", errMissing
		}
		return "", errStore
	}
	if err != nil {
		return "", errStore
	}
	key := strings.TrimSpace(out.String())
	if key == "" {
		return "", errMissing
	}
	if strings.ContainsAny(key, "\n\r\x00") {
		return "", errStore
	}
	return key, nil
}
