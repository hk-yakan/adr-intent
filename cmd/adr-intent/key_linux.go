package main

import "path/filepath"

const secretLibrary = "libsecretspec.so"

func secretCLI(bin string) string { return filepath.Join(bin, "secretspec") }
func platformLookup(_, lib, manifest, provider, reason, action, name string) (string, error) {
	return sdkLookup(lib, manifest, provider, reason, action, name)
}
