---
name: verify-formal-migration
description: 固定 snapshot のコピー・再実行、Codex 本人単位の旧履歴置換、通常 import を挟んだ検索・閲覧を TLA+ で検査する。対象の保存・読取経路や操作 lock を変えるときに使う。
---

# 旧履歴移行の形式検証

## 規則

利用者が 2026-12-01 に確認した。

1. 初回コピーが確定してから対象の Codex 本人グループの移行が正常に確定するまで、途中停止・通常 import・再実行を何度挟んでもその本人の旧会話と旧本文を保持する。正常に確定したときは該当する本人だけを解析結果に置き換える。本人本文 0 件も正常な解析結果に含める。破れると失敗した本人や別の本人の履歴が欠けるか、解析済みの正しい履歴に置き換わらない。
2. 検索では、本人に新しい会話があれば新本文だけを返す。その本人の旧側にだけある本文も、置換が確定するまで検索結果から外れる。新しい会話がない本人については保持中の旧本文を返す。旧・新の参照を直接 `show` に渡すと、それぞれの参照に保存された本文を返す。置換が確定して廃棄された旧参照では本文は返らない。検索に旧・新が混ざると同じ会話が二つに見え、保持中の旧参照が開けないと保存していた参照から履歴をたどれない。

「移行が正常に確定する」は、移行先 DB で対象の本人グループの transaction が commit することを指す。

## 実行

リポジトリのルートで `specs/migration/check.sh` を実行する。TLC 2.19（rev `5a47802`、TLA+ 1.7.4 の配布物）の起動コマンドを `~/.local/bin/tlc` に置く。環境変数 `TLC` で別の起動コマンドを指定できる。所要時間の目安は約 20 秒。全ログと設定は冒頭に出る `.tmp/migration.*/` に保存される。

- 終了コード 0 は、保持・置換・検索・直接表示の規則がすべての到達状態で成立し、必要な経路への到達と壊し方の検出が期待どおりだったことを示す。
- 終了コード 2 は引数、検査器の起動・版・警告、探索の異常、または期待した検査結果との不一致を示す。

通常設定は 308 状態、探索の深さ 15、探索待ち 0 件、警告なし。初回コピー前の中断、コピー完了、一部失敗、新旧が併存する本人と旧会話だけの別本人がいる状態、失敗後の通常 import と再実行、再実行中の再失敗、再実行の成功、先行確定済み本人の再試行失敗、正常な空結果への到達をそれぞれ探索する。空結果の検査は、通常 import が先に本文を確定した状態からの置換にも到達する。`Never*` の反例が該当の状態へ実際に到達した証拠になる。TLC は反例を見つけた後も探索を続ける。

| 検査 | 違反を検出するための壊し方 |
| --- | --- |
| `CopyBoundary` | コピー確定前に旧行を公開する。同一 snapshot の再実行でコピーを繰り返す。 |
| `RetainedOwners`、`RetainedBody` | 失敗した本人の旧会話・旧本文をそれぞれ消す。置換を確定するときに別本人の旧会話・旧本文をそれぞれ消す。 |
| `RetiredOwners`、`RetiredBody` | 置換が確定した本人の旧会話・旧本文をそれぞれ残す。 |
| `ReplacementOwner`、`NonemptyReplacement` | 確定時の新しい本人会話・本文を省く。確定済み本人の本文を後の失敗で失う。 |
| `ImportedBodyPreserved` | 移行が一度も確定していない本人について、通常 import の後の再失敗で保存済みの新本文を消す。期待値には通常 import の入力本文を使う。 |
| `EmptyReplacement` | 空の新本文に旧本文を混ぜる。正常な空結果の保存時に通常 import で確定した新本文を残す。 |
| `SearchUsesCurrent` | 新しい会話がある本人の検索に同じ本人の旧本文を混ぜる。 |
| `SearchUsesLegacy` | 新しい会話がある本人が一人でもいれば、旧会話だけの別本人を検索から外す。 |
| `LegacyShowMatchesStorage` | 新しい会話がある本人の旧参照を直接開いたときに本文を隠す。 |
| `CurrentShowMatchesStorage` | 新旧が併存する本人の新しい参照から旧本文を返す。 |

