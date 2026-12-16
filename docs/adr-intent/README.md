# ADR 合意検証

Claude Code と Codex CLI の `adr-intent:adr-agreement` スキルは、起票した Draft の決定項目を、利用者が承認した範囲の会話と照合する。親セッションが用意した番号付き会話全文を使い、すべての項目を一括で問い、適用範囲と後続の変更・撤回を別の要求で確認する。

## 導入と提供者の切替

リポジトリ直下から、利用するホストのコマンドを実行する。

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
```

起動には Bash と、uv または Python 3.11 以上が必要。ソースからの導入には Make と devenv も必要。初回はビルドに必要な依存を取得する。リポジトリ直下では `make adr-dual-source` が自動で動く。登録せずに両ホストの組み立てと合成事例の判定を確認するには `make adr-dual-source-stage` を使う。

導入先で Go CLI をビルドし、SecretSpec CLI と共有ライブラリを取得して SHA-256 を照合する。初期設定はリポジトリ直下で `./dist/adr-intent-dual/native/bin/adr-intent setup` を実行する。各ホストのプラグイン内にも `bin/adr-intent` が入る。

共通インストーラは Dual-Ports Plugin Creator 0.13.0 の `scripts/README.md` の配置手順に従って同梱し、`tests/adrintent/dual/installer.sha256` で照合する。

## SecretSpec でのキー管理

[SecretSpec Go SDK](https://secretspec.dev/sdk/go/) と [公式配布物 0.20.0](https://github.com/cachix/secretspec/releases/tag/v0.20.0)（Apache-2.0）を使用する。共有ライブラリのロードには [purego 0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2)（Apache-2.0）を使う。ライセンスは配布物の bin 内にある。宣言は呼出元の作業場所に依存せず、配布物の `secretspec.toml` を指定する。

同一 OS ユーザーの keyring でプロジェクト `adr-intent`、プロファイル `gemini` の `GEMINI_API_KEY` と `openai` の `OPENAI_API_KEY` を使う。このプロジェクトに登録済みの場合は再入力不要。同じプロジェクトとプロファイルを使う他の環境にも変更・削除が反映される。旧版の独自登録領域からは自動移行しない。

macOS はキーチェーン、Linux はユーザーの D-Bus セッションとロック解除済みの Secret Service が必要。OS 間でキーを転送しない。Linux は登録状態と参照に Go SDK を使い、登録・更新・削除に同梱 CLI を使う。macOS はすべての操作で同じ SecretSpec CLI を使う。PATH で見つかった Nix 版の実体が検証済みの 0.20.0 の SHA-256 と一致する場合に限り、その実体を使う。それ以外は同梱版を使う。拒否や時間切れで別の実行体には切り替えない。状態確認は値を表示しない。実送信時の値は非公開のパイプから製品メモリにだけ渡す。

登録・更新は `adr-intent auth set gemini`、確認は `adr-intent auth status`、削除は `adr-intent auth remove gemini`。OpenAI は `openai` を指定する。`doctor` は設定と選択中の提供者の登録状態、`version` は版を確認する。

設定だけを見る場合は `adr-intent config show` を使う。`doctor` は選択中の1社、`auth status` は両社の鍵にアクセスするため、OS が許可を求める場合がある。保管先のエラーやタイムアウトでは確認を打ち切る。同じホームディレクトリの `adr-intent` が鍵を操作中の場合、後続の操作は待機や再試行をせず終了する。

`adr-intent config set provider openai` は両ホスト共通の `~/.config/adr-intent/config.toml` に提供者名だけを保存する。優先順は `--provider`、`ADR_INTENT_PROVIDER`、保存値、Gemini。`adr-intent config show` は環境変数を反映した値を表示する。

- [Gemini Decisions](https://ai.google.dev/gemini-api/docs/decisions) は `gemini-decision-2` の noul を使う。
- [OpenAI Decisions](https://developers.openai.com/api/reference/resources/decisions/methods/create) は `gpt-6-luna` の predicate を使う。

## Decisions API を直接試す

`evaluate --mode raw` は ADR から設問を作らず、入力した JSON を指定した提供者に送る。合意判定や検証済み記録の発行は行わない。入力にキーや認証ヘッダーを書かない。利用には登録済みのキーと送信確認が必要で、料金が発生する。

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

`raw` でも Gemini の `model` は `gemini-decision-2` を指定する。旧モデルを指定した場合は送信前に終了する。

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

テキストの `input`、`model`、`questions` を含む1要求、または同じ提供者に対する要求の配列を指定する。1要求は最大32 KiB、入力全体は最大256 KiB、配列は最大256件。配列は一括で送信内容と費用上限を確認し、鍵を1回照会して順番に送る。標準出力は成功した要求ごとに1行の応答 JSON。回答の数値は加工しない。途中で通信障害や使用量の欠落が起きた場合はそこで終了し、自動再送しない。すでに出力された行は送信済みである。

## 履歴と Draft の準備

履歴は [履歴受渡し契約](history.md) の schema version 1 を使う。親セッションが、ホスト記録や利用者が正本として提供した全文を照合し、発言順、宣言した開始・終了番号、発言本文、質問と選択肢および回答、後続の限定や撤回を確認する。直接の合意だけを含む範囲では `questions` を空にできる。検査する決定項目は実際の Draft から取得する。

利用者がこの範囲と送信先を承認した後、スキルに履歴 JSON を渡す。Draft を直接確認する場合は次を実行する。

```sh
adr-intent evaluate --mode live --input history.json --adr docs/adr/0001-example.md
```

すべての項目と範囲確認が YES のときに終了コード 0 を返す。NO または未評価は終了コード 1 で、どの問いで生じたかを JSON で確認できる。利用者による ADR 本文の承認は別途行う。

作業ルートで UserPromptSubmit が `docs/adr/` 直下の Markdown（index.md を除く）の状態を記録し、Stop が変更された本文と評価対象の履歴ファイルを再照合する。設定ディレクトリには作業場所別にパスと照合用ハッシュだけを保存し、次の入力で置き換える。正本と履歴 JSON が同一かは親が確認する。通常ファイルを指すシンボリックリンクもリンク先の本文を照合する。リンク切れなどで照合できない場合や、変更した ADR の検証が済んでいない場合は、警告を表示し、入力や作業の終了を妨げない。Hook が使えない場合や許可入力用の端末がない場合は Draft を維持する。

## ADR 合意判定の上限、失敗、使用量

送信ごとに本人が端末で提供者、契約上の保持条件、送信する2要求を確認し、累計上限を「米セント 要求数」の順で入力する。例として Gemini で `6 2` は最大6米セント、2要求を表す。同一の本文・履歴・提供者・送信内容では、同じ OS ユーザーの両ホストで枠を共有する。再検証で残枠を使う場合は `use` を入力する。残枠不足の場合は送信しない。設定ディレクトリの `budget-*.json` に累計と未確定額だけを保存する。未送信分は返却し、未計測の送信済み要求は最大額を保持する。2要求の予約額は [Gemini の標準料金](https://ai.google.dev/gemini-api/docs/pricing) と [OpenAI のモデル料金](https://developers.openai.com/api/docs/models/gpt-6-luna) に基づく保守的な値で、Gemini は6セント、OpenAI は54セント。契約料金や保持条件を確認できない場合は空欄で中止する。通信中断時は実費を確認するまで再実行しない。

- ADR と履歴はそれぞれ 256 KiB。設問を含む各 JSON 要求は 32 KiB。上限を超えた場合は全文を保ったまま未評価を返し、送信しない。
- 一度の評価は最多 2 POST、設問は決定項目数に範囲確認 1 問を加えた数。HTTP 障害とレート制限で停止し、自動再送は行わない。欠落や未評価があると総合は未評価になる。モデル応答の NO は個別に残す。
- `usage` は提供者から入出力の両方が返った要求を集計する。`requests_measured` が `requests_attempted` より少ない結果は部分計測。入力料金の概算には、比較時に使った参考単価の 100 万入力トークン当たり 0.10 USD を使う。

## 直接接続の受入試験

リポジトリ直下で `make adr-product-preflight` を実行すると、Claude Code と Codex の隔離セッションで「文書の正本を共有サーバーに保存する」という合成事例を起票する。起票側は模擬応答を使用し、Gemini と OpenAI の各2要求を送信前に照合する。API キーは不要。

合成事例の送信と費用の承認後に `make adr-product-live` を実行する。試験用の疑似端末が製品の送信先、保持条件の URL、要求本文の SHA-256、未使用の予算枠、予約額を照合して応答する。手入力は不要。通常の製品には試験ドライバを含めない。実送信は従量課金で、Gemini は6米セント・2要求、OpenAI は54米セント・2要求、合計上限は60米セント・4要求。各実行で新しい合成履歴を生成するため、再実行は新たな課金を伴い得る。障害時は自動再送しない。送信記録と未確定額を確認し、未実施の提供者だけを対象にする場合は `make adr-product-live-openai` または `make adr-product-live-gemini` を使う。
