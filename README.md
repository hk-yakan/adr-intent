# adr-intent

Claude Code と Codex CLI で、ADR（アーキテクチャ決定記録）の決定事項が会話中の合意と一致するかを確認するプラグインです。決定項目ごとに判定し、後から加わった条件や撤回も確認します。履歴が不足している場合は未評価として Draft を維持します。

## インストール

macOS または Linux で、リポジトリ直下から利用するホストのコマンドを実行します。ソースからの導入には Bash、Make、devenv、uv または Python 3.11 以上を使います。

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
```

ホストへの登録なしで試すには `make adr-dual-source-stage` を実行します。両ホストの配布内容と合成データの判定を確認します。API キーと実際の会話は使いません。

## 初期設定と利用

ソースからの導入後に、端末で次のコマンドを実行します。導入先で Go CLI をビルドし、SecretSpec の固定版を取得してハッシュを確認します。

```sh
./dist/adr-intent-dual/native/bin/adr-intent setup
```

Gemini または OpenAI を選びます。キーは SecretSpec が OS のキーチェーンで管理します。既存の登録を利用でき、キーを会話や設定ファイルに書く必要はありません。

作業ルートで `adr-intent evaluate` を実行すると、`docs/adr/` 直下の ADR を手動で一括検証します。単体の検証は `adr-intent evaluate --adr docs/adr/0001-example.md` です。確定した ADR が決定の正本です。検証済みの本文が変わっていなければ、会話の再照合も API 送信も行いません。新規・本文変更・未検証の ADR は Claude Code と Codex のローカル会話を自動取得して照合します。検証成功時は `.adr-intent/` の本文ハッシュを ADR と一緒に Git で共有できます。プロンプト送信時や終了時には実行しません。

**会話履歴の検索には `ctx` を推奨します。** [adr-agreement スキル](skills/adr-agreement/SKILL.md#合意に関する会話の取得)では、プロジェクトを絞って過去の合意を探し、前後の発言や後から加わった条件を確認できます。`ctx` がない環境では各ハーネスが自身の履歴から会話を取得します。`adr-intent evaluate` は `ctx` に依存せず、履歴 JSON の準備も不要です。

実際の判定には外部 API を使い、従量料金が発生します。送信前に送信先、会話の範囲、内容、件数、費用の上限を確認してください。

独自の設問で二値判定・選択・採点を試す場合は [`evaluate --mode raw` の入力例](docs/adr-intent/README.md#decisions-api-を直接試す) を参照してください。

[導入・提供者の切替・判定手順](docs/adr-intent/README.md) · [開発と検査](CONTRIBUTING.md)

## ライセンス

adr-intent の独自コード、付属文書、共通インストーラ（`scripts/install.sh` と `scripts/installer.pyz`）には [MIT ライセンス](LICENSE) を適用します。[依存ソフトウェアとライセンスの一覧](THIRD_PARTY.md)も参照してください。
