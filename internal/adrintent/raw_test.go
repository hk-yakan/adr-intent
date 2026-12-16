package adrintent

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rawTransport func(*http.Request) (*http.Response, error)

func (f rawTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const geminiRaw = `{"model":"gemini-decision-2","input":"配送は明日です","questions":{"soon":{"type":"noul","instructions":"明日か"},"topic":{"type":"choice","instructions":"分類","criteria":{"a":"配送","b":"請求"}},"level":{"type":"score","instructions":"緊急度","criteria":["低","高"]}}}`
const openaiRaw = `{"model":"gpt-6-luna","input":"配送は明日です","questions":[{"name":"soon","type":"predicate","instructions":"明日か"},{"name":"topic","type":"choice","instructions":"分類","choices":[{"value":"a","description":"配送"},{"value":"b","description":"請求"}]},{"name":"level","type":"score","instructions":"緊急度","levels":[{"label":"low","description":"低"},{"label":"high","description":"高"}]}]}`

func TestRawRequests(t *testing.T) {
	for _, tc := range []struct{ p, body, host, reply string }{
		{"gemini", geminiRaw, "generativelanguage.googleapis.com", `{"answers":{"soon":{"noul":1},"topic":{"choice":"a"},"level":{"score":0.8}},"usage":{"total_input_tokens":32,"total_output_tokens":0}}`},
		{"openai", openaiRaw, "api.openai.com", `{"answers":[{"name":"soon","probability":0.9},{"name":"topic","choice":"a"},{"name":"level","score":1}],"usage":{"input_tokens":32,"output_tokens":0,"input_tokens_details":{}}}`},
	} {
		bodies, err := RawBodies(tc.p, []byte("["+tc.body+","+tc.body+","+tc.body+"]"))
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		client := &http.Client{Transport: rawTransport(func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			calls++
			if r.URL.Host != tc.host || r.Method != "POST" || string(b) != tc.body {
				t.Fatal("request changed")
			}
			code := 200
			if calls == 2 {
				code = 429
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
		})}
		var out bytes.Buffer
		n, m, in, err := rawCalls(context.Background(), client, tc.p, bodies, "test-only-marker", &out)
		if err == nil || calls != 2 || n != 2 || m != 1 || in != 32 || out.String() != tc.reply+"\n" {
			t.Fatal(tc.p, n, m, in, err)
		}
	}
}
func TestRejectRawBeforeApproval(t *testing.T) {
	for _, s := range []string{"[]", openaiRaw, "[" + geminiRaw + ",{}]", strings.Replace(geminiRaw, "noul", "predicate", 1), strings.Replace(geminiRaw, `"input":`, `"input":"duplicate","input":`, 1), strings.Replace(geminiRaw, "decision-2", "decision-99", 1)} {
		if _, err := RawBodies("gemini", []byte(s)); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	if _, err := RawBodies("gemini", []byte(strings.Replace(geminiRaw, "decision-2", "decision-1", 1))); err == nil || !strings.Contains(err.Error(), "gemini-decision-2") {
		t.Fatal("旧モデルを送信前に拒否し、移行先を示す必要があります", err)
	}
}

func TestRawArrayKeepsApprovedBytes(t *testing.T) {
	input := []byte("[" + geminiRaw + "," + geminiRaw + "]")
	original := bytes.Clone(input)
	parsed, err := RawBodies("gemini", input)
	if err != nil || !bytes.Equal(input, original) || len(parsed) != 2 {
		t.Fatal("mutated approval input", err)
	}
}
