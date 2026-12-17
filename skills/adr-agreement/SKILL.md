---
name: adr-agreement
description: ADR の起票・変更と、利用者の依頼による会話との合意検証を行う。
---

# ADR 合意の確認と起票

1. 作業ルートの `docs/adr/` 直下で 1 件のアーキテクチャ判断につき 1 ファイルを使う。利用先の ADR 規約とテンプレートに従う。既存 ADR の改定は対象を Draft に戻して直接更新し、改定履歴を追記する。検証だけの依頼では本文や状態を変更しない。
2. 利用者が合意検証を依頼したときだけ、指定された ADR を対象にする。対象を特定できなければ利用者に確認する。下記の手順で関連する会話を取得し、作業ルートで `adr-intent evaluate --adr docs/adr/0001-example.md` のパスを対象ファイルに置き換えて実行する。配布物の `bin/adr-intent` または PATH 上の同じコマンドを使う。複数の指定があれば 1 件ずつ扱う。
3. 利用者が送信先、対象の会話、後続の条件や撤回、質問と回答、送信本文、費用上限を端末で確認する。発言の欠落や無関係な内容があれば中止する。エージェントは送信を許可せず、金額を入力しない。許可がない場合や費用が未確定の場合に自動再送しない。
4. 対象の ADR と今回の判定を報告し、NO または未評価なら理由を添える。確定した ADR を決定の正本とする。合意検証の結果だけで本文や承認状態を変更しない。

## ADR の記載

起票時は `adr-tools`、構造確認には `adr-validate` が利用できれば使う。標準テンプレートでは、先頭に `# N. Title`（番号と ASCII 英数字・空白・ハイフンの題名）、次に `Date: YYYY-MM-DD` を置く。以下はレベル 2 見出しの順序と必須内容。

1. `Status` は起票時 Draft。利用者の承認後に Accepted、廃止時に Deprecated。
2. `コンテキスト (Context)` に背景・要求・制約を書く。
3. `代替案 (Alternatives)` に異なる案と不採用理由を 1 件以上書く。
4. `決定 (Decision)` に単一の決定を能動態で断定する。CLI が読めるよう、直下の 1 行の箇条書きにする。
5. `結果・影響 (Consequences)` に利点と残る制約・リスクを書く。
6. `順守方法 (Compliance)` に決定を守る仕組みと確認方法を書く。
7. `備考 (Notes)` に関連資料を書く。なければ「該当なし」とする。
8. `改定履歴 (Revisions)` に版・日付・内容を記録する。

仕様の一覧、作業手順、会話の経緯は ADR に混ぜない。既存の英語見出し `## Decision` も検証できる。CLI の決定節の抽出は ADR 全体の規約検査を代替しない。

## 合意に関する会話の取得

### ctx が使える場合（推奨）

作業ルートで次の例の `認証方式` を ADR の決定事項や当時の用語に置き換える。直近の会話を含めるため、最初の検索で索引の更新を待つ。

```sh
ctx search '認証方式' --workspace "$PWD" --primary-only --events --limit 5 --refresh wait
ctx list events --workspace "$PWD" --scope primary --role user --direction descending --limit 10
```

- 検索結果の `Event` を使い、例えば `ctx show event <イベントID> --window 10` で前後の発言を読む。直前だけを遡る場合は `--before 10` を使う。
- 一覧は利用者の発言から候補を探すために使う。さらに遡るには同じ一覧コマンドに `--cursor <next_cursorの値>` を加える。該当する `ctx_event_id` の前後を開き、提案や選択肢も確認する。
- 件数は探索の目安とする。作業場所が一致することを確かめ、必要に応じて `ctx show session <セッションID>` で会話全体を読む。後のセッションで条件が変わったり合意が撤回されたりしていないかも調べる。

### ctx がない場合や検索結果が不足する場合

各ハーネスが自身の履歴取得機能やローカルの会話記録を使い、同じプロジェクトの現在と過去のセッションから該当する履歴を自動で収集する。Claude Code ではプロジェクトの会話記録、Codex ではスレッドのターン履歴や保存済みセッションを参照する。ADR のファイル名、編集記録、決定事項を手掛かりに、利用者の回答と対応する提案、その後の変更・撤回を発言順に確認する。

### 判定用 CLI への受け渡し

取得した会話を次の履歴形式に変換し、UTF-8 の JSON オブジェクト 1 個を `adr-intent evaluate --adr <対象ファイル>` の標準入力へパイプする。ハーネスのプロセス実行機能で入力を渡し、書き込み完了後は標準入力を閉じる。会話をコマンド引数・環境変数・一時ファイルに残さない。許可入力用の端末を確保する。以下は構造を示す合成例であり、実際の判定には使わない。

```json
{
  "schema_version": 1,
  "source": {"kind": "host_record", "host": "codex-cli", "host_version": "test", "reference": "test-session", "authorization_reference": "terminal"},
  "scope": {"first": 1, "last": 2, "frozen_at": "2026-01-01T00:00:00Z"},
  "messages": [
    {"number": 1, "id": "a", "role": "assistant", "actor": "assistant", "source_locator": "test-session/a", "text": "Use the shared server?"},
    {"number": 2, "id": "b", "role": "user", "actor": "user", "source_locator": "test-session/b", "text": "Yes, for staging only."}
  ],
  "questions": [],
  "completeness": {"status": "pass", "reconciler": "test", "source_count": 2, "input_count": 2, "limitations": "synthetic"}
}
```

- ctx では特定したセッションを `ctx list events --session <セッションUUID> --direction ascending` で読み、必要なページを取得する。検索結果の抜粋を使わず、該当範囲の発言を順に並べる。各発言の `ctx_event_id`、`role`、`text` をそれぞれ `id`、`role`、`text` に対応させる。出典位置、発言者、取得元と版、範囲の確定時刻は実際の値を使う。
- 選択式の質問があるときは `questions` に `request_id`、`question_message_id`、`prompt`、`proposal`、`options`（各要素は `id` と `text`）、`answer_message_id`、`answered_choice_id`、`answer_text`、`status` を入れ、実際の発言と対応させる。自由記述のみの回答から選択肢を推測しない。
- 正本との件数・順序・本文の一致を確認できた場合のみ `pass` とする。履歴が 256 KiB を超える場合や欠落がある場合は切り詰めず、未評価として報告する。

### 送信前の照合

スキルで取得した会話を判定に使う。CLI は独自に会話を探索しない。利用者に履歴 JSON の作成や指定を求めない。会話が特定できない場合や、送信内容に欠落・混入がある場合は送信を中止し、未評価の理由を報告する。
