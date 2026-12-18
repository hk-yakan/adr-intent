# ADR 合意検証

日本語 | [English](../../en/adr-intent/README.md)

Claude Code、Codex CLI、Antigravity CLI（agy） の `adr-intent:adr-agreement` スキルは、起票した Draft の決定項目を、利用者が承認した範囲の会話と照合する。自動取得した対象セッションのテキスト発言を使い、すべての項目をまとめて API に問い合わせ、適用範囲と後続の変更・撤回を別の要求で確認する。

## 導入と提供者の切替

リポジトリ直下で利用するホストのコマンドを実行する。

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
./scripts/install.sh --agy
```

起動には Bash と、uv または Python 3.11 以上が必要。ソースからの導入には Make と devenv も必要。初回はビルドに必要な依存を取得する。リポジトリ直下では `make adr-dual-source` が自動で実行される。ホストに登録せず、3 ホスト向けのビルドと合成事例の判定を確認するには `make adr-source-stage` を使う。

導入先で Go CLI をビルドし、SecretSpec CLI と共有ライブラリを取得して SHA-256 を照合する。登録が成功すると、Trinity の `[commands]` が `~/.local/bin/adr-intent` を作成または置換する。起動先は最後に登録した配布物の `bin/adr-intent` になる。`~/.local/bin` を PATH に含めてから `adr-intent setup` を実行する。各ホストのプラグイン内にも `bin/adr-intent` が入る。

共通インストーラは Trinity Agent Plugin Kit 0.0.1 の `scripts/README.md` の配置手順に従って同梱し、`tests/adrintent/dual/installer.sha256` で照合する。

## SecretSpec でのキー管理

[SecretSpec Go SDK](https://secretspec.dev/sdk/go/) と [公式配布物 0.20.0](https://github.com/cachix/secretspec/releases/tag/v0.20.0)（Apache-2.0）を使用する。共有ライブラリのロードには [purego 0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2)（Apache-2.0）を使う。ライセンスは配布物の bin 内にある。SecretSpec の宣言には呼出元の作業場所によらず配布物の `secretspec.toml` を使う。

同一 OS ユーザーの keyring でプロジェクト `adr-intent`、プロファイル `gemini` の `GEMINI_API_KEY` と `openai` の `OPENAI_API_KEY` を使う。このプロジェクトに登録済みの場合は再入力不要。同じプロジェクトとプロファイルを使う他の環境にも変更・削除が反映される。旧版の独自登録領域からは自動移行しない。

macOS はキーチェーン、Linux はユーザーの D-Bus セッションとロック解除済みの Secret Service が必要。OS 間でキーを転送しない。Linux は登録状態と参照に Go SDK を使い、登録・更新・削除に同梱 CLI を使う。macOS はすべての操作で同じ SecretSpec CLI を使う。PATH で見つかった Nix 版の実体が検証済みの 0.20.0 の SHA-256 と一致する場合に限り、その実体を使う。それ以外は同梱版を使う。拒否や時間切れで別の実行体には切り替えない。状態確認は値を表示しない。実送信時の値は非公開のパイプから製品メモリにだけ渡す。

登録・更新は `adr-intent auth set gemini`、確認は `adr-intent auth status`、削除は `adr-intent auth remove gemini`。OpenAI は `openai` を指定する。`doctor` は設定と選択中の提供者の登録状態、`version` は版を確認する。

設定だけを見る場合は `adr-intent config show` を使う。`doctor` は選択中の1社、`auth status` は両社のキーにアクセスするため、OS が許可を求める場合がある。保管先でエラーやタイムアウトが起きた場合は確認を打ち切る。

`adr-intent config set provider openai` は3 ホスト共通の `~/.config/adr-intent/config.toml` に提供者名だけを保存する。優先順は `--provider`、`ADR_INTENT_PROVIDER`、保存値、Gemini。`adr-intent config show` は環境変数を反映した値を表示する。

- [Gemini Decisions](https://ai.google.dev/gemini-api/docs/decisions) は `gemini-decision-2` の noul を使う。
- [OpenAI Decisions](https://developers.openai.com/api/reference/resources/decisions/methods/create) は `gpt-6-luna` の predicate を使う。

## Decisions API を直接試す

`evaluate --mode raw` は ADR から設問を作らず、入力した JSON を指定した提供者に送る。合意判定や検証済み記録の発行は行わない。入力にキーや認証ヘッダーを書かない。利用には登録済みのキーが必要で、料金が発生する。

```sh
adr-intent evaluate --mode raw --provider gemini --input gemini.json
adr-intent evaluate --mode raw --provider openai --input openai.json
```

以下は同じ文章に対し、配送日の確認、話題の分類、緊急度の採点を独立に行う例。設問は必要なものだけ残せる。

### Gemini の例（gemini.json）

```json
{
  "model": "gemini-decision-2",
  "input": "配送は明日です。至急、届け先を変更してください。",
  "questions": {
    "tomorrow": {"type": "noul", "instructions": "配送日は明日ですか。"},
    "topic": {"type": "choice", "instructions": "話題を分類してください。", "criteria": {"shipping": "配送", "billing": "請求"}},
    "urgency": {"type": "score", "instructions": "依頼の緊急度を採点してください。", "criteria": ["通常", "急ぎ", "至急"]}
  }
}
```

`raw` でも Gemini の `model` は `gemini-decision-2` を指定する。旧モデルを指定すると送信前に終了する。

### OpenAI の例（openai.json）

```json
{
  "model": "gpt-6-luna",
  "input": "配送は明日です。至急、届け先を変更してください。",
  "questions": [
    {"name": "tomorrow", "type": "predicate", "instructions": "配送日は明日ですか。"},
    {"name": "topic", "type": "choice", "instructions": "話題を分類してください。", "choices": [{"value": "shipping", "description": "配送"}, {"value": "billing", "description": "請求"}]},
    {"name": "urgency", "type": "score", "instructions": "依頼の緊急度を採点してください。", "levels": [{"label": "normal", "description": "通常"}, {"label": "high", "description": "急ぎ"}, {"label": "urgent", "description": "至急"}]}
  ]
}
```

形式の詳細は [Gemini Decisions API](https://ai.google.dev/gemini-api/docs/decisions) と [OpenAI Decisions API](https://developers.openai.com/api/docs/guides/decisions) を参照。

テキストの `input`、`model`、`questions` を含む1要求、または同じ提供者に対する要求の配列を指定する。1要求は最大32 KiB、入力全体は最大256 KiB、配列は最大256件。配列は一括で入力と要求数を検査し、キーを1回照会して順番に送る。標準出力は成功した要求ごとに1行の応答 JSON。回答の数値は加工しない。途中で通信障害や使用量の欠落が起きた場合はそこで終了し、自動再送しない。すでに出力された行は送信済みである。

## 指定した ADR の合意検証

エージェントは取得した履歴 JSON を次のコマンドの標準入力に渡す。作業ルートから、利用者が指定した `docs/adr/` 直下の Markdown（index.md を除く）を 1 件指定する。通常ファイルへのシンボリックリンクは参照先の本文を読み取る。

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

実行ごとに[エージェントが取得した会話](history.md)を使う。同じ本文でも毎回判定するため、再実行時も送信に料金が発生する。送信前に対象範囲、発言の順序、条件の変更や撤回、質問と回答、送信先、上限を確認する。過不足があれば送信を中止する。

履歴が空、形式不正、または上限を超える場合は送信せず未評価とする。合意判定は標準入力だけで実行できる。

結果は対象の ADR と判定を含む JSON で返す。総合 YES は終了コード 0、NO または未評価は 1、対象の指定漏れは 2。確定した ADR を決定の正式な記録とし、利用者による本文の承認は別途行う。

## NO の診断と是正

`evaluate` は決定事項と適用範囲の判定が完了し、総合結果が NO の場合に限り、同じ提供者の Decisions API にもう 1 要求を送る。適用範囲の判定と同じ入力を使い、NO となった対象だけについて原因と関連発言をまとめて問い合わせる。外部の文章生成 API は使用しない。

NO の `items[]` または `scope` に `diagnosis` が付く。候補は判定値が 0.5 以上のものを列挙する。追加設問の結果は最初の NO の理由を保証しない。

| 項目 | 内容 |
|---|---|
| `causes` | 未決定（undecided）、明示的な拒否（conflict）、撤回・変更（withdrawn）、条件の欠落（omission）、未合意の追加（addition）の候補。各候補にスコアと対応案を含む。 |
| `evidence` | 利用者の発言、または回答に対応するツール記録から選んだ候補。番号、ID、原文、スコアを含む。 |
| `action` | 候補の重複や根拠不足を踏まえた次に確認する事項。 |
| `error` | 診断できなかった場合の理由。元の NO は維持する。 |

[スキルの是正手順](../../../skills/adr-agreement/SKILL.md#no-から是正まで)ではハーネスが原文を照合し、必要に応じて不足する履歴を取得する。修正案は同じ履歴を使って独立に再検証する。CLI 単体は原文の書き換えや文章生成を行わない。

## ADR 合意判定の上限、失敗、使用量

合意判定と raw は要求数と提供者別の単価から今回の予約額を自動計算する。金額や件数の入力は不要で、検査に通ると送信を開始する。計算は実行中だけ行い、判定時に課金の記録やロックファイルを作成しない。2要求の見積額は [Gemini の標準料金](https://ai.google.dev/gemini-api/docs/pricing) と [OpenAI のモデル料金](https://developers.openai.com/api/docs/models/gpt-6-luna) に基づく保守的な値で、Gemini は6セント、OpenAI は54セント。追加診断を含む 3 要求では Gemini は8米セント、OpenAI は81米セントを見積もる。履歴補完後の再判定と修正案の検証はそれぞれ別の実行として課金される。実行前に契約料金や保持条件を確認する。通信中断時は実費を確認するまで再実行しない。

- ADR と履歴はそれぞれ 256 KiB。設問を含む各 JSON 要求は 32 KiB。上限を超えた場合は全文を保ったまま未評価を返し、送信しない。
- 合意検証 1 回あたり最大 3 POST。通常は決定項目数に範囲確認 1 問を加えた設問数。追加診断は NO の対象ごとに原因 5 問と根拠候補の発言数分をまとめ、1,000 問または 32 KiB を超えれば送信しない。通信障害とレート制限で停止し、自動再送は行わない。
- `usage` は提供者から入出力の両方が返った要求を集計する。`requests_measured` が `requests_attempted` より少ない結果は部分計測。入力料金の概算には比較時に使った参考単価の 100 万入力トークン当たり 0.10 USD を使う。

## 直接接続の受入試験

リポジトリ直下で `make adr-product-preflight` を実行すると、Claude Code と Codex の隔離セッションで「文書の正本を共有サーバーに保存する」という合成事例を起票する。起票側は模擬応答を使用し、Gemini と OpenAI の各2要求を送信前に照合する。API キーは不要。

合成事例の送信と費用の承認後に `make adr-product-live` を実行する。試験用ドライバーが事前に提供者と要求本文の SHA-256 を照合し、合成履歴を標準入力から渡す。手入力は不要。試験ドライバは製品に含めない。実送信は従量課金で、正例が YES の場合は各社 2 要求、想定外の NO で診断が発生した場合は各社最大 3 要求となる。各実行で新しい合成履歴を生成するため、再実行は新たな課金を伴い得る。障害時は自動再送しない。送信記録と未確定額を確認し、未実施の提供者だけを対象にする場合は `make adr-product-live-openai` または `make adr-product-live-gemini` を使う。
