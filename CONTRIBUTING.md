# 開発と検査

リポジトリ直下で `make help` を実行すると主なターゲットが分かります。devenv の初期化時に Git フックが設定されます。初回は依存の取得にネットワーク接続が必要です。

| コマンド | 検査する内容 |
|---|---|
| `make verify-hooks` | 未整形の入力が拒否されることと、prek の pre-commit・pre-push の実行 |
| `make verify-commit` | ステージした差分、Gitleaks、Go の整形、共通インストーラのハッシュとシェル構文 |
| `make verify-push` | コミット検査、HEAD までの履歴、Go の静的検査と競合検出付きテスト、試験用端末、3 ホストの配布内容、公開用ソースの再ビルド |
| `make verify-checkout` | HEAD の製品ソースを一時ディレクトリに取り出し、内部資料の除外と 3 ホストのビルド・合成判定を確認 |
| `make adr-dual-source-cold` | 一時キャッシュに SecretSpec を取得し、Claude Code、Codex、agy でソースから組み立てる。ネットワーク接続が必要 |
| `make adr-intent-e2e-dry` | 隔離した Claude Code と Codex での合成会話と模擬 API による起票 |

フックは実 API を呼びません。課金を伴う受入試験は [実行条件](docs/adr-intent/README.md#直接接続の受入試験) を満たす場合に限ります。実キー、個人の履歴、試験出力はコミットしないでください。

## ソースからの導入

公開対象は adr-intent のソースです。利用者の環境で `./scripts/install.sh` が Go CLI をビルドし、必要な依存を取得します。ビルド済みの実行ファイルや依存バイナリは公開しません。

`make verify-checkout` は `.gitattributes` で選んだ製品ソースを一時ディレクトリで検査します。対象ファイルを変更した場合は `tests/adrintent/check_source.py` との整合性も確認してください。内部資料や個人の作業記録はコミットしないでください。

製品の Go モジュールはルートにあり、`make test` と `make vet` で検査できます。インストーラは Python 3.11 以上で起動でき、製品のビルドに uv のロックファイルは使いません。ローカルの評価環境は `evaluation/` に分けて Git の追跡対象外にします。

## 変更箇所の目安

| パス | 役割 |
|---|---|
| `cmd/adr-intent/` | 設定、SecretSpec、判定コマンド |
| `internal/adrintent/` | ADR の解析、履歴検証、提供者別の要求と応答 |
| `skills/adr-agreement/`、`skills/decisions-raw/` | ホスト側の合意検証と Decisions API の呼び出し手順 |
| `tests/adrintent/` | 合成入力、隔離 CLI、Trinity 試験 |
| `make/adr-intent.mk`、`make/quality.mk` | 配布物の生成と品質検査 |
| `adr-intent.config.toml`、`scripts/adr-intent-prebuilt.toml` | 通常のソース導入用と隔離試験専用の設定 |

共通インストーラは Trinity Agent Plugin Kit の同じ版の `install.sh` と `installer.pyz` を一組で扱います。更新時には出典と SHA-256 を確認し、3 ホストでソースからの導入を検査してください。
