---
name: verify-formal-import-concurrency
description: 同じ操作 lock を使う Codex・Claude Code の差分 import と全件 import を TLA+ のモデルで検査する。import の走査、変更判定、本文の置き換え、取り込み時刻、操作 lock を変えるときに使う。
---

# 並行 import の形式検証

## 規則

利用者が 2026-12-01 に確認した。

1. 古い時点の読み取り結果で、新しい本文・取り込み位置・取り込み時刻を上書きしない。本文が新しくても、取り込み時刻が古い値に戻れば違反とする。破れると、保存済みの履歴と取り込みの記録が巻き戻る。
2. 差分 import と `--full` が同時に走っても、本文が欠けたまま「変更なし」で終わらない。「変更なし」は、エラーなし・取り込み 0 件・全件スキップを指す。破れると、再実行しても欠落に気づけない。

保証の対象は、同じ DB の操作 lock を共用する import。lock を入れる前の版の binary との同時実行や、ハードリンクなどで同じ DB を別のパスで指す場合は範囲外とする。

操作 lock を取得した後に import の開始時刻を記録し、取り込み結果と診断の出力が終わるまで lock を保持する。`--full` は今回の走査から元ログが見つからなかった履歴と取り込み位置を取り除く。列挙後に現れたファイルや、読み取り後に追加された行は、次の差分 import が読み取る。Codex の差分 import は session ごとの transaction で保存するため、一部の session の保存に失敗しても、他の session の commit は残る。

## 対象のコード

以下の対応は、この表を更新した commit のツリーで照合した。

差分 import の `Capture` で取得した前回の取り込み位置は、Codex では `Hash` と `Compare`、Claude Code では `Compare` の変更判定に使う。両 source の `--full` は `Capture` を省く。transaction の開始以降、DB 上の取り込み位置への操作は保存と削除に限る。操作 lock により、run の途中で DB を変えるのはその run の `Commit` だけなので、DB だけを読む `Capture` は 1 つの動作にし、transaction 内の書き込みは `Commit` にまとめる。ファイルを読む `Hash` と `Read` は `Grow` が割り込みうるため path ごとに分ける。対象の Go コードを変えるときは、対応と既知の差を見直し、照合した commit を記録する。

| モデルの動作 | 照合先 |
|---|---|
| `Start` | `cmd/somniloq/config.go` の `loadConfig` と、その設定値を source に変換する `internal/core/types.go` の `ParseSourceCLIName`、`cmd/somniloq/main.go` の import dispatch と `openImportDB`、`cmd/somniloq/import.go` の `importConfiguredCmd`、`internal/core/operation_lock*.go` の `LockOperation`、`OpenImportDB`、`lockOperationFile`、`internal/core/import.go` の `Import`、`importWithClock`、`currentImportTime`、`importRunners`。入力の分離は `internal/core/input.go` の `InputKey` と `EnsureInput`。 |
| `Report` | `importConfiguredCmd` が lock を保持したまま出力する取り込み結果と診断。返されたコマンドエラーを `cmd/somniloq/main.go` の `main` が表示するのは lock の解放後で、モデルの範囲外。 |
| `Scan`、`Read` | `internal/ingest/codex` の `ScanFiles`、`ImportPass.BuildGroups` と `readRollout`、`internal/ingest/claudecode` の `ScanFiles` と `BuildSnapshots`。Codex の `BuildImportIndex` が owner ID を得るための読み取りは、本文の版も取り込み位置も決めないため動作を置かない。`Grow` は入力側の追加・追記を表す。 |
| `Capture`、`FindMissing`、`Hash`、`Compare` | `internal/core/db_import_state.go` の `GetImportState`、`internal/core/import_codex.go` の `importCodexGroups` と `codexImportHasMissingSavedPath`、`internal/ingest/codex` の `HashFile`、`internal/core/import_claude.go` の `importClaudeSnapshots` と `claudeOwnerUnchanged` |
| `Commit`、`Rollback` | `internal/core/db_write.go` の `importWriter.begin` と `internal/core/db.go` の書き込み型 `DB` の `Begin`、`writeTx.Commit`、`writeTx.Rollback`。`writeCodexOwner`、`replaceCodexInput`、`writeClaudeSnapshot` が行う保存・削除を commit 時にまとめて反映する。Codex の `--full` は `prepareCodexInput` で書き込み前に各 rollout の prefix を確定する。`replaceCodexInput` は対象入力の旧データを削除し、`PreparedOwner.Replay` で確定済みの長さと hash を照合して本文を復元する。transaction の開始から commit までの書き込みは commit 時にだけ見えるため、`Commit` にまとめる。追記だけを扱うモデルでは replay は `Read` で確定した版を使う。 |

## 実行

モデルを変更したら、commit 前にリポジトリのルートで `bash scripts/verify-formal.sh` を実行する。実行条件は [検証手順](../../../docs/verification.md) に従う。変更の有無にかかわらずモデルを検査するときは `specs/import-concurrency/check.sh` を引数なしで直接実行できる。所要時間の目安は約 30 秒。TLC 2.19（rev `5a47802`、TLA+ 1.7.4 の配布物）を `~/.local/bin/tlc` に用意する。環境変数 `TLC` で別の起動コマンドを指定できる。

