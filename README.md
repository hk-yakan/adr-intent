# adr-intent

Claude Code、Codex CLI、Antigravity CLI（agy） で、ADR（アーキテクチャ決定記録）の決定事項が会話中の合意と一致するかを確認するプラグインです。決定項目ごとに判定し、後から加わった条件や撤回も確認します。履歴が不足している場合は未評価として Draft を維持します。

## インストール

macOS または Linux で、リポジトリ直下から利用するホストのコマンドを実行します。ソースからの導入には Bash、Make、devenv、uv または Python 3.11 以上を使います。

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
./scripts/install.sh --agy
```

ホストへの登録なしで試すには `make adr-dual-source-stage` を実行します。3 ホストの配布内容と合成データの判定を確認します。API キーと実際の会話は使いません。

## 初期設定と利用

Trinity のインストーラーが登録後に `~/.local/bin/adr-intent` を作成します。同名のファイルは置き換わり、最後に登録したホストの配布物を使います。`~/.local/bin` が PATH にない場合は `export PATH="$HOME/.local/bin:$PATH"` を実行してください。

```sh
adr-intent setup
```

Gemini または OpenAI を選びます。キーは SecretSpec が OS のキーチェーンで管理します。既存の登録を利用でき、キーを会話や設定ファイルに書く必要はありません。

導入したホストで `adr-intent:adr-agreement` スキルに「docs/adr/0002-example.md の合意を検証して」のように依頼します。エージェントは対象の会話を取得し、[履歴 JSON](docs/adr-intent/history.md) を次のコマンドの標準入力に渡します。利用者が履歴ファイルを用意する必要はありません。

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

実行するたびに エージェントが取得した会話を指定した ADR の決定事項と照合します。確定した ADR が決定の正本です。検証結果で本文や承認状態が自動的に変わることはありません。

NO になった項目や適用範囲には、`evaluate` が自動で [原因候補と根拠発言](docs/adr-intent/README.md#no-の診断と是正) を付けます。スキルを使うと、ハーネスが発言の前後を照合して、本文の修正・履歴の補完・未決定事項の確認・誤判定の可能性を切り分けます。修正案ができた場合は原本を変更せず、別の判定で検証します。

**会話履歴の検索には `ctx` を推奨します。** [adr-agreement スキル](skills/adr-agreement/SKILL.md#合意に関する会話の取得)では、プロジェクトを絞って過去の合意を探し、前後の発言や後から加わった条件を確認できます。`ctx` がない環境では各ハーネスが自身の履歴から会話を取得します。CLI はハーネスのログを直接読みません。

実際の判定には外部 API を使い、従量料金が発生します。検証を実行すると、指定した ADR の決定事項と対象の会話が選択中の提供者へ送信されます。対話入力は不要です。エージェントは実行前に送信先と会話の範囲を確認します。

文章の二値判定・分類・採点は、独立した [`adr-intent:decisions-raw`](skills/decisions-raw/SKILL.md) スキルに依頼できます。例えば「Gemini でこの問い合わせを配送か請求に分類して」と依頼します。ADR や会話履歴は不要です。CLI から使う場合は [`evaluate --mode raw` の入力例](docs/adr-intent/README.md#decisions-api-を直接試す) を参照してください。

[導入・提供者の切替・判定手順](docs/adr-intent/README.md) · [開発と検査](CONTRIBUTING.md)

## ライセンス

adr-intent の独自コード、付属文書、共通インストーラ（`scripts/install.sh` と `scripts/installer.pyz`）には [MIT ライセンス](LICENSE) を適用します。[依存ソフトウェアとライセンスの一覧](THIRD_PARTY.md)も参照してください。
