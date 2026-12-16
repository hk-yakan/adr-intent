package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const adrDir = "docs/adr"

func listADRs(path string) ([]string, error) {
	isADR := func(name string) bool {
		return name != "index.md" && strings.HasSuffix(name, ".md")
	}
	if path != "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(wd, abs)
		if err != nil || filepath.Dir(rel) != adrDir || !isADR(filepath.Base(rel)) {
			return nil, errors.New("docs/adr 直下の Markdown を指定してください（index.md を除く）")
		}
		return []string{rel}, nil
	}
	entries, err := os.ReadDir(adrDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && isADR(entry.Name()) {
			paths = append(paths, filepath.Join(adrDir, entry.Name()))
		}
	}
	return paths, nil
}

func runManual(adrPath, provider string, stdout, stderr io.Writer, evaluate evaluator) int {
	paths, err := listADRs(adrPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(paths) == 0 {
		return emit(stdout, stderr, []verification{}, true)
	}
	loadSessions := sync.OnceValues(projectConversations)
	results := make([]verification, 0, len(paths))
	ok := true
	for _, path := range paths {
		result := verify(path, provider, recordPath(path), loadSessions, evaluate)
		results = append(results, result)
		ok = ok && result.Verdict == "yes"
	}
	if adrPath != "" {
		return emit(stdout, stderr, results[0], ok)
	}
	return emit(stdout, stderr, results, ok)
}

func recordPath(path string) string {
	return filepath.Join(".adr-intent", fingerprint([]byte(filepath.ToSlash(path)))+".sha256")
}
