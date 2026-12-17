package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

const maxInputFileBytes = 256 * 1024

func run(args []string, stdout, stderr io.Writer) int {
	return runWithInput(args, os.Stdin, stdout, stderr)
}

func runWithInput(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] != "evaluate" {
		if err := manage(args, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "使用法: adr-intent evaluate --adr docs/adr/draft.md | evaluate --mode raw --provider gemini|openai --input request.json")
		return 2
	}
	flags := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "live", "評価方式: live または raw")
	inputPath := flags.String("input", "", "raw 要求 JSON")
	adrPath := flags.String("adr", "", "live で検証する ADR Markdown（必須、会話履歴 JSON は標準入力）")
	provider := flags.String("provider", os.Getenv("ADR_INTENT_PROVIDER"), "提供者: gemini（既定）または openai")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return 2
	}
	if *mode == "raw" && *inputPath == "" {
		fmt.Fprintln(stderr, "--input が必要です")
		return 2
	}
	if *mode == "raw" {
		if *adrPath != "" {
			fmt.Fprintln(stderr, "raw に --adr は指定できません")
			return 2
		}
		return runRaw(*inputPath, *provider, stdout, stderr)
	}
	if *mode != "live" || *inputPath != "" {
		fmt.Fprintln(stderr, "--input は raw 専用です")
		return 2
	}
	return runManual(*adrPath, *provider, stdin, stdout, stderr, evaluateLive)
}

func evaluateLive(provider string, historyBytes, adr []byte, match func() bool) adrintent.LiveReport {
	history, err := decodeTranscript(historyBytes)
	if err != nil {
		return unresolved(err.Error())
	}
	provider, err = providerName(provider)
	if err != nil {
		return unresolved(err.Error())
	}
	var active *reservation
	report := adrintent.EvaluateDirect(context.Background(), provider, history, string(adr), func(p string, b [2][]byte) (string, error) { return approve(p, b, historyBytes, adr, match, &active) })
	if active != nil {
		defer active.lock.Close()
		if err := active.settle(report.Requests, report.Usage.RequestsMeasured, report.Usage.InputTokens); err != nil {
			return unresolved("費用未確定。上限予約を保持しました")
		}
		if report.Requests > report.Usage.RequestsMeasured {
			report.Reason += "（費用未確定。送信済みの予約を保持）"
		}
	}
	return report
}

func unresolved(reason string) adrintent.LiveReport {
	return adrintent.LiveReport{Mode: "live", Verdict: adrintent.StatusUnresolved, Reason: reason}
}

func readInput(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("通常ファイルを参照できません")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ファイルを開けません")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxInputFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ファイルを読み取れません")
	}
	if len(data) > maxInputFileBytes || !utf8.Valid(data) {
		return nil, fmt.Errorf("入力ファイルが %d バイトを超えるか UTF-8 ではありません", maxInputFileBytes)
	}
	return data, nil
}

func emit(stdout, stderr io.Writer, value any, yes bool) int {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		fmt.Fprintf(stderr, "encode report: %v\n", err)
		return 1
	}
	if !yes {
		return 1
	}
	return 0
}