Codex と Claude Code の両方で、通常設定と 5 通りの壊し方を検査する。通常設定では、規則違反がなく、以下の経過がログに出ることを確かめる。

- 操作 lock の競合。差分と全件の競合、報告中の競合も含む。
- 列挙後のファイル追加、読み取り後の追記。
- 差分と全件の commit、後続の差分 import の commit、全件スキップの報告、rollback。

壊し方は設定ごとに一つを有効にする。対象の検査が違反を報告することを確かめる。

| 壊し方 | 違反を検出する検査 |
|---|---|
| 本文の保存を省く | `BodyPreserved` |
| 取り込み位置を消す | `CursorPreserved` |
| 本文を新しくするのに session の `imported_at` を古くする | `SessionTimePreserved` |
| 本文を新しくするのに取り込み位置の `imported_at` を古くする | `CursorTimePreserved` |
| 変わったファイルをスキップする | `SkipHasBody` |

ログは `.tmp/import-concurrency.*/` に出る。設定ごとに状態数、探索の深さ、探索待ち 0 件を確認する。`Coverage` の違反は、到達を確かめるために TLC に出させる経過である。TLC は違反を見つけた後も探索を続ける。状態の除外条件はない。以下は `check.sh` の終了コードである。

- 終了コード 0 は、通常設定と壊し方がすべて期待どおりだったことを示す。
- 終了コード 1 は、通常設定の規則違反、必要な経過への未到達、または壊し方の検出漏れを示す。
- 終了コード 2 は、引数の誤り、作業場所の作成失敗、設定ファイルの作成・書き込み失敗、TLC の起動・解析・探索の異常、警告、版の不一致を示す。

## 失敗したとき

通常設定で規則違反が出たら、ログの手順を合意済みの仕様と上の照合先に一つずつ照らす。仕様で実行できない手順なら、モデルを直す。実行できる手順なら、`.tmp/` のコードのコピーで処理を途中で止める仕掛けを使い、その順番を Go テストで作って、本文・取り込み位置・時刻・報告を確認する。壊し方の検出が漏れたら、ログを読み、壊した処理に到達しているかと、検査が該当の規則を捉えているかを確認する。

失敗を通すために規則やモデルを弱めない。仕様を意図して変えるときは、旧規則・新規則・理由を利用者に示して確認を得る。確認を得るまで結果は仮とする。規則、モデル、壊し方を変えたら、書いた担当とは別の担当に点検させる。

## 検査の範囲と前提

- source ごとに、DB 1 個、入力 1 個、session 1 個で検査する。競合しうる起動 2 回があり、両方の終了後に差分 import を 1 回起動できる。先の 2 回が取得した時刻は同じ秒か 1 秒ずつ進み、後続の差分 import は最後に取得した秒を使う。
- ファイルは最大 2 個。最初に存在するファイルに完全な行を 1 回追記でき、同じ session の別ファイルを 1 回追加できる。DB は空か、最初のファイルを取り込み済み。2 ファイルを読む順は両方調べる。ファイルの版は本文の長さ、取り込み位置、hash をまとめた値で表す。 Codex の `readRollout` は、処理した物理行の生 bytes から全体 hash・ファイルサイズを求め、未解析の未改行末尾を `LastOffset` から除く。読み取り中の完全な行の追記は EOF に到達する前なら同じ `Read` の版に入り、EOF に到達した後なら次の差分 import が読む。
- `--full` の commit は、列挙したファイルの読み取り結果で入力を再構築する。走査から外れたファイルの保存済み履歴が実際に消える過程は、ファイル削除がないこの探索の範囲外。次の差分 import はファイルを列挙し直し、読み取った版と保存済みの版を比較する。
- DB の書き込みは commit 時にまとめて反映され、失敗時は rollback されると仮定する。1 session の失敗は扱う。複数 session にまたがる挙動は Go のテストで確認する。Codex の全件 import が最初に失敗した owner で打ち切る挙動は `TestCodexFullReportsAllReadErrorsFromFirstFailedOwner` と `TestCodexImportDiagnosticOrderAndLimit`、prefix の書き換え・切り詰め時の rollback と追記の繰り越しは `TestCodexFullReplayKeepsInputAtomic` で確認する。差分 import の一部失敗はこのモデルの探索範囲外。
- Codex と Claude Code は `InputKey(source, root)` が異なり、`input_id` ごとに保存される。source をまたぐ SQLite の待ち、SQLite の journal mode や OS の lock 実装そのものは扱わない。

ファイルの削除・置き換え、途中で切れた行、時計の補正、メタデータや親子関係の変更、外部の Git プロセスの待ちや失敗、OS や SQLite のクラッシュからの復旧は調べていない。合格が示すのは、この有限モデルの範囲で規則違反がなかったこと。