## 製品で既知の表示違反

現在の CLI は、コピー完了後に通常の差分 import が置換前の本人の新本文を保存すると、同じ本人の旧・新の双方を検索結果に返す。最短経路は、初回コピー、置換せず終了、通常の差分 import の順。移行を一部失敗させても起こり、同じ snapshot で本人の置換を確定させると新しい参照だけが残る。

モデルの検索は確定した規則に従い、旧・新が併存する場合を含め全状態を検査する。製品の検索をモデルに合わせる作業は [backlog](../../../backlog/backlog.md) の「通常 import 後に旧・新の本文が二重に表示される不具合を直す」で行う。

### CLI での再現

1. [移行 fixture](../../../internal/ingest/testdata/v0.14.0-migration/README.md) の `legacy.sql` で一時 snapshot を作る。旧会話・旧本文を差し替え、`child` の旧本文に `child own` と旧側固有の `legacy-only`、`inherited-only` に旧本文を 1 件入れる。設定で新しい DB と 1 個の Codex 入力ディレクトリを指定する。
2. 入力に `01-child.jsonl` の末尾へ壊れた JSON 行を加えたファイルと、メタデータ行だけにした `05-inherited-only.jsonl` を置く。`somniloq migrate --config CONFIG --from SNAPSHOT` を実行する。終了コード 1、コピー実施、1 本人が正常な空結果で置換、1 本人が失敗し旧会話と本文 2 件を保持する。
3. `01-child.jsonl` を元の fixture に戻し、`somniloq import --config CONFIG --source codex` を実行する。失敗した本人の新本文が保存され、旧本文 2 件は残る。`somniloq search --config CONFIG --format json -F 'child own'` は legacy と入力 root に対応する 2 グループを返す。各 `ref` を `somniloq show --config CONFIG --format json REF` で開くと、どちらも同じ `child own` を 1 行返す。旧側は `legacy_saved`、新側は `source_record`。最短経路は手順 2 で空の入力ディレクトリを使い、手順 3 で元の `01-child.jsonl` を置くと確認できる。
4. 同じ snapshot で `migrate` を再実行する。コピーは実施されず、`child` の旧会話と本文 2 件が置換される。検索の 1 グループと新しい参照の `show` に `child own` が残る。

次の順番でも照合する。

- 手順 3 の後でもう一度壊れた行を足して `migrate` を実行すると、終了コード 1 になり、`child` の旧本文 2 件と通常 import 済みの新本文を保持する。検索 2 グループと旧・新それぞれの `show` も同じ内容を返す。
- 空の入力ディレクトリで初回コピーを済ませ、`05-inherited-only.jsonl` の `subagent_history_start_ordinal` を 82 から 3 に変えたファイルを置く。通常 import は `inherited only` を本人の新本文に保存する。メタデータ行だけを残してから同じ snapshot で移行を再実行すると、本人の新会話を残して旧会話・旧本文と新本文を取り除く。別本人の旧履歴は残る。確定前に `search --format json -F -e 'inherited only' -e 'old empty-owner history'` が返した 2 グループは消え、新しい参照で `show` を実行しても本文は 0 件になる。

照合時はこの手順の旧会話・旧本文、新会話・新本文、コピー完了記録を一時 DB で確認した。別スナップショットの拒否や読取専用性を含む fixture 検証の入口は [検証ルール](../../../docs/verification.md) にある。

## コードとの対応

移行操作を SQLite につないだ変更の基点は commit `2f67b504ecbe5feeb16087b2d3098cc21cd7636b`。下表の確定箇所はこの表を更新した変更で照合した。ビルドした CLI と合成 fixture で初回コピー、同一 snapshot の再実行、別 snapshot の拒否、通常 import、本人本文 0 件の確定、保持・確定済み履歴の検索と直接表示を確認した。モデルが求める新旧併存時の検索結果との製品照合は検索の修正時に行う。

