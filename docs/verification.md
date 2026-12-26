# 検証ルール

## 全変更に共通する gate

完了前に `bash scripts/verify.sh` を通す。

## 変更条件ごとの追加確認

| 変更条件 | 必須確認 |
|---|---|
| JSONL のパース、フィルタ、正規化、import の保存境界 | 影響する Claude Code / Codex / Cursor Agent の入力例で取り込みを確認する。Cursor Agent を含む共通 ingest の変更では、[JSONL 形式](jsonl-format.md) の Cursor Agent 節に従い、未知 timestamp を補完しないこと、path 由来の session / message identity、物理行を保持する差分取り込み・再処理で重複や順序ずれを生まないことも確認する。既存 DB と新規取り込みの意味がずれないか、`--full` による再取り込みの案内が必要かも確認する。案内は CHANGELOG に書く。 |
| Codex・Claude Code import の走査、取り込み位置の照合、本文の置換、取り込み時刻、操作 lock | [並行 import の形式検証](../.agents/skills/verify-formal-import-concurrency/SKILL.md) に従って、Go の実装とモデルの対応および既知の差を見直す。 |
| `specs/import-concurrency/` | commit 前に `bash scripts/verify-formal.sh` を通す。変更の有無にかかわらず検査する手順は [並行 import の形式検証](../.agents/skills/verify-formal-import-concurrency/SKILL.md) に従う。 |
| SQLite schema、DELETE を伴う処理 | 一般 schema 管理では対象の旧形式 DB と空 DB、再実行性を確認する。DELETE を伴う処理では対象あり・なしを確認する。確認を伴う処理では TTY での承認・拒否、`--yes`、非対話時の拒否について、データ、stdout、stderr、終了コードを確認する。 |

## 外から見える面

外から見える面は、各パッケージの `testdata/*.golden` で固定する。

## SQL と集約のレビュー

SQL を変えるときは、[要件](requirements.md) の「SQL と公開境界」を満たすか確認する。

## 制約と例外

- permission error のテストには root 実行時に skip されるものがある。権限処理を変更した場合は非 root 環境で該当ケースを確認する。
- repository path の一部テストは `git` コマンドを実行する。`git` を利用できない環境での失敗を製品の回帰と判定しない。
- 外部 API、実機 UI、外部サービス連携に固有の検証 gate はない。
