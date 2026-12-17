package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func runManual(adrPath, provider string, stdin io.Reader, stdout, stderr io.Writer, evaluate evaluator) int {
	if adrPath == "" {
		fmt.Fprintln(stderr, "検証する ADR を --adr で指定してください")
		return 2
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	abs, err := filepath.Abs(adrPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	path, err := filepath.Rel(wd, abs)
	if err != nil || filepath.Dir(path) != "docs/adr" || filepath.Base(path) == "index.md" || !strings.HasSuffix(path, ".md") {
		fmt.Fprintln(stderr, "docs/adr 直下の Markdown を指定してください（index.md を除く）")
		return 2
	}
	history, err := readTranscript(stdin)
	if err != nil {
		return emit(stdout, stderr, verification{ADR: path, LiveReport: unresolved(err.Error())}, false)
	}
	result := verify(path, provider, history, evaluate)
	return emit(stdout, stderr, result, result.Verdict == "yes")
}
