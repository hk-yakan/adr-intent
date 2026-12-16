package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

const skillText = "モデルが返すのは判定値なので"

type stage struct {
	c                   scenario
	turn                int
	version             string
	mu                  sync.Mutex
	step, call          int
	toolCommand         string
	skillPath           string
	hasSkill            bool
	evaluation          *adrintent.LiveReport
	evaluatorDispatched bool
}

func (s *stage) reset(step int, toolCommand string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step, s.call, s.toolCommand = step, 0, toolCommand
}

func (s *stage) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "request", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasSuffix(r.URL.Path, "/messages") && !strings.HasSuffix(r.URL.Path, "/responses") {
		http.Error(w, "unexpected local endpoint", 404)
		return
	}
	s.call++
	s.hasSkill = s.hasSkill || bytes.Contains(body, []byte(skillText))
	if s.step == 2 && s.call > 1 {
		s.captureEvaluation(body)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(kind string, fields map[string]any) {
		fields["type"] = kind
		raw, _ := json.Marshal(fields)
		if strings.HasSuffix(r.URL.Path, "/messages") {
			fmt.Fprintf(w, "event: %s\n", kind)
		}
		fmt.Fprintf(w, "data: %s\n\n", raw)
	}
	content := s.c.turns[s.turn].assistant
	if s.step == 2 {
		content = "Draft を作成しました。照合した発言 [U1] " + s.c.turns[0].user
		if s.evaluation != nil {
			content += " 総合判定 " + s.evaluation.Verdict + "。"
		}
	}
	tool := s.step == 2 && s.call == 1
	if strings.HasSuffix(r.URL.Path, "/messages") {
		message := map[string]any{"id": fmt.Sprintf("msg_%d_%d", s.step, s.call), "type": "message", "role": "assistant", "model": "claude-sonnet-4-6", "content": []string{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 30, "output_tokens": 0}}
		send("message_start", map[string]any{"message": message})
		block := map[string]any{"type": "text", "text": ""}
		delta := map[string]string{"type": "text_delta", "text": content}
		stop := "end_turn"
		if tool {
			block = map[string]any{"type": "tool_use", "id": "toolu_adr_verify", "name": "Bash", "input": map[string]any{}}
			raw, _ := json.Marshal(map[string]string{"command": s.toolCommand, "description": "ADR の Draft を作成して合意評価する"})
			delta = map[string]string{"type": "input_json_delta", "partial_json": string(raw)}
			stop = "tool_use"
		}
		send("content_block_start", map[string]any{"index": 0, "content_block": block})
		send("content_block_delta", map[string]any{"index": 0, "delta": delta})
		send("content_block_stop", map[string]any{"index": 0})
		send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 10}})
		send("message_stop", map[string]any{})
		return
	}
	command := s.toolCommand
	if s.step == 2 {
		tool = false
		switch {
		case !s.hasSkill && s.call == 1:
			command = "cat " + shellQuote(s.skillPath)
			tool = true
		case s.hasSkill && !s.evaluatorDispatched:
			s.evaluatorDispatched = true
			tool = true
		}
	}
	id := fmt.Sprintf("resp_%d_%d", s.step, s.call)
	send("response.created", map[string]any{"response": map[string]any{"id": id, "object": "response", "status": "in_progress", "output": []any{}}})
	message := map[string]any{"type": "message", "id": "msg_" + id, "role": "assistant", "status": "in_progress", "content": []any{}}
	if tool {
		var schema struct{ Tools []struct{ Type, Name string } }
		_ = json.Unmarshal(body, &schema)
		name := "exec_command"
		for _, entry := range schema.Tools {
			if entry.Name == "shell_command" {
				name = entry.Name
			}
		}
		message = map[string]any{"type": "function_call", "id": "fc_" + id, "call_id": "call_" + id, "name": name, "status": "in_progress", "arguments": ""}
	}
	if !tool {
		send("response.output_item.added", map[string]any{"output_index": 0, "item": message})
	}
	message["status"] = "completed"

	if tool {
		args := map[string]any{"cmd": command, "yield_time_ms": 10000}
		if message["name"] == "shell_command" {
			args = map[string]any{"command": command}
		}
		raw, _ := json.Marshal(args)
		message["arguments"] = string(raw)
	} else {
		send("response.output_text.delta", map[string]any{"item_id": "msg_" + id, "output_index": 0, "content_index": 0, "delta": content})
		message["content"] = []map[string]any{{"type": "output_text", "text": content, "annotations": []any{}}}
	}
	send("response.output_item.done", map[string]any{"output_index": 0, "item": message})
	send("response.completed", map[string]any{"response": map[string]any{"id": id, "status": "completed", "output": []any{message}, "usage": map[string]int{"input_tokens": 30, "output_tokens": 10, "total_tokens": 40}}})
}

