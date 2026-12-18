# ライセンスと依存ソフトウェア

日本語 | [English](#third-party-software-and-licenses)

| ソフトウェア | 出典 | ライセンスと照合方法 |
|---|---|---|
| SecretSpec CLI、Go SDK、共有ライブラリ | [SecretSpec v0.20.0](https://github.com/cachix/secretspec/releases/tag/v0.20.0) | Apache-2.0。導入先の `bin/LICENSE-secretspec`、`tests/adrintent/dual/secretspec.sha256`、`go.sum` |
| purego | [purego v0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2) | Apache-2.0。導入先の `bin/LICENSE-purego` と `go.sum` |
| 共通インストーラ | Trinity Agent Plugin Kit 0.0.1 の `scripts/install.sh` と `scripts/installer.pyz` | [MIT](LICENSE)。配布元のファイルをそのまま同梱し、`tests/adrintent/dual/installer.sha256` で照合 |

インストール時に、利用者の環境で Go CLI をビルドし、SecretSpec CLI と共有ライブラリを取得する。Go モジュールのバージョンは `go.mod` と `go.sum` で固定する。インストールしたファイルは `make/adr-intent.mk` で照合する。

SecretSpec と purego にはいずれも Apache-2.0 ライセンスが適用される。

## Third-party software and licenses

[日本語](#ライセンスと依存ソフトウェア) | English

| Software | Source | License and verification |
|---|---|---|
| SecretSpec CLI, Go SDK, and shared library | [SecretSpec v0.20.0](https://github.com/cachix/secretspec/releases/tag/v0.20.0) | Apache-2.0. See `bin/LICENSE-secretspec` in the installation directory, `tests/adrintent/dual/secretspec.sha256`, and `go.sum`. |
| purego | [purego v0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2) | Apache-2.0. See `bin/LICENSE-purego` in the installation directory and `go.sum`. |
| Shared installer | `scripts/install.sh` and `scripts/installer.pyz` from Trinity Agent Plugin Kit 0.0.1 | [MIT](LICENSE). Both files are bundled unchanged and verified against `tests/adrintent/dual/installer.sha256`. |

The installer builds the Go CLI on your machine and downloads the SecretSpec CLI and shared library. The project pins Go dependencies using `go.mod` and `go.sum`. The checks in `make/adr-intent.mk` verify the installed files.

SecretSpec and purego are both licensed under Apache-2.0.
