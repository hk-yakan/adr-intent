# adr-intent

日本語 | [English](README.en.md)

adr-intent は AI エージェントとの会話で合意した内容を ADR（アーキテクチャ決定記録）の草案と照らし合わせるプラグインです。草案を承認する前に、どの発言が決定の根拠になったのかを確認できます。

ADR には設計上の決定とその理由を記録します。外部 OSS の [adr-tools](https://github.com/npryce/adr-tools)（`adr` コマンド）が使える環境では、[adr-agreement スキル](skills/adr-agreement/SKILL.md#adr-の記載)がこのコマンドで番号付きの ADR ファイルを作成します。既存の ADR を検証するだけなら `adr-tools` は不要です。

## 草案から条件が抜けた例

たとえば、検索結果をキャッシュするかどうかを次のように決めたとします。

> **エージェント**　検索結果をキャッシュしますか？
>
> **利用者**　はい。ただし、公開記事の検索だけにしてください。

草案に「検索結果をキャッシュする」とだけ書いてあると、非公開記事の検索結果も対象に含むように読めます。利用者が同意したのは、公開記事の検索結果をキャッシュすることだけです。

adr-intent は草案の決定事項を一つずつ会話と照らし合わせます。どこまで合意したか、後から条件を加えたり決定を取り消したりしていないかも調べます。この例ではレビューの際に「公開記事の検索だけにしてください」という発言に戻って対象を確かめられます。

## 判定結果の読み方

決定事項やその適用範囲について合意を確認できなかった場合、判定は `NO` です。[考えられる原因と根拠になった発言](docs/ja/adr-intent/README.md#no-の診断と是正)も表示されます。

エージェントは前後の発言を読み、草案に誤りがあるのか、会話の一部が抜けているのかを調べます。未決定の点があるか、判定自体に誤りがないかも確認します。修正案があれば、元の ADR を書き換えずに再検証できます。

会話の履歴が足りずに判定できない場合は未評価となり、ADR は草案（Draft）のままです。検証しても ADR の本文や承認状態は自動では変わりません。決定の正式な記録は確定した ADR です。

## 対応環境と会話データの扱い

Claude Code、Codex CLI、Antigravity CLI（agy）で利用できます。

実際の判定には従量課金の外部 API を使います。エージェントは実行前に送信先と会話の範囲を確認します。検証を始めると、指定した ADR の決定事項と対象の会話が選択した API 提供者に送られます。実行中の対話入力は不要です。

## インストール

ソースからインストールするには Bash、Make、devenv に加えて、uv または Python 3.11 以上が必要です。macOS または Linux でリポジトリのルートに移動し、利用するホストに合わせて次のいずれかを実行します。

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
./scripts/install.sh --agy
```

ホストに登録せずに試すには `make adr-source-stage` を実行します。3 つのホストに配布するファイルと、合成データを使った判定結果を確認できます。API キーも実際の会話も使いません。

## 初期設定

ホストへの登録が済むと、Trinity のインストーラーが `~/.local/bin/adr-intent` を作成します。同名のファイルがあれば置き換えるため、複数のホストに登録した場合は最後に登録したホストの配布物が使われます。

`~/.local/bin` が PATH にない場合は、先に `export PATH="$HOME/.local/bin:$PATH"` を実行してください。

```sh
adr-intent setup
```

Gemini または OpenAI を選びます。API キーは SecretSpec が OS のキーチェーンで管理します。登録済みのキーも使えます。会話や設定ファイルにキーを書く必要はありません。

## 合意の検証を依頼する

導入したホストで `adr-intent:adr-agreement` スキルに「docs/adr/0001-example.md の合意を検証して」のように依頼します。エージェントは対象の会話を取得し、[履歴 JSON](docs/ja/adr-intent/history.md) を次のコマンドの標準入力に渡します。利用者が履歴ファイルを用意する必要はありません。

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

過去の会話を探すには `ctx` をおすすめします。[adr-agreement スキル](skills/adr-agreement/SKILL.md#合意に関する会話の取得)でプロジェクトを絞って検索できるので、合意したときのやり取りや、その後に加わった条件を確認できます。

`ctx` がない場合は各ハーネスが自身の履歴から会話を取得します。`adr-intent` CLI がハーネスのログを直接読むことはありません。

## ADR 以外の文章を判定する

文章の二値判定・分類・採点には独立したスキル [`adr-intent:decisions-raw`](skills/decisions-raw/SKILL.md) を使えます。例えば「Gemini でこの問い合わせを配送か請求に分類して」と依頼します。ADR や会話履歴は不要です。CLI から使う場合は [`evaluate --mode raw` の入力例](docs/ja/adr-intent/README.md#decisions-api-を直接試す) を参照してください。

## 関連ドキュメント

[導入・提供者の切替・判定手順](docs/ja/adr-intent/README.md) · [開発と検査](docs/ja/development.md)

## 謝辞

このプロジェクトでは、Michael Nygard 氏が「[Documenting Architecture Decisions](https://www.cognitect.com/blog/2011/11/15/documenting-architecture-decisions)」で紹介した方法にならい、設計上の決定とその理由を一件ずつ短い文書に残します。

ADR の作成に Nat Pryce 氏の [adr-tools](https://github.com/npryce/adr-tools) を、日本語ドキュメントの推敲に nanaism 氏の [yomiyasu](https://github.com/nanaism/yomiyasu) を利用しています。

ADR の記録方法を広め、文書の作成や推敲に役立つツールを公開してくださった皆さんに感謝します。

## ライセンス

adr-intent の独自コード、付属文書、共通インストーラ（`scripts/install.sh` と `scripts/installer.pyz`）には [MIT ライセンス](LICENSE) を適用します。

[adr-tools のライセンス](https://github.com/npryce/adr-tools/blob/master/LICENSE.txt)では、ツール本体に GPL-3.0-or-later、ツールがプロジェクトに追加する内容に CC BY 4.0 を適用しています。

[依存ソフトウェアとライセンスの一覧](THIRD_PARTY.md)も参照してください。
