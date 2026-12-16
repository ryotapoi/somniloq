# 検証ルール

## 全変更に共通する gate

完了前に変更前の基準 commit を指定して `VERIFY_BASE=main bash scripts/verify.sh` を通す。例の `main` は作業ブランチの分岐点など、今回の変更を含まない commit に置き換える。コメント上限と配布済み DB fixture は基準 commit と作業ツリーで比較する。基準 commit が上限表の導入前で、比較範囲に導入 commit が含まれる場合は、初版の表をコメント上限の比較に使う。

CI の両 job は全履歴を取得する。push では更新前の commit、pull request では base commit、手動実行では必須入力 `base` を `VERIFY_BASE` に渡す。push の更新前 SHA が全て 0 の場合は `HEAD` と `origin/main` の merge base を使う。形式検証 job は、基準 commit と `HEAD` の間で `specs/import-concurrency/` に変更がある場合か、Git で判定できない場合に `specs/import-concurrency/check.sh` を直接実行する。

通知の生成方法と配布時の扱いは [release](release.md) に従う。

## 変更条件ごとの追加確認

| 変更条件 | 必須確認 |
|---|---|
| JSONL のパース、フィルタ、正規化、import の保存境界 | 影響する Claude Code / Codex / Cursor Agent の入力例で取り込みを確認する。Cursor Agent を含む共通 ingest の変更では、[JSONL 形式](jsonl-format.md) の Cursor Agent 節に従い、未知 timestamp を補完しないこと、path 由来の session / message identity、物理行を保持する差分取り込み・再処理で重複や順序ずれを生まないことも確認する。既存 DB と新規取り込みの意味がずれないか、`--full` による再取り込みの案内が必要かも確認する。 |
| Codex・Claude Code import の走査、取り込み位置の照合、本文の置換、取り込み時刻、操作 lock | [並行 import の形式検証](../.agents/skills/verify-formal-import-concurrency/SKILL.md) に従って、Go の実装とモデルの対応および既知の差を見直す。 |
| `specs/import-concurrency/` | commit 前に `bash scripts/verify-formal.sh` を通す。対象の未ステージ・ステージ済み・未追跡の変更がある場合か、Git で判定できない場合に TLC 2.19 で検査する。変更の有無にかかわらず検査する手順は [並行 import の形式検証](../.agents/skills/verify-formal-import-concurrency/SKILL.md) に従う。 |
| SQLite schema、DELETE を伴う処理 | 一般 schema 管理では対象の旧形式 DB と空 DB、再実行性を確認する。DELETE を伴う処理では対象あり・なしを確認する。確認を伴う処理では TTY での承認・拒否、`--yes`、非対話時の拒否について、データ、stdout、stderr、終了コードを確認する。 |

## SQL と集約のレビュー

`MAX(<TEXT カラム>)` を含む SQL 変更では順序の意味を確認する。集約 query では GROUP BY key と出力値の変換が一致するか確認する。import のフィルタ・スキップ・保存境界を変えるときは既存 DB と新規取り込みの意味の差を確認し、必要なら `--full` の案内を更新する。

## 制約と例外

- Codex の PostToolUse hook は `.go` 編集後に `goimports -w` を試みるが、`jq` や `goimports` の未導入・実行失敗時も成功終了する。hook の実行を format gate の代わりにしない。
- permission error のテストには root 実行時に skip されるものがある。権限処理を変更した場合は非 root 環境で該当ケースを確認する。
- repository path の一部テストは `git` コマンドを実行する。`git` を利用できない環境での失敗を製品の回帰と判定しない。
- 外部 API、実機 UI、外部サービス連携に固有の検証 gate はない。
