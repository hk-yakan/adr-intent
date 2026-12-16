package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

type conversation struct {
	host, id, version string
	start             time.Time
	messages          []adrintent.Message
	references        []string
}

type logEntry struct {
	Type, Cwd, SessionID, Version, Timestamp string
	IsSidechain, IsMeta                      bool
	Message                                  struct {
		Role    string
		Content json.RawMessage
	}
	Payload struct {
		Type, ID, Cwd, Name       string
		Message, Arguments, Input json.RawMessage
		Version                   string `json:"cli_version"`
		Changes                   map[string]json.RawMessage
	}
}

func (c *conversation) append(role, text string, line int) {
	if strings.TrimSpace(text) == "" {
		return
	}
	id := fmt.Sprintf("%s/%s/%d", c.host, c.id, line)
	c.messages = append(c.messages, adrintent.Message{
		ID: id, Role: role, Actor: role, Text: text, SourceLocator: id,
	})
}

func (c *conversation) claudeMessage(row logEntry, line int) error {
	if row.IsSidechain || row.IsMeta || (row.Type != "user" && row.Type != "assistant") {
		return nil
	}
	if row.SessionID == "" || row.Message.Role != row.Type || c.id != "" && c.id != row.SessionID {
		return errors.New("Claude Code の会話の境界が不明です")
	}
	if row.Cwd == "" {
		return errors.New("Claude Code の作業場所を確認できません")
	}
	c.id, c.version = row.SessionID, row.Version
	var text string
	if json.Unmarshal(row.Message.Content, &text) != nil {
		var blocks []struct {
			Type, Text, Name string
			Input            json.RawMessage
		}
		if err := json.Unmarshal(row.Message.Content, &blocks); err != nil {
			return err
		}
		for _, block := range blocks {
			switch block.Type {
			case "text":
				text += block.Text
			case "tool_use":
				c.trackEdit(block.Name, string(block.Input))
			}
		}
	}
	c.append(row.Type, text, line)
	return nil
}

// Tool arguments establish provenance only. Never include command output or
// internal reasoning in the conversation sent for evaluation.
func (c *conversation) trackEdit(name, input string) {
	switch strings.ToLower(name) {
	case "edit", "write", "multiedit", "apply_patch", "bash", "shell", "shell_command", "exec_command":
		c.references = append(c.references, input)
	default:
		if strings.HasSuffix(name, "__write") || strings.HasSuffix(name, "__update") {
			c.references = append(c.references, input)
		}
	}
}

func readConversation(path, host, wd string) (conversation, error) {
	c := conversation{host: host}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 16<<20)
	for line := 1; scanner.Scan(); line++ {
		b := scanner.Bytes()
		if len(bytes.TrimSpace(b)) == 0 {
			continue
		}
		var row logEntry
		if !utf8.Valid(b) || json.Unmarshal(b, &row) != nil {
			return c, errors.New("会話記録を解析できません")
		}
		if host == "codex" {
			p := row.Payload
			if line == 1 {
				if row.Type != "session_meta" || p.Cwd != wd || p.ID == "" {
					return conversation{}, nil
				}
				c.id, c.version = p.ID, p.Version
			}
			if row.Type == "turn_context" && p.Cwd != "" && p.Cwd != wd {
				return conversation{}, nil
			}
			switch row.Type {
			case "event_msg":
				switch p.Type {
				case "user_message", "agent_message":
					var text string
					if err := json.Unmarshal(p.Message, &text); err != nil {
						return c, err
					}
					role := "user"
					if p.Type == "agent_message" {
						role = "assistant"
					}
					c.append(role, text, line)
				case "patch_apply_end":
					for name := range p.Changes {
						c.references = append(c.references, name)
					}
				}
			case "response_item":
				if p.Type == "function_call" || p.Type == "custom_tool_call" {
					var args, input string
					_ = json.Unmarshal(p.Arguments, &args)
					_ = json.Unmarshal(p.Input, &input)
					c.trackEdit(p.Name, args+input)
				}
			}
		} else {
			if row.Cwd != "" && row.Cwd != wd {
				return conversation{}, nil
			}
			if err := c.claudeMessage(row, line); err != nil {
				return c, err
			}
		}
		if c.start.IsZero() {
			c.start, _ = time.Parse(time.RFC3339Nano, row.Timestamp)
		}
	}
	return c, scanner.Err()
}

var projectEscape = regexp.MustCompile("[^a-zA-Z0-9]")

func projectConversations() ([]conversation, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	var sessions []conversation
	for _, root := range []struct{ host, dir string }{
		{"claude", filepath.Join(claude, "projects", projectEscape.ReplaceAllString(wd, "-"))},
		{"codex", filepath.Join(codex, "sessions")},
		{"codex", filepath.Join(codex, "archived_sessions")},
	} {
		err := filepath.WalkDir(root.dir, func(path string, d os.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) && path == root.dir {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() && root.host == "claude" && path != root.dir {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() || !strings.HasSuffix(path, ".jsonl") {
				return nil
			}
			c, err := readConversation(path, root.host, wd)
			if err != nil {
				return err
			}
			if len(c.messages) != 0 && c.id != "" {
				sessions = append(sessions, c)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].start.Before(sessions[j].start)
	})
	return sessions, nil
}

var errNoHistory = errors.New("この ADR に対応する会話を確認できません")

func historyFor(path string, sessions []conversation) ([]byte, error) {
	pattern := regexp.MustCompile(`(^|[^a-zA-Z0-9_.-])` + regexp.QuoteMeta(filepath.Base(path)) + `($|[^a-zA-Z0-9_.-])`)
	h := adrintent.History{SchemaVersion: 1}
	var sources, versions []string
	for _, c := range sessions {
		related := false
		for _, ref := range c.references {
			related = related || pattern.MatchString(ref)
		}
		for _, m := range c.messages {
			related = related || pattern.MatchString(m.Text)
		}
		if !related {
			continue
		}
		if c.start.IsZero() || c.version == "" {
			return nil, errors.New("会話の時刻またはホストの版を確認できません")
		}
		sources = append(sources, c.host+"/"+c.id)
		versions = append(versions, c.version)
		for _, m := range c.messages {
			m.Number = len(h.Messages) + 1
			h.Messages = append(h.Messages, m)
		}
		h.Scope.FrozenAt = c.start.UTC().Format(time.RFC3339Nano)
	}
	n := len(h.Messages)
	if n == 0 {
		return nil, errNoHistory
	}
	h.Source = adrintent.Source{Kind: "host_record", Host: "local", HostVersion: strings.Join(versions, ","), Reference: strings.Join(sources, ","), AuthorizationReference: "送信時に端末で確認"}
	h.Scope.First, h.Scope.Last = 1, n
	h.Completeness = adrintent.Completeness{Status: "pass", Reconciler: "adr-intent", SourceCount: n, InputCount: n, Limitations: "対象 ADR に言及したローカル会話のテキストのみ"}
	return json.Marshal(h)
}
