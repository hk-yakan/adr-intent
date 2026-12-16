# ADR 合意検証に渡す履歴

[利用手順](README.md) の `--input` には UTF-8 の JSON を指定する。親セッションは利用者が許可した範囲の正本と照合し、途中の発言や後から加わった条件・撤回を省かない。履歴を確定できなければ未評価とする。

## schema_version 1

| フィールド | 内容 |
|---|---|
| `source` | `kind` はホスト記録なら `host_record`、利用者が提供した全文なら `user_supplied_full`。ホスト名と版を `host` と `host_version`、正本と利用許可の参照を `reference` と `authorization_reference` に記録する。 |
| `scope` | `first` から `last` までの両端を含む連番。先頭は1以上。確定時刻 `frozen_at` は RFC 3339 形式。 |
| `messages` | 発言順の配列。各要素に番号 `number`、固有の `id`、役割 `role`、発言主体 `actor`、親の `parent_id`、原文 `text`、出典位置 `source_locator` を入れる。 |
| `questions` | 質問と回答を発言 ID で関連付ける。選択肢を介さない直接の合意だけなら空配列にできる。 |
| `completeness` | 照合した主体 `reconciler`、正本の件数 `source_count`、入力件数 `input_count`、制約 `limitations`、照合結果 `status` を記録する。送信には `pass` と発言件数の一致が必要。 |

質問には `request_id`、`question_message_id`、`prompt`、`proposal`、選択肢 `options`、`answer_message_id`、`answered_choice_id`、`answer_text`、`status` を使う。選択肢には `id` と `text` を記録する。

[合成データ](../../tests/adrintent/fixtures/agreement.json) はテスト専用で、利用者向け CLI には試験用コマンドを含めない。実際の判定では `synthetic_fixture` を拒否し、決定項目を `--adr` の本文から抽出する。履歴の型と検査は [adrintent.go](../../internal/adrintent/adrintent.go) と [live.go](../../internal/adrintent/live.go) にある。
