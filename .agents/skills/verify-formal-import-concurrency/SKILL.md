---
name: verify-formal-import-concurrency
description: 同じ DB に対する Codex・Claude Code の差分 import と `--full` が重なったときの規則を、TLA+ のモデルで検査する。import の走査、取り込み位置の照合、本文の置き換え、取り込み時刻、操作 lock を変えるときに使う。
---

# 並行 import の形式検証

モデルが Go の実装を表すと確認した commit は `801bc6a57c1cab03738b8965ae3982bdb62f2c83`。対象のコードがこれより後に変わっていたら、モデルの各動作に付けた注記とコードを照合し直してから検査する。照合し直したら、この commit を更新する。

## 対象のコード

対象のコードを変える変更では、この検査を実行する。

- `cmd/somniloq/import.go` の `importConfiguredCmd`
- `internal/core/operation_lock*.go` の `LockOperation`、`lockOperationFile`
- `internal/core/input.go` の `CanonicalPath`、`InputKey`
- `internal/core/import.go` の `Import`、`timeNow`
- `internal/core/db.go` の `Begin`、`writeTx.Commit`、`writeTx.Rollback`
- `internal/core/import_codex.go` の `importCodexGroups`、`codexImportHasMissingSavedPath`、`retainMissingCodexRecords`、`replaceCodexInput`、`persistCodexGroup`
- `internal/core/import_claude.go` の `importClaudeSnapshots`、`claudeOwnerUnchanged`
- `internal/ingest/codex`、`internal/ingest/claudecode` のファイル列挙、読み取り、所有者ごとの集約
- `internal/core/db_import_state.go` の `getImportState`
- `internal/core/db_write.go` の `ReplaceSession`、`upsertImportState`、`upsertSession`

## 規則

利用者が 2026-12-01 に確認した。

1. 古い時点の読み取り結果で、新しい本文・取り込み位置・取り込み時刻を上書きしない。本文が新しくても、取り込み時刻が古い値に戻れば違反とする。破れると、保存済みの履歴と取り込みの記録が巻き戻る。
2. 差分 import と `--full` が同時に走っても、本文が欠けたまま「変更なし」で終わらない。「変更なし」は、エラーなし・取り込み 0 件・全件スキップを指す。破れると、再実行しても欠落に気づけない。

規則は、操作 lock が効く場合だけを保証の範囲とする。lock を入れる前の版の binary との同時実行や、ハードリンクなどで同じ DB を別のパスで指す場合は範囲外とする。

モデルは規則を次の検査に分けている。`BodyPreserved` は本文の消失、`CursorPreserved` は取り込み位置の後退と消失、`TimePreserved` は session とファイルごとの `imported_at` の逆行、`SkipHasBody` は本文が欠けたままの全件スキップを調べる。

## 実行

リポジトリのルートで `specs/import-concurrency/check.sh` を実行する。所要時間は約 45 秒。TLC 2.19（rev `5a47802`、TLA+ 1.7.4 の配布物）を使う。`~/.local/bin/tlc` を使い、環境変数 `TLC` で別のコマンドを指定できる。

終了コードの意味は次のとおり。

- 0: すべての設定が期待どおり
- 1: 規則の違反、到達すべき状態への未到達、または期待と異なる反例の種類
- 2: TLC の起動、解析、探索の異常

既定の `matrix` は、Codex と Claude のそれぞれで、lock の有無と import 中の照合の有無の 4 通りを検査する。さらに、規則ごとの壊し方 5 種類を Codex で検査する。

- lock が効く設定では、規則の違反が 0 件であることを期待する。照合がない設定でも同じ結果になる。lock がある限り、import 中の照合は規則を守るのに使われていない。
- lock が効かない設定は範囲外である。下の「範囲外の反例」と同じ種類だけが出ることを確かめる。
- 壊し方の設定では、それぞれの壊し方を検査が捉えることを確かめる。壊し方は、本文の保存を省く、取り込み位置を消す、session の時刻を古くする、取り込み位置の時刻を古くする、変わったファイルをスキップする、の 5 種類。

