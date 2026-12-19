# somniloq

[![CI](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml/badge.svg)](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml)

somniloq は Claude Code / Codex / Cursor Agent の JSONL セッションログを SQLite に取り込み、セッションを横断して過去の会話を検索し、原文を読むためのローカル CLI。Daily Note などから、過去の作業と指定日の実際の発言へ戻るために使う。

[English](README.md) · 日本語

## 特徴

- **差分取り込み** — 設定した root にある Claude Code / Codex / Cursor Agent のログから、新しい内容だけを取り込む
- **セッション横断検索** — 本文の語、期間、プロジェクトで会話を探す
- **原文の参照** — 選んだ会話の原文を TSV か JSON で読む
- **coding agent 向け** — skill から呼び、過去のセッションを文脈として使える（[skill の例](examples/skills/somniloq/SKILL.md)）
- **完全ローカル** — 外部サービス不要。Pure Go + SQLite

## インストール

対応 OS は macOS と Linux。Go 1.27.4 以降が必要。

```bash
go install github.com/ryotapoi/somniloq/cmd/somniloq@latest
```

## クイックスタート

```bash
somniloq config init                      # ~/.somniloq/config/default.toml を作る
somniloq import                           # ログの新しい内容を取り込む
somniloq search --since 2026-10-01        # 指定日以降に動きのあった会話を一覧する
somniloq search "auth bug"                # 本文の語で会話を探す
somniloq show REF --messages 12:18        # 会話の原文を読む
```

`search` は会話ごとに完全な `slq1:...` REF を出す。そのまま `show` に渡す。

## コマンド

| コマンド | 用途 |
|----------|------|
| `config init` | 設定を作る。 |
| `import` | 設定したログ root から新しい内容を取り込む。 |
| `projects` | プロジェクトとセッション数を一覧する。 |
| `search` | 語・期間・入力・source・プロジェクトで会話を探す。 |
| `show` | 1 つ以上の会話の原文を読む。 |

フラグと出力形式は `somniloq <command> --help` で確認する。

## 補足

- `import --full` は選択した入力を今のログから作り直す。元ログが消えた履歴は消える。
- 生成される設定は `~/.claude/projects`、`~/.codex/sessions`、`~/.cursor/projects` を読む。ほかの root を読むときは `[[inputs]]` を足す。

## 詳細

- [CLI の出力形式](docs/cli-contract.md)
- [目的と非目標](docs/requirements.md)
- [変更履歴](CHANGELOG.ja.md)

## ライセンス

[MIT License](LICENSE)

外部ライブラリと Go 本体のライセンス・著作権通知は
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) を参照してください。
