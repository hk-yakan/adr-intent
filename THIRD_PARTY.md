# ライセンスと依存ソフトウェア

| ソフトウェア | 出典 | ライセンスと照合方法 |
|---|---|---|
| SecretSpec CLI、Go SDK、共有ライブラリ | [SecretSpec v0.20.0](https://github.com/cachix/secretspec/releases/tag/v0.20.0) | Apache-2.0。導入先の `bin/LICENSE-secretspec`、`tests/adrintent/dual/secretspec.sha256`、`go.sum` |
| purego | [purego v0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2) | Apache-2.0。導入先の `bin/LICENSE-purego` と `go.sum` |
| 共通インストーラ | Dual-Ports Plugin Creator 0.13.0 の `scripts/install.sh` と `scripts/installer.pyz` | [MIT](LICENSE)。同梱元から無変更で配置し、`tests/adrintent/dual/installer.sha256` で照合 |

導入先で Go CLI をビルドし、SecretSpec CLI と共有ライブラリは導入時に取得する。 `go.mod` と `go.sum` で Go モジュールを固定し、`make/adr-intent.mk` で導入内容を照合する。SecretSpec と purego にはそれぞれの Apache-2.0 ライセンスが適用される。
