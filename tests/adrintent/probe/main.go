// 合成データとループバック試験専用。プラグインには組み込まない。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func main() {
	input := flag.String("input", "", "履歴")
	adr := flag.String("adr", "", "ADR")
	provider := flag.String("provider", "gemini", "提供者")
	bridge := flag.String("bridge", "", "試験用 URL")
	flag.Parse()
	if *bridge == "" && *adr == "" {
		os.Exit(runFixture(*input, os.Stdout, os.Stderr))
	}
	if *bridge == "" || *adr == "" {
		os.Exit(2)
	}
	cfg, err := adrintent.NewLiveConfig(*provider, *bridge)
	if err != nil {
		os.Exit(2)
	}
	f, err := os.Open(*input)
	if err != nil {
		os.Exit(2)
	}
	h, err := adrintent.DecodeLive(f)
	f.Close()
	if err != nil {
		os.Exit(emit(os.Stdout, os.Stderr, adrintent.LiveReport{Mode: "live", Verdict: adrintent.StatusUnresolved, Reason: "会話履歴の構造または境界を確認できません"}, false))
	}
	md, err := os.ReadFile(*adr)
	if err != nil {
		os.Exit(2)
	}
	report := adrintent.EvaluateLive(context.Background(), cfg, h, string(md))
	os.Exit(emit(os.Stdout, os.Stderr, report, report.Verdict == "yes"))
}

func runFixture(inputPath string, stdout, stderr io.Writer) int {
	input, err := os.Open(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "open input: %v\n", err)
		return 1
	}
	defer input.Close()
	history, err := adrintent.Decode(input)
	if err != nil {
		fmt.Fprintf(stderr, "invalid history: %v\n", err)
		return 1
	}
	report := adrintent.Evaluate(history)
	return emit(stdout, stderr, report, report.Status == adrintent.StatusEvaluated)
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
