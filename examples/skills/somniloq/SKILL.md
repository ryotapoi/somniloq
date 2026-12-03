---
name: somniloq
description: >
  Claude Code / Codex / Cursor Agent のセッション履歴を取り込み、検索、一覧、本文参照するときに somniloq を使う。
  この skill は意図的に薄く保ち、構文、出力列、詳細な実例は CLI help を参照する。
---

# somniloq

somniloq は Claude Code / Codex / Cursor Agent のセッションログを SQLite に取り込み、過去セッションを一覧・検索・表示する CLI です。会話履歴、過去作業、セッション本文、プロジェクト別の作業履歴を調べるときに使います。

## 最初に確認すること

DB は import 時点のスナップショットで、自動更新されません。新しいセッションがあり得る場合は、検索や一覧の前に取り込みます。

```bash
somniloq import --config default
```

- 同じ DB への import・migrate が実行中なら、後発操作は待機せず終了 1 になります。実行中の操作が終わってから再実行してください。`<db>.lock` は削除しません。
- 設定がないときは、エラーが作成案内を返します。自動生成はしません。`somniloq config init` で作ります。
- `--full` は選択した入力を現在のログから再構築し、元ログが残っていない履歴を消し得ます。元ログが残っているか確認してから実行します。

## 基本の流れ

search で会話の REF を得て、show で本文を読みます。REF は search が出した完全な値を使い、裸の ID や短縮形は使えません。

```bash
somniloq search --config default "keyword"
somniloq show --config default <REF> --role user --one-line
somniloq show --config default <REF> --messages 12:18
```

機械処理には `--format json` を使います。

## 注意すること

- Cursor Agent の履歴には時刻がないことがあり、`--since` / `--until` を付けると対象外になります。直近に取り込んだ履歴は `--imported-since` で探せます。
- `--limit` と `--offset` でページを読む間に import すると、結果がずれます。`total` が変わったら `offset 0` から取り直します。
- pattern は大小文字を区別する Go regexp です。固定文字列は `-F` を使います。
- 日時は日付または zone 付き RFC3339 で指定します。相対時刻は使えません。

## 詳細は CLI help を見る

フラグ、出力列、時刻の絞り込み、実例は help にあります。この skill には複製しません。

```bash
somniloq --help
somniloq config init --help
somniloq import --help
somniloq migrate --help
somniloq search --help
somniloq show --help
somniloq projects --help
```
