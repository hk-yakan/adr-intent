package main

import (
	"bytes"
	"context"
	"errors"
	"github.com/hk-yakan/adr-intent/internal/adrintent"
	"testing"
	"time"
)

func TestDirectPreflightRejectsUnapprovedBytes(t *testing.T) {
	c := scenarios()[0]
	h := adrintent.History{SchemaVersion: 1,
		Source:       adrintent.Source{Kind: "host_record", Host: "codex-cli", HostVersion: "test", Reference: "synthetic", AuthorizationReference: "test"},
		Scope:        adrintent.Scope{First: 1, Last: 2, FrozenAt: time.Now().UTC().Format(time.RFC3339)},
		Completeness: adrintent.Completeness{Status: "pass", SourceCount: 2, InputCount: 2, Reconciler: "test", Limitations: "synthetic"}}
	appendRecord(&h, "u", "", "user", c.turns[0].user, "fixture")
	appendRecord(&h, "a", "", "assistant", c.turns[0].assistant, "fixture")
	for _, p := range []string{"gemini", "openai"} {
		refs := c.payloads(p)
		called := false
		report := adrintent.EvaluateDirect(context.Background(), p, h, c.draft(), func(provider string, bodies [2][]byte) (string, error) {
			called = true
			for i, b := range bodies {
				if err := c.checkDirectPayload(p, i, refs[i], b); err != nil {
					t.Fatal(err)
				}
				for _, bad := range [][]byte{
					bytes.Replace(b, []byte(c.turns[0].user), []byte("extra "+c.turns[0].user), 1),
					bytes.Replace(b, []byte(questionKey(i)), []byte("extra"), 1),
					bytes.Replace(b, []byte("{"), []byte(`{"extra":true,`), 1),
					bytes.Replace(b, []byte("instructions"), []byte("changed"), 1),
					bodies[1-i],
				} {
					if c.checkDirectPayload(p, i, refs[i], bad) == nil {
						t.Fatal("unapproved body accepted")
					}
				}
			}
			return "", errors.New("preflight")
		})
		if !called || report.Requests != 0 {
			t.Fatalf("%s preflight not isolated", p)
		}
	}
}
