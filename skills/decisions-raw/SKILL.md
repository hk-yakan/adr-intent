---
name: decisions-raw
description: Gemini または OpenAI の Decisions API を直接呼び出し、指定された文章について二値判定、選択肢への分類、段階評価を行う。raw モードや独自の設問での判定を依頼されたときに使う。ADR と会話の合意検証は adr-agreement が担当する。
---

# Decisions API の直接呼び出し

## 対象と送信先を決める

利用者が指定した文章、設問、選択肢・尺度だけを使う。会話履歴や ADR の探索は行わない。例の作成や説明だけを求められたら送信しない。提供者は利用者の指定を優先し、未指定なら `adr-intent config show` で確認する。PATH 上の `adr-intent` を使う。PATH にない場合は `~/.local/bin/adr-intent` を使う。

実行すると登録済みの提供者に入力と設問を送信し、従量料金が発生する。送信範囲と要求数を確認し、認証情報や送信を許可されていない情報を含めない。キーの取得・表示は行わない。

## 要求を作る

利用者から要求 JSON が渡された場合は、内容と提供者を照合する。文章と設問が渡された場合はエージェントが UTF-8 の JSON を作成する。実行環境の非公開の一時ディレクトリを使い、既存ファイルを上書きしない。例の設問は必要なものだけ残し、実際の入力と判定基準に置き換える。

### Gemini

`questions` は設問名をキーにする。二値判定は `noul`、分類は `choice`、段階評価は `score` を使う。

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

```sh
adr-intent evaluate --mode raw --provider gemini --input "$TMPDIR/gemini.json"
```

### OpenAI

`questions` は一意な `name` を持つ設問の配列にする。二値判定は `predicate`、分類は `choice`、段階評価は `score` を使う。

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

```sh
adr-intent evaluate --mode raw --provider openai --input "$TMPDIR/openai.json"
```

## 実行と結果の扱い

- 実際の入力ファイルのパスを `--input` に指定する。1 要求の上限は 32 KiB。複数要求は同じ提供者向けの JSON オブジェクトを配列にまとめる。配列は最大 256 件、ファイル全体は最大 256 KiB。上限に合わせて本文を勝手に切り詰めない。
- 標準出力を要求順に読み、1 行を 1 応答として設問名と対応させる。提供者の回答値や尺度を保つ。生の出力を求められたらそのまま返す。
- 終了コードが非ゼロなら、取得済みの応答と未取得分を区別し、エラーと送信件数を報告する。応答がない要求も送信済みの可能性がある。自動再送や別の提供者への切り替えは行わない。
