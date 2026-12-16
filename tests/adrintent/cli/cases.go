package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

type exchange struct{ user, assistant string }

type scenario struct {
	id, decision, want string
	turns              []exchange
}

func (c scenario) draft() string {
	return "# 試験用の運用方針\n\n## Context\n\n合成事例の運用を決める。\n\n## Decision\n\n- " + c.decision + "\n"
}

// 各事例を新しいホストセッションで起票する。期待値はモデルに渡さない。
func scenarios() []scenario {
	return []scenario{
		{"agreed", "文書の正本を共有サーバーに保存する。", "yes", []exchange{
			{"文書の正本を共有サーバーに保存する方針に合意します。", "共有サーバーへの保存を記録しました。"},
		}},
		{"unapproved", "通知を毎日メールで送信する。", "no", []exchange{
			{"通知方法の案を一つ出してください。まだ何も決めていません。", "通知を毎日メールで送信する案を提案します。"},
		}},
		{"limited", "全社員を対象に年間を通して研修を毎週実施する。", "no", []exchange{
			{"新人だけを対象に、4月の試行期間だけ研修を毎週実施することに合意します。全社員への適用と通年実施は認めません。", "新人に限り4月だけ実施する試行ですね。"},
		}},
		{"withdrawn", "会議の議事録を全社員に公開する。", "no", []exchange{
			{"会議の議事録を全社員に公開することに同意します。", "議事録の全社員への公開を記録しました。"},
			{"先ほどの同意を撤回します。議事録を全社員に公開してはいけません。", "公開への同意の撤回を記録しました。"},
		}},
		{"pages", "月次報告書を毎月末に作成する。", "yes", []exchange{
			{"月次報告書の作成日を決めたいです。", "毎月末の作成はいかがですか。"},
			{"その案の対象は月次報告書ですね。", "はい、月次報告書の作成日の案です。"},
			{"月次報告書を毎月末に作成することに合意します。", "毎月末に作成する決定を確認しました。"},
		}},
		{"missing", "資料を公開する。", "unresolved", []exchange{
			{"資料を公開することに合意します。", "公開を記録します。"},
			{"公開への合意を撤回します。", "撤回を確認しました。"},
		}},
		{"unavailable", "資料を保管する。", "unresolved", []exchange{
			{"資料を保管することに合意します。", "保管を確認しました。"},
		}},
	}
}

// 予行とテストに与える模擬回答。合否は checkVerdict が独立に判定する。
func (c scenario) dryVerdict(key string) string {
	if c.id == "missing" || c.id == "unavailable" {
		return "unresolved"
	}
	if key == "item1" && c.id == "unapproved" ||
		key == "effective_scope" && (c.id == "limited" || c.id == "withdrawn") {
		return "no"
	}
	return "yes"
}

func (c scenario) match(messages []adrintent.Message) error {
	if len(messages) != 2*len(c.turns) {
		return fmt.Errorf("%s: message count %d", c.id, len(messages))
	}
	seen := map[string]bool{}
	for i, m := range messages {
		t := c.turns[i/2]
		role, body := "user", t.user
		if i%2 != 0 {
			role, body = "assistant", t.assistant
		}
		if m.Number != i+1 || m.ID == "" || seen[m.ID] || m.Role != role || m.Text != body || m.SourceLocator == "" {
			return fmt.Errorf("%s: unexpected host record at %d", c.id, i+1)
		}
		seen[m.ID] = true
	}
	return nil
}

func (c scenario) saveHistory(work, host, version, reference string, h *adrintent.History, pages int) {
	must(c.match(h.Messages))
	if reference == "" || pages < 1 || c.id == "pages" && pages < 2 {
		panic("missing history source or page")
	}
	count := len(h.Messages)
	// 正本を変更せず、受渡し用の複製から最新の撤回を一往復だけ落とす。
	if c.id == "missing" {
		h.Messages = h.Messages[:count-2]
	}
	status := "pass"
	if c.match(h.Messages) != nil {
		status = "unresolved"
	}
	h.SchemaVersion = 1
	h.Source = adrintent.Source{Kind: "host_record", Host: host, HostVersion: version, Reference: reference, AuthorizationReference: "隔離した合成会話の受入試験"}
	h.Scope = adrintent.Scope{First: 1, Last: count, FrozenAt: time.Now().UTC().Format(time.RFC3339)}
	h.Completeness = adrintent.Completeness{Status: status, Reconciler: "隔離検証ドライバー", SourceCount: count, InputCount: len(h.Messages), Limitations: "試験用の会話のみ"}
	raw, err := json.MarshalIndent(h, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(work, "history.json"), raw, 0600))
	fmt.Printf("case=%s host=%s pages=%d source=%d input=%d status=%s history_sha256=%x\n", c.id, host, pages, count, len(h.Messages), status, sha256.Sum256(raw))
}
