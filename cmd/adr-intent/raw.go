package main

import (
	"context"
	"fmt"
	"io"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func runRaw(path, provider string, stdout, stderr io.Writer) int {
	fail := func(err error) int { fmt.Fprintln(stderr, err); return 1 }
	provider, err := providerName(provider)
	if err != nil {
		return fail(err)
	}
	data, err := readInput(path)
	if err != nil {
		return fail(err)
	}
	bodies, err := adrintent.RawBodies(provider, data)
	if err != nil {
		return fail(err)
	}
	var r *reservation
	key, err := authorize(provider, len(bodies), func() bool { return unchanged(path, data) }, &r)
	if err != nil {
		return fail(err)
	}
	attempts, measured, tokens, sendErr := adrintent.RunRaw(context.Background(), provider, bodies, key, stdout)
	if err := r.settle(attempts, measured, tokens); err != nil {
		return fail(err)
	}
	if sendErr != nil {
		fmt.Fprintf(stderr, "送信試行 %d 件、計測 %d 件。未計測分の費用は未確定です。自動再送しません。\n", attempts, measured)
		return fail(sendErr)
	}
	return 0
}