`specs/import-concurrency/check.sh strict` は、範囲外の反例も違反として扱い、終了コード 1 を返す。

ログは `.tmp/import-concurrency.*/` に出る。設定ごとに、状態数、探索の深さ、探索待ちが 0 件であることを確認する。`Coverage` の違反は、到達すべき状態に到達したことを示す合図で、規則の違反ではない。TLC は反例を見つけても探索を続け、反例の種類ごとに最短の手順を 1 つログに出す。状態の除外条件はない。

## 失敗したとき

ログの手順を Go の関数と順に照合する。

- 実コードでは起きない手順なら、モデルが誤っている。モデルを直す。
- 実コードで起きる手順なら、コードの不具合である。確かめるには、`.tmp/` に置いたリポジトリのコピーで処理の途中に止める仕掛けを入れ、Go のテストでその順番を作る。本文、取り込み位置、時刻、報告を直接確かめる。

失敗を通すために、規則やモデルを弱めない。仕様を意図して変える場合は、旧規則・新規則・理由を利用者に示して確認を得る。確認を得るまで、結果は仮のものとして扱う。規則、モデル、壊し方を変えたら、書いた担当とは別の担当に点検させる。

## 範囲外の反例

lock が効かない場合にだけ起きる反例。いずれも commit `801bc6a` の実コードで再現を確認した。

- **古い差分 import が別ファイルの本文を消す。** A が走査を終えた後、B が同じ session の新しいファイルを取り込む。A は自分が走査したファイルだけで session を作り直す。import 中の照合は A が走査したファイルしか見ないので、この作り直しを止められない。次の差分 import は全件スキップになり、本文は欠けたまま戻らない。
- **古い `--full` が別ファイルの本文と取り込み位置を消す。** A は古いファイル一覧で入力全体を置き換える（`replaceCodexInput`、`importClaudeSnapshots`）。次の差分 import で戻る。
- **Claude の `--full` が同じファイルを前の版に戻す。** 本文を読んだ後で照合用の取り込み位置を読むため、その間に入った追記を取りこぼす。Codex の `--full` は、最初の DELETE で書き込みを確保してから本文を読むので、この反例は起きない。
- **照合を外すと、差分 import でも同じファイルの本文と取り込み位置が前の版に戻る。** 照合がある場合に拒否することは、`TestImportSnapshotRejectsConcurrentAppend` が確かめている。
- **取り込み時刻だけが古い値に戻る。** 先に始まった import が後から保存すると、開始時刻から取った `imported_at` が古い値に戻る。両 source の差分と `--full` で起きる。

## 検査の範囲と前提

- source ごとに別々に検査する。DB 1 個、入力 1 個、session 1 個を使う。同時に始まりうる import 2 回と、その両方が終わった後の差分 import 1 回を調べる。
- ファイルは最大 2 個。既存のファイルへの完全な行の追記を 1 回と、同じ session への別ファイルの追加を 1 回まで起こせる。
- 初期の DB は、空の場合と取り込み済みの場合の両方を調べる。2 ファイルを読む順はどちらも調べる。開始時刻が同じ秒の場合と、開始ごとに秒が進む場合も調べる。
- ファイルの版は、本文の長さ、取り込み位置、hash をまとめた 1 つの値で表す。
- SQLite は通常の rollback journal、書き込みは 1 つずつ、失敗したら rollback する、と仮定する。
- Codex と Claude は `InputKey(source, root)` が異なり、書き込みは `input_id` ごとに分かれる。source をまたぐ SQLite の待ちは調べない。

調べていない範囲: WAL、3 回以上の同時実行、複数の入力や session にまたがる失敗、ファイルの削除や置き換え、途中で切れた行、時刻の補正、メタデータや親子関係の変更、旧版の binary の実装そのもの、OS や SQLite のクラッシュからの復旧。

lock なしの設定は、今の取り込みコードが共通の操作 lock を取れない状況を表す。照合なしの設定は比較だけを外し、SQLite の読み取りは残す。