| モデルの動作・観測 | 照合先 |
| --- | --- |
| `StartMigration`、`StopMigration` | `internal/core/migrate.go` の `Migrate` が `LockOperation` を取得し、`internal/core/migration_operations.go` の `startMigration` で完了記録と同じ digest を確認する。正常終了時は `stopMigration` を呼んで lock を解放する。途中停止でも既に確定した状態を保持し、プロセス終了時に OS が lock を解放する。 |
| `CommitCopy` | `migration_operations.go` の `commitCopy` が `internal/core/migrate_snapshot.go` の `beginCopy`、`copySnapshotRows`、`writeCopyReceipt` を通して schema・旧会話・旧本文・完了記録を同じ transaction に書く。最後に `checkSnapshot` で元の digest と sidecar を照合して commit する。 |
| `FailGroup`、`CommitGroup` | `internal/ingest/codex` の `BuildMigrationIndex` と `BuildMigrationGroups` が本人と解析結果を決める。`migration_operations.go` の `commitGroup` が `migrate.go` の `beginGroup` から入力登録と保存済み rollout の照合、`saveCurrentGroup` で新会話・本文・文脈・関係・cursor の保存、`removeLegacyBody` と `removeLegacyConversation` で同じ snapshot・source・本人 ID の旧行削除を行う。`sqliteMigrationGroupTx.Commit` が commit 直前に rollout を照合し、失敗時は rollback する。`replaceMigrationGroups` は失敗を記録して次の本人へ進む。 |
| `CommitImport` | `cmd/somniloq/import.go` の `importConfiguredCmd` が同じ操作 lock を取り、`internal/core/import_codex.go` の `importCodexGroups` が差分 import の本人グループを確定する。通常 import は旧履歴を変更しない。 |
| `Search` | `cmd/somniloq/search.go` の `ReadSnapshot` と `internal/core/search_groups.go` の `searchOwners`、`candidateBodies` が検索の照合先。現在は旧・新を別の参照として読むため、同じ本人に新しい会話があっても旧本文を返す。 |
| `ShowLegacy`、`ShowCurrent` | `cmd/somniloq/show.go` の `ReadSnapshot` と `internal/core/db_messages_summary.go` の `GetSessionMessagesFiltered` が、指定の参照に応じた本文を読む。 |

## 範囲と前提

固定した旧 snapshot、移行先 DB、Codex 入力 root を各 1 個、異なる本人を 2 人とする。一方は旧本文 2 件・解析後の本文 1 件、他方は旧本文 1 件・解析後の本文 0 件。失敗は解析時と transaction の rollback を同じ遷移で表す。各本人を 1 実行で一度処理し、同じ結果での再実行は回数に上限を置かず、同じ有限状態に戻る。独立した本人について両順を検査する。通常 import は一度に本人 1 人の本文を保存する。空で置換する本人は、置換の前に本文ありの入力を取り込める。置換を確定する移行ではメタデータだけの入力に切り替え、その後も空の解析結果を使う。入力中の失敗原因や修復は、次回の操作の成功・失敗として抽象化する。読み手は各 transaction の確定済み DB を観測する。

snapshot や入力 root の変更、他 source、`--full`、古い binary や同一 DB の別名で操作 lock を共用しない構成、SQLite と OS 自体の障害は検査外。ファイルの版・cursor・時刻、検索の絞り込みや祖先・子孫の展開も検査外。コピー完了記録、旧履歴、本人単位の確定、公開される本文を追うために専用モデルが必要で、[並行 import モデル](../../../specs/import-concurrency/ImportConcurrency.tla) の変更は不要。製品で既知の検索の違反は、別々に lock を取得した操作の間で起きる。

## 失敗したとき

ログに出た操作を照合先と比較し、実装で起こり得るなら一時 DB と fixture で検索・表示まで再現する。モデルでだけ起こる操作は、実装に合うようモデルを直す。必要に応じて隔離コピーで実コードを壊して検出を試す。`removeLegacyBody` と `removeLegacyConversation` の削除条件を `session_id<>?` に変えると、`TestMigrateFixtureReplacementOracle` が検出する。

結果を通すために規則やモデルを弱めない。規則を意図して変えるときは変更前後の文言と根拠を利用者に示し、確認までは結果を仮とする。規則・モデル・壊し方を変えたら別の担当に点検させる。コードとの対応と CLI の結果を確認し直したときは照合した commit を記録する。対応表とコードを同じ変更で更新するときは、その変更の基点を記録する。
