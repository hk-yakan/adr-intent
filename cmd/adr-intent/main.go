package main

import (
	"bytes"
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
	if len(args) > 0 && args[0] != "evaluate" {
		if err := manage(args, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "使用法: adr-intent evaluate --mode live --input history.json --adr draft.md | evaluate --mode raw --provider gemini|openai --input request.json")
		return 2
	}
	flags := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "live", "評価方式: live または raw")
	inputPath := flags.String("input", "", "照合済み履歴または raw 要求 JSON")
	adrPath := flags.String("adr", "", "live で検査する ADR Markdown")
	provider := flags.String("provider", os.Getenv("ADR_INTENT_PROVIDER"), "提供者: gemini（既定）または openai")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return 2
	}
	if *inputPath == "" {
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
	if *mode != "live" || *adrPath == "" {
		fmt.Fprintln(stderr, "evaluate には --adr と --input を指定してください。対応する方式は live と raw です")
		return 2
	}
	return runLive(*inputPath, *adrPath, *provider, stdout, stderr)
}

func runLive(inputPath, adrPath, provider string, stdout, stderr io.Writer) int {
	provider, err := providerName(provider)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	unresolved := func(reason string) int {
		return emit(stdout, stderr, adrintent.LiveReport{Mode: "live", Verdict: adrintent.StatusUnresolved, Reason: reason}, false)
	}
	session, err := beginCheck(adrPath)
	if err != nil {
		return unresolved("Hook の対象を確認できません。Draft を維持します")
	}
	historyBytes, err := readInput(inputPath)
	if err != nil {
		return unresolved("会話履歴を読み込めません: " + err.Error())
	}
	history, err := adrintent.DecodeLive(bytes.NewReader(historyBytes))
	if err != nil {
		return unresolved("会話履歴の構造または境界を確認できません")
	}
	adr, err := readInput(adrPath)
	if err != nil {
		return unresolved("ADR を読み込めません: " + err.Error())
	}
	match := bindInputs(inputPath, adrPath, historyBytes, adr)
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
	if !match() {
		return unresolved("検証中に入力が変更されました")
	}
	if report.Verdict == "yes" && issueReceipt(session, adrPath, inputPath, adr, historyBytes) != nil {
		return unresolved("Hook と本文の一致を確認できません。Draft を維持します")
	}
	return emit(stdout, stderr, report, report.Verdict == "yes")
}

func readInput(path string) ([]byte, error) {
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