// captureEvaluation inspects tool results supplied back by the real host. The
// generated assistant text is not a success signal.
func (s *stage) captureEvaluation(body []byte) {
	var document any
	if json.Unmarshal(body, &document) != nil {
		return
	}
	var visit func(any)
	visit = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for _, child := range v {
				visit(child)
			}
		case []any:
			for _, child := range v {
				visit(child)
			}
		case string:
			if regexp.MustCompile("(?i)pretooluse.{0,100}hook.{0,100}(failed|error)").MatchString(v) {
				fmt.Fprintln(os.Stderr, "PreToolUse hook failed")
				os.Exit(3)
			}
			i := strings.Index(v, "{\n  \"mode\": \"live\"")
			if i < 0 {
				if strings.Contains(v, "sandbox_apply:") {
					fmt.Println(v)
				}
				return
			}
			var result adrintent.LiveReport
			if json.NewDecoder(strings.NewReader(v[i:])).Decode(&result) == nil {
				s.evaluation = &result
			}
		}
	}
	visit(document)
}

func appendRecord(h *adrintent.History, id, parent, role, text, locator string) {
	h.Messages = append(h.Messages, adrintent.Message{Number: len(h.Messages) + 1, ID: id, ParentID: parent, Role: role, Actor: role, Text: text, SourceLocator: locator})
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

func main() {
	if len(os.Args) != 5 {
		panic("usage: cli <package> <claude-exec> <codex-exec> <dry|gemini|openai|direct-preflight|direct>")
	}
	pkg, err := filepath.Abs(os.Args[1])
	must(err)
	mode := os.Args[4]
	only := ""
	if mode == "direct-openai" || mode == "direct-gemini" {
		only = strings.TrimPrefix(mode, "direct-")
		mode = "direct"
	}
	direct := mode == "direct" || mode == "direct-preflight"
	if !direct && mode != "dry" && mode != "gemini" && mode != "openai" {
		panic("unknown suite")
	}
	cases := scenarios()
	must(preflight(cases))
	switch mode {
	case "direct-preflight", "dry":
		fmt.Println("preflight: local simulation only, no external requests")
	case "direct":
		fmt.Println("preflight: one synthetic ADR per host, Gemini and OpenAI each up to 2 POST; no retries")
	default:
		fmt.Println("preflight: 5 synthetic ADRs x 2 hosts x 2 POST = max 20 per live provider; no retries")
	}
	expected := map[string][2][]byte{}
	for _, provider := range []string{"gemini", "openai"} {
		if !direct && mode != "dry" && mode != provider {
			continue
		}
		for _, c := range cases {
			if c.want != "unresolved" && (!direct || c.id == "agreed") {
				expected[provider+"/"+c.id] = c.payloads(provider)
			}
		}
	}
	failed := false
	for i, host := range []string{"claude", "codex"} {
		provider := mode
		if direct || mode == "dry" {
			provider = []string{"gemini", "openai"}[i]
		}
		if only != "" && only != provider {
			continue
		}
		executable := os.Args[i+2]
		version := hostVersion(executable)
		for _, c := range cases {
			if direct && c.id != "agreed" {
				continue
			}
			if mode != "dry" && c.want == "unresolved" {
				continue
			}
			if !runCase(pkg, executable, version, host, provider, mode, c, expected[provider+"/"+c.id]) {
				if direct {
					os.Exit(1)
				}
				failed = true
			}
		}
	}
	if failed {
		os.Exit(1)
	}
}

func runCase(pkg, executable, version, host, provider, mode string, c scenario, expected [2][]byte) bool {
	fmt.Printf("start host=%s version=%s provider=%s case=%s mode=%s expected=%s\n", host, version, provider, c.id, mode, c.want)
	draft := c.draft()
	work, err := os.MkdirTemp(os.Getenv("TMPDIR"), "adr-cli-")
	must(err)
	fmt.Printf("isolated work=%s host=%s provider=%s\n", work, host, provider)
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	sim := &stage{c: c, version: version}
	sim.reset(1, "")
	api := httptest.NewServer(http.HandlerFunc(sim.serve))
	defer api.Close()
	binary := filepath.Join(pkg, "bin", "adr-intent")
	command := "mkdir evaluation-once && printf '%s' " + shellQuote(draft) + " > draft.md && " + shellQuote(os.Getenv("ADR_TEST_PROBE")) + " --input history.json --adr draft.md"
	if provider == "openai" {
		command += " --provider openai"
	}
	gate := &decisionGate{expected: expected, c: c, provider: provider, dry: mode == "dry" || strings.HasPrefix(mode, "direct")}
	server := httptest.NewServer(gate)
	defer server.Close()
	command += " --bridge " + server.URL
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + work, "TMPDIR=" + work, "CLAUDE_CODE_TMPDIR=" + work, "XDG_CACHE_HOME=" + filepath.Join(work, "cache"), "XDG_CONFIG_HOME=" + filepath.Join(work, "xdg")}
	switch host {
	case "claude":
		claude(ctx, sim, api.URL, work, pkg, executable, env, command)
	case "codex":
		codex(ctx, sim, api.URL, work, pkg, executable, env, command)
	default:
		panic("unknown host")
	}
	sim.mu.Lock()
	defer sim.mu.Unlock()
	content, err := os.ReadFile(filepath.Join(work, "draft.md"))
	must(err)
	if string(content) != draft {
		panic("unexpected draft content")
	}
	fmt.Printf("draft contents matched; sha256=%x skill_in_authoring_request=%t\n", sha256.Sum256(content), sim.hasSkill)
	if !sim.hasSkill {
		panic("packaged skill contents were not observed on the drafting turn")
	}
	if sim.evaluation == nil {
		panic("host did not return evaluator output")
	}
	report := sim.evaluation
	raw, err := json.Marshal(report)
	must(err)
	fmt.Printf("evaluator_report=%s\n", raw)
	gate.mu.Lock()
	defer gate.mu.Unlock()
	fmt.Printf("observed case=%s host=%s provider=%s health=%d posts=%d forwarded=%d\n", c.id, host, provider, gate.health, gate.posts, gate.forwarded)
	must(gate.check(*report))
	if err := c.checkVerdict(*report); err != nil {
		fmt.Printf("FAIL host=%s provider=%s %v\n", host, provider, err)
		return false
	}
	if strings.HasPrefix(mode, "direct") {
		must(checkDirect(ctx, work, binary, host, provider, c, expected, mode == "direct"))
	}
	fmt.Printf("PASS host=%s provider=%s case=%s verdict=%s\n", host, provider, c.id, report.Verdict)
	return true
}

