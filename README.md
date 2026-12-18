# adr-intent

adr-intent は、AI エージェントとの会話で合意した内容と、ADR（アーキテクチャ決定記録）の草案を照らし合わせるプラグインです。**「そこまで決めたっけ？」と感じる記述を、承認前に元の発言までさかのぼって確認できます。**

ADR は、設計上の決定とその理由を残す文書です。新しい ADR を作るとき、adr-intent の [adr-agreement スキル](skills/adr-agreement/SKILL.md#adr-の記載)は、外部 OSS の [adr-tools](https://github.com/npryce/adr-tools)（`adr` コマンド）が利用できれば、それを使って番号付きのファイルを作成します。既存の ADR と会話を照合するだけなら、`adr-tools` は不要です。

## 会話で付けた条件が、草案から抜けたら

たとえば、キャッシュの導入について、こんなやり取りがあったとします。

> **エージェント**　検索結果をキャッシュしますか？
>
> **利用者**　はい。ただし、公開記事の検索だけにしてください。

この会話を「検索結果をキャッシュする」とだけ ADR に書くと、非公開記事の検索にも適用できるように読めます。キャッシュの導入には合意していても、対象を広げることまで合意したわけではありません。

adr-intent は、草案に書かれた決定を一つずつ会話と照合し、**合意がどこまで及ぶか**、その後に条件の追加や撤回があったかも確認します。この例なら、レビューで「公開記事の検索に限る」という条件を根拠の発言とともに確認できます。

## 判定結果をどう読むか

合意を確認できなかった項目や適用範囲には、判定（`NO`）とともに[原因の候補と根拠となる発言](docs/adr-intent/README.md#no-の診断と是正)が示されます。エージェントは発言の前後を調べ、草案を直すべきか、会話を補うべきか、まだ決まっていない点や誤判定があるかを切り分けます。修正案は原本を変えずに再検証できます。

履歴が不足して判定できない場合は未評価のまま、草案（Draft）として扱います。検証によって ADR の本文や承認状態が自動で変わることはありません。確定した ADR が決定の正本です。

## 対応環境と会話データの扱い

Claude Code、Codex CLI、Antigravity CLI（agy）で利用できます。

実際の判定には外部 API を使い、従量料金が発生します。検証を実行すると、指定した ADR の決定事項と対象の会話が選択中の提供者へ送信されます。対話入力は不要です。エージェントは実行前に送信先と会話の範囲を確認します。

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

## 合意の検証を依頼する

導入したホストで `adr-intent:adr-agreement` スキルに「docs/adr/0001-example.md の合意を検証して」のように依頼します。エージェントは対象の会話を取得し、[履歴 JSON](docs/adr-intent/history.md) を次のコマンドの標準入力に渡します。利用者が履歴ファイルを用意する必要はありません。

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

**会話履歴の検索には `ctx` を推奨します。** [adr-agreement スキル](skills/adr-agreement/SKILL.md#合意に関する会話の取得)では、プロジェクトを絞って過去の合意を探し、前後の発言や後から加わった条件を確認できます。`ctx` がない環境では各ハーネスが自身の履歴から会話を取得します。CLI はハーネスのログを直接読みません。

## ADR 以外の文章を判定する

文章の二値判定・分類・採点は、独立した [`adr-intent:decisions-raw`](skills/decisions-raw/SKILL.md) スキルに依頼できます。例えば「Gemini でこの問い合わせを配送か請求に分類して」と依頼します。ADR や会話履歴は不要です。CLI から使う場合は [`evaluate --mode raw` の入力例](docs/adr-intent/README.md#decisions-api-を直接試す) を参照してください。

## 関連ドキュメント

[導入・提供者の切替・判定手順](docs/adr-intent/README.md) · [開発と検査](CONTRIBUTING.md)

## ライセンス

adr-intent の独自コード、付属文書、共通インストーラ（`scripts/install.sh` と `scripts/installer.pyz`）には [MIT ライセンス](LICENSE) を適用します。[adr-tools のライセンス](https://github.com/npryce/adr-tools/blob/master/LICENSE.txt)では、ツール本体に GPL-3.0-or-later、ツールがプロジェクトに追加する内容に CC BY 4.0 を適用しています。

[依存ソフトウェアとライセンスの一覧](THIRD_PARTY.md)も参照してください。