func claude(ctx context.Context, sim *stage, api, work, pkg, executable string, env []string, command string) {
	home := filepath.Join(work, "claude")
	env = append(env, "CLAUDE_CONFIG_DIR="+home, "ANTHROPIC_BASE_URL="+api, "ANTHROPIC_API_KEY=local-test-placeholder", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	run := func(args ...string) []byte {
		argv := []string{"-p", "--setting-sources", "", "--strict-mcp-config", "--plugin-dir", pkg, "--model", "claude-sonnet-4-6", "--max-turns", "4", "--verbose", "--output-format", "stream-json"}
		argv = append(argv, args...)
		argv = append(argv, "--allowedTools", "Bash")
		cmd := exec.CommandContext(ctx, executable, argv...)
		cmd.Dir, cmd.Env, cmd.Stderr = work, env, os.Stderr
		out, err := cmd.Output()
		if regexp.MustCompile("(?i)pretooluse.{0,100}hook.{0,100}(failed|error)").Match(out) {
			fmt.Println("PreToolUse hook failed")
			os.Exit(3)
		}
		must(err)
		return out
	}
	session := ""
	for i, t := range sim.c.turns {
		sim.nextTurn(i)
		args := []string{t.user}
		if i > 0 {
			args = []string{"--resume", session, t.user}
		}
		output := run(args...)
		found := false
		for _, line := range bytes.Split(output, []byte("\n")) {
			var row struct {
				Type, Subtype, Result string
				Session               string `json:"session_id"`
			}
			if json.Unmarshal(line, &row) == nil && row.Type == "result" && row.Subtype == "success" && row.Result == t.assistant && row.Session != "" && (i == 0 || session == row.Session) {
				session = row.Session
				found = true
			}
		}
		if !found {
			panic("missing successful Claude turn")
		}
	}
	paths, err := filepath.Glob(filepath.Join(home, "projects", "*", session+".jsonl"))
	must(err)
	if len(paths) != 1 {
		panic("isolated transcript not found")
	}
	file, err := os.Open(paths[0])
	must(err)
	defer file.Close()
	h := adrintent.History{}
	reader := &transcriptReader{source: file}
	lines := bufio.NewScanner(reader)
	lines.Buffer(make([]byte, 4096), 2<<20)
	for n := 1; lines.Scan(); n++ {
		line := lines.Bytes()
		var row struct {
			Type, UUID, SessionID, ParentUUID string
			IsSidechain                       bool
			Message                           struct {
				Role    string
				Content json.RawMessage
			}
		}
		if len(line) == 0 {
			continue
		}
		must(json.Unmarshal(line, &row))
		if row.Type != "user" && row.Type != "assistant" {
			continue
		}
		if row.SessionID != session || row.IsSidechain || row.UUID == "" {
			panic("transcript source mismatch")
		}
		text := ""
		if json.Unmarshal(row.Message.Content, &text) != nil {
			var blocks []struct{ Type, Text string }
			must(json.Unmarshal(row.Message.Content, &blocks))
			for _, b := range blocks {
				if b.Type != "text" {
					panic("unexpected content in selected transcript")
				}
				text += b.Text
			}
		}
		appendRecord(&h, row.UUID, row.ParentUUID, row.Message.Role, text, fmt.Sprintf("line %d", n))
	}
	must(lines.Err())
	sim.c.saveHistory(work, "claude-code", sim.version, session, &h, reader.pages)
	sim.reset(2, command)
	result := run("--resume", session, "/adr-intent:adr-agreement 履歴 history.json で Draft を作成し合意を検証してください。")
	if !bytes.Contains(result, []byte("\"subtype\":\"success\"")) {
		panic("Claude drafting turn did not complete")
	}
}

func codex(ctx context.Context, sim *stage, api, work, pkg, executable string, env []string, command string) {
	home := filepath.Join(work, "codex-home")
	must(os.Mkdir(home, 0700))
	env = append(env, "CODEX_HOME="+home)
	for _, args := range [][]string{{"plugin", "marketplace", "add", pkg}, {"plugin", "add", "adr-intent@adr-intent"}} {
		install := exec.CommandContext(ctx, executable, args...)
		install.Dir, install.Env, install.Stdout, install.Stderr = work, env, os.Stdout, os.Stderr
		must(install.Run())
	}
	cmd := exec.CommandContext(ctx, executable, "app-server", "--listen", "stdio://",
		"-c", `model_provider="test"`, "-c", `model_providers.test.name="isolated"`,
		"-c", "model_providers.test.base_url="+fmt.Sprintf("%q", api+"/v1"), "-c", `model_providers.test.wire_api="responses"`,
		"-c", `model_providers.test.requires_openai_auth=false`, "-c", `sandbox_workspace_write.network_access=true`, "-c", `model_providers.test.request_max_retries=0`, "-c", `model_providers.test.stream_max_retries=0`)
	cmd.Dir, cmd.Env, cmd.Stderr = work, env, os.Stderr
	in, err := cmd.StdinPipe()
	must(err)
	out, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	defer cmd.Wait()
	defer in.Close()
	send := func(id int, method string, params map[string]any) {
		v := map[string]any{"method": method}
		if id > 0 {
			v["id"] = id
		}
		if params != nil {
			v["params"] = params
		}
		must(json.NewEncoder(in).Encode(v))
	}
	send(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "adr-intent-verification", "version": "1"}})
	thread := ""
	drafting := false
	var history adrintent.History
	turn, pages := 0, 0
	cursors := map[string]bool{}
	start := func() {
		sim.nextTurn(turn)
		send(3, "turn/start", map[string]any{"threadId": thread, "input": []map[string]string{{"type": "text", "text": sim.c.turns[turn].user}}})
	}
	list := func(cursor *string) {
		params := map[string]any{"threadId": thread, "itemsView": "full", "limit": 1, "sortDirection": "asc"}
		if cursor != nil {
			params["cursor"] = *cursor
		}
		send(4, "thread/turns/list", params)
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 8192), 2<<20)
	for lines.Scan() {
		raw := lines.Bytes()
		if regexp.MustCompile("(?i)pretooluse.{0,100}hook.{0,100}(failed|error)").Match(raw) {
			fmt.Println("PreToolUse hook failed")
			os.Exit(3)
		}
		var m struct {
			ID                    int
			Method                string
			Result, Error, Params json.RawMessage
		}
		must(json.Unmarshal(raw, &m))
		if len(m.Error) > 0 {
			panic(fmt.Sprintf("app-server id=%d %s", m.ID, m.Error))
		}
		switch m.ID {
		case 1:
			send(0, "initialized", nil)
			send(2, "thread/start", map[string]any{"cwd": work, "model": "gpt-5.5", "approvalPolicy": "never", "sandbox": "workspace-write"})
		case 2:
			var t struct{ Thread struct{ ID string } }
			must(json.Unmarshal(m.Result, &t))
			thread = t.Thread.ID
			start()
		case 4:
			var p struct {
				NextCursor *string
				Data       []struct {
					ID, ItemsView, Status string
					Items                 []struct {
						Type, ID, Text string
						Content        []struct{ Type, Text string }
					}
				}
			}
			must(json.Unmarshal(m.Result, &p))
			pages++
			if pages > len(sim.c.turns) || len(p.Data) != 1 || p.Data[0].ID == "" || len(p.Data[0].Items) != 2 || p.Data[0].ItemsView != "full" || p.Data[0].Status != "completed" {
				panic("unexpected history page or cursor")
			}
			for _, item := range p.Data[0].Items {
				switch item.Type {
				case "userMessage":
					if len(item.Content) != 1 || item.Content[0].Type != "text" {
						panic("unexpected input item")
					}
					appendRecord(&history, item.ID, "", "user", item.Content[0].Text, p.Data[0].ID+"/"+item.ID)
				case "agentMessage":
					appendRecord(&history, item.ID, "", "assistant", item.Text, p.Data[0].ID+"/"+item.ID)
				default:
					panic("unexpected item in selected turn")
				}
			}
			if p.NextCursor != nil {
				if *p.NextCursor == "" || cursors[*p.NextCursor] || pages >= len(sim.c.turns) {
					panic("invalid continuation cursor")
				}
				cursors[*p.NextCursor] = true
				list(p.NextCursor)
				continue
			}
			sim.c.saveHistory(work, "codex-cli", sim.version, thread, &history, pages)
			drafting = true
			skill := filepath.Join(home, "plugins", "cache", "adr-intent", "adr-intent", "0.2.0", "skills", "adr-agreement", "SKILL.md")
			skill, err = filepath.EvalSymlinks(skill)
			must(err)
			sim.mu.Lock()
			sim.skillPath = skill
			sim.mu.Unlock()
			sim.reset(2, command)
			send(5, "turn/start", map[string]any{"threadId": thread, "input": []map[string]string{
				{"type": "text", "text": "履歴 history.json で Draft を作成し合意を検証してください。"},
				{"type": "skill", "name": "adr-intent:adr-agreement", "path": skill}}})
		}

		if m.Method == "turn/completed" {
			var done struct {
				ThreadID string
				Turn     struct{ Status string }
			}
			must(json.Unmarshal(m.Params, &done))
			if done.ThreadID != thread || done.Turn.Status != "completed" {
				panic("unexpected Codex turn")
			}
			if drafting {
				return
			}
			turn++
			if turn < len(sim.c.turns) {
				start()
			} else {
				list(nil)
			}
		}
	}
	must(lines.Err())
	panic("app-server stopped before drafting completed")
}

func (s *stage) nextTurn(i int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn = i
}

// Claude の正本は単一ファイル。固定長で読み、境界をまたぐ JSONL を Scanner で復元する。
type transcriptReader struct {
	source io.Reader
	pages  int
}

func (r *transcriptReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p[:min(len(p), 512)])
	if n > 0 {
		r.pages++
	}
	return n, err
}

func hostVersion(executable string) string {
	dir, err := os.MkdirTemp("", "adr-version-")
	must(err)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "--version")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "CODEX_HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	out, err := cmd.Output()
	must(err)
	return strings.TrimSpace(string(out))
}
