# ADR とコードコメントをなくす設計

somniloq の ADR とコードコメントを、最終的になくすための設計である。目的は、agent が読んで動く自然言語（結果が決定論的でないもの）をなくすことにある。守るべき規則は、構造・型・lint・テスト・検査の失敗文に移す。見本は `~/Sources/ryotapoi/mdhop` の `backlog/adr-comment-removal.md`（commit c4ad02b の時点）で、節の立て方と記号はそれに合わせる。

`backlog/backlog.md` の「ADR・コメント削減」のグループのタスクが、この文書の節（「案 N」「横断 A〜E」「R00」「4.1」など）を参照する。最後の段を終えたら、関連するタスクと一緒にこの文書を消す。

## 利用者の決定（2026-12-12）

- **目的**: ADR とコメントを消すのは手段である。目的は、agent が読んで動く自然言語をなくすことにある。requirements.md など別の文書に移すことは、目的の達成として数えない。
- **横断 A**: v0.16.1 で入れた面の golden と `scripts/human-review.sh` で済んでいる。作り直さない。
- **linter**: golangci-lint を入れる（横断 E）。ADR 0030 の「linter は追加しない」はやめ、golangci-lint を入れる段で ADR 0030 を消す（superseded を挟まない）。
- **superseded の ADR**: 消す。退けた案を網羅した一覧は作らない。消す前にやるのは、ほかのどこでも止まっていない案と、current の ADR にしか否定が無い項目を、検査にすることだけにする（案 10）。
- **書き込み transaction の中で外部プロセスを起動しない**: この方針を守る。ADR には書かず、構造と検査で表す。今これを破っている Codex の `import --full` を直す（案 4）。
- **TLC**: CI に入れる。モデルや対象のコードを変えたときだけ回し、ローカルと CI で同じ script を使う（横断 D）。

## 確かめた事実

調べた時点は commit 5ceb8d6（v0.16.1）である。設計案はすべて提案で、効果は推測である。確かめた事実は次のとおり。

- **規模**: 本番は 55 ファイル・8,081 行。テストを含めると 25,399 行。package ごとの本番は、core が 21 ファイル・3,799 行、cmd が 18 ファイル・2,304 行、ingest 系の 4 package が合わせて 14 ファイル・1,804 行。
- **コメント**: 445 行・262 塊。行頭の `//` が 436 行、行末が 9 行、`/* */` は 0 件。`//nolint` と `// Code generated` は 0 件、`//go:build` は 3 行。`scripts/` 以下の Go にはコメントが無い。
- **ADR**: current が 7 件（0001、0008、0021、0022、0027、0029、0030）、superseded が 23 件。current の ADR は superseded の ADR を番号で 1 か所も参照していない。superseded を番号で引くのは Go のコメント 2 か所（`internal/ingest/claudecode/jsonl.go:34`、`internal/ingest/codex/jsonl.go:42`。どちらも ADR 0023）だけ。
- **ADR 0008 は今のコードと合っていない**: ADR が書く `claudecode.SessionMetaWriter` と `var _` の検査は、commit e1a7e81 で消えている。今ある拡張 interface は `cursoragent.ImportTransaction`（`internal/ingest/cursoragent/adapter.go:21`）だけ。ADR 0029:9 の「Claude 固有の書き込みだけを拡張 interface に置く」も合っていない。
- **書き込み transaction の中の git**: Codex の `--full` は `internal/core/import_codex.go:243` で `Begin` した後、:257 で `BuildGroups` を呼ぶ。`BuildGroups` は `internal/ingest/codex/group.go:118,129` で resolver（git）を呼ぶ。差分 import と Claude の import は、`Begin` の前に解決する。
- **DB の型**: `OpenDB`・`OpenDBRead`・`OpenDBForImport` はどれも同じ `*DB` を返す（`internal/core/db.go:55-61`）。`ReadSnapshot(read func(*DB) error)` は `*DB` を渡すので、snapshot の外の `db` でも同じ method を呼べる。`(*DB).UpsertSession`・`InsertMessage`・`UpsertImportState`・`DeleteInputs`・`GetMessages` は、本番では `*DB` に対して呼ばれていない（grep による。道具では確かめていない）。
- **操作 lock**: `LockOperation` は `*os.File` を返し（`internal/core/operation_lock.go:15`）、`Import(db *DB, opts)` は lock を受け取らない。lock を先に取る規則はコメントにしかない。
- **source**: `type Source string`。`switch` での分岐は無い。`==` の比較が 5 か所、map での振り分けが 1 か所（`internal/core/import.go:42`）、SQL の文字列に source を直接書いた箇所が 2 か所（`db_messages_summary.go:15`、`db_schema.go:13` の CHECK）。DB から読んだ値を検証せずに `Source(x)` に変える箇所が 3 か所。
- **既存の検査の方式**: `dependency_direction_test.go` は `go/build` の import 一覧を文字列で照合し、`cmd/` と `internal/ingest/` だけを見る。JSON・TSV の golden は `go/types` で型を付けるが、識別子による直接の呼び出し（`surface_output_source_test.go:59`）しか拾わない。`scripts/internal/skipdiff` は `go/parser` で、受け手の名前が `t` の呼び出しだけを拾う。source を読む検査に、違反の fixture は無い。
- **検査の例外**: `t.Skip*` は 12 か所で、すべて理由の文字列がある（root 実行が 10、symlink が 1、非 UTF-8 の directory が 1）。テストの `runtime.GOOS` は 1 か所。OS 名か build tag を持つファイルは 4 つ。
- **TLC**: `specs/import-concurrency/check.sh` が 12 設定を回し、手元で 22 秒・exit 0。Java と TLC 2.19 が要る。CI にも `scripts/verify.sh` にも入っていない。skill が照合の基準にする commit 7f2c73d から、`internal` と `cmd` を変えた commit が 18 個ある。
- **gate**: `go mod tidy -diff` と `CGO_ENABLED=0 go build ./...` は今 exit 0。CI の `actions/checkout@v7` は `fetch-depth` を指定していない。`t.Parallel` は 0 件。fuzz と多数の seed を回すテストは無い。

---

## 1. 守るべき役割の一覧

### 1.1 消してよいもの（件数）

コメントは行数（括弧内は塊の数）。

| 分類 | ADR | 本番コード | テスト | 合計 | 注記 |
| --- | ---: | ---: | ---: | ---: | --- |
| D1 コードの言い直し | 文の一部 | 49（29） | 21（20） | 70（49） | 手順の見出し、段階のラベル |
| D2 superseded・経緯 | 23 件 | 0 | 4（3） | 4（3） | 「before the fix」「now」「old public mode」 |
| D3 ほかの実体が持つ | 文の一部 | 55（21） | 45（35） | 100（56） | テストの期待値、`docs/cli-contract.md`、help、golden |
| D4 慣習の doc comment | 0 | 28（25） | 2（1） | 30（26） | `Source identifies ...` など |
| X 指令（`//go:build`） | 0 | 1（1） | 2（2） | 3（3） | コメントではない。消さない |

D はいつ消してもよい。R に当たるコメントは本番 196 行（99 塊）、テスト 42 行（28 塊）で、1.2 節の役割を移してから消す。

current の ADR の文のうち、テスト・docs・golden のどこにも固定されていない文は 11 件だった。1.2 節の R31〜R39 に入れた。ADR 0008 と ADR 0029:9 の後半は今のコードと合わず、守る役割を持たない。

### 1.2 統合後の役割（41 個）

列「元の文」は代表だけを挙げる。「止めている検査」は grep とテスト本文で実在を確かめた。「無し」は、その動きを止めるテストが見つからなかったもの。

| ID | 役割 | 元の文（代表） | 防いでいる動き | 止めている検査 |
| --- | --- | --- | --- | --- |
| R01 | パスは記号の順に解決し、`..` を先に畳まない。末尾の要素は Lstat に残す。大小文字だけが違う名前を区別する | `cmd/somniloq/config_init.go:217`、`internal/core/input.go:59-60,100`、`internal/core/db.go:91` | `filepath.Clean` で正規化する、`EvalSymlinks` を直接呼ぶ、DSN を URL エンコードせずに連結する | `config_toml_test.go` の 5 件、`TestCanonicalPath_ResolvesExistingParentAndHome`、`TestDatabaseSymlinkParentPathIdentity` |
| R02 | `config init` の一時ファイル名は、出力先とも DB とも違う名前にする | `config_init.go:253` | `~` の数を固定する、`os.CreateTemp` の乱数に頼る | 無し |
| R03 | 標準 `flag` の制約を補う引数の並べ替えと、ほかの flag の値を食わない `--config` の抜き出し | `show.go:215-216`、`config_init.go:44,70`、`main.go:128` | 並べ替えを消す、lone `-` の後を捨てる | `TestConfigInitRejectsArgumentsAfterLoneDash`、`TestExtractCommandConfigPreservesFlagValues` |
| R04 | `parseFlags` の失敗を、呼び出し側で再び出力しない | `usage.go:33-36` | エラーを 2 回出す | `TestUsageErrorsKeepExactStderr` |
| R05 | 引数・`--format` の検証と import の確認は、DB を開く前に行う | `cmd/somniloq/import.go:83`、`jsonout.go:14-15` | 検証を DB を開いた後に移す | `TestImportConfiguredCmd_RejectsUnexpectedArgumentsBeforeSideEffects` ほか 4 件 |
| R06 | summary が書けなくても診断は出す。summary 行は固定の形 | `cmd/somniloq/import.go:150` | 書き込みの失敗で return する、文言を変える | `TestImportConfiguredCmdReportsDiagnosticsWhenSummaryWriteFails` |
| R07 | JSON は HTML escape をせず、保存した raw 値を出す | `jsonout.go:23-24`（ADR 0022）、`jsonout.go:89-90` | `SetEscapeHTML(false)` を消す、JSON に TSV の escape をかける | 一部。HTML escape は無し（テストは decode して比べる） |
| R08 | 空の alias を拒否する。`ListProjects` は project の絞り込みを無視し、集約は CLI が行う | `config.go:189`、`db_sessions_projects.go:206-208` | 空 alias を許す、集約を二重にする | `TestLoadConfigRejectsEmptyAliasNames`、`TestProjectsCmd_ProjectAliasDisplayAggregatesCanonical` |
| R09 | 日付の境界は、DST でも暦日と壁時計で作る | `filter.go:53,75-76` | `midnight.Add(24*time.Hour)` にする | `TestDayBoundaryDST` ほか |
| R10 | 時刻は instant で比べる。不正な時刻は保存したまま範囲に一致させない。RFC3339 は厳しく検証する | `db_messages_summary.go:31-32`、`db.go:27`、`duration.go:17` | 文字列で比べる、不正な時刻を捨てる、`time.Parse` だけを信じる | `TestInvalidSavedTimestampsRemainReadable` ほか 5 件 |
| R11 | SQL に埋める列名は内部の定数だけにし、列順を scanner と合わせ、session と message の時刻列を区別する | `db_sessions_projects.go:42,129-131,172-174`（ADR 0022） | 利用者の値を列名に連結する、scanner と列順をずらす | 型 `timestampColumn`（untyped の定数は渡せる）、`TestSessionRowQueryPaths_ReturnAllFields` |
| R12 | `:memory:` は 1 接続にする。Commit に失敗した接続を pool に返さない。`defer_foreign_keys` を使う | `db.go:105,168-169,191`、`import_claude.go:341-342` | `SetMaxOpenConns` を上げる、`writeTx` を `sql.Tx` に戻す | `TestWriteTransactionRetainsMemoryAndForeignKeys`、`TestCodexCommitBusyPreservesGroupsAndConnection` |
| R13 | 操作 lock は DB を開く前に取り、操作が終わるまで持つ。lock ファイルを消さない。cursor は書き込みと同じ snapshot で確かめる | `operation_lock.go:12-14,31`、`import.go:54-55,198-201` | lock を DB の後に取る、lock ファイルを消す | `TestImportOperationLockBeforeOpenAcrossProcesses` ほか。lock ファイルを消さないことは無し |
| R14 | 読み取りは 1 つの `ReadSnapshot` の中で行い、本文を持ち出して早く閉じる | `search_groups.go:272-273`、`search_matches.go:108-110`、`session_relations.go:33-35` | 関係・絞り込み・本文を別々の transaction で読む | `TestSearchGroupsSnapshotConsistentWithWriter` ほか |
| R15 | 性能・メモリの工夫（payload を sort に入れない、`WriteTo` を隠す、診断を遅延して作る） | `db_messages_summary.go:127`、`claudecode/snapshot.go:137-138`、`snapshot_diagnostics.go:34` | 副問い合わせを 1 つの SELECT に戻す、`struct{ io.Reader }` を外す | 一部（`TestTimedMessagePageReadsOnlySelectedPayloads` など）。`WriteTo` と遅延生成は無し |
| R16 | Claude の owner snapshot の完全性と置き換えの規則 | `import_claude.go:39-40,150,287-288`、`claudecode/snapshot.go:18-19` | 読めたファイルだけで置き換える、全 owner を置き換える | `TestClaudeIncompleteSnapshotRetainsOwnerAndCursors` ほか 5 件 |
| R17 | Codex の owner 単位の取り込みの規則 | `import_codex.go:16-17,37,44-46`、`codex/group.go:24-25,53-55` | 追記分だけを足す、scan の失敗を無視する | `TestCodexImportKeepsSavedOwnersWhenReadIsIncomplete` ほか 9 件 |
| R18 | Codex の行番号は空行を含む物理行で数える。session_meta より前の message は Ignored にする | `codex/adapter.go:32-34,68-71`、`process.go:27-29` | 空行を飛ばす、前の message を unparsed に数える | 前者は `TestCodexImport_IncrementalPreservesMetadataAndPhysicalLines`。後者は無し |
| R19 | repo の解決の規則（`GIT_*` の除外、`-C` の位置、終端 LF、worktree、cache の寿命、"" を返さない） | `repo_path.go:16-68`、`ingest.go:104-107` | `os.Unsetenv` を使う、`TrimSpace` にする、cache を package 変数にする | `repo_path_test.go` の 7 件、`TestGroupRepoResolutionLifetime`。cwd が `-` で始まる場合と stderr の扱いは無し |
| R20 | source ごとの text block の型の集合を共通化しない | `claudecode/jsonl.go:34`、`codex/jsonl.go:40-42`（ADR 0023） | `ContentBlock` を共通化する | 結果の境界だけ（`TestClaudeImportStoresOnlyConversationText`）。Claude に `input_text` が来た場合は無し |
| R21 | Cursor の `type` は大小文字が完全一致する key でだけ読む | `cursoragent/jsonl.go:34` | struct への Unmarshal で判定する | `TestClassifyLineUsesExactEventTypeKey` |
| R22 | `ProcessJSONL` の骨格（body が無ければ offset を進めない、handler はファイルごと、エラーなら結果を捨てる、未終端の最終行を読み直す） | `process.go:31-32,55-80,112-131` | meta だけで offset を進める、handler を使い回す | `process_test.go` の 3 件ほか。handler を作り直す点は無し |
| R23 | 診断の保持数 5 は固定で、設定にしない | `process.go:19-20` | flag や設定の key にする | 無し（N1） |
| R24 | ingest は SQL に依存しない | `ingest.go:88-90`、ADR 0029:9 | ingest で `database/sql` を import する | `TestPackageDependenciesFollowCmdCoreIngest` |
| R25 | 1 回の import の書き込みは、すべて同じ import 時刻を使う | `import.go:64` | 書き込みごとに `timeNow()` を呼ぶ | 無し |
| R26 | 欠けた親は group の key としてだけ扱い、member にしない | `session_relations.go:8-9` | 欠けた親の行を合成する | `TestShowMissingParentRawOrder` |
| R27 | 通常の import で `custom_title` と `agent_name` を上書きしない | `db_write.go:78-79` | upsert の SET に両列を足す | `TestImport_MetaBeforeBody_AcrossInvocations` ほか |
| R28 | リリース済み DB の fixture（`testdata/revision2.sql`）を今の schema から作り直さない | `db_schema_test.go:10-11` | fixture を再生成して移行テストを無意味にする | 無し |
| R29 | テストの oracle と fixture の識別力（UUID を値で固定する、導出を独立に書く、日をまたぐ会話を入れる） | `codex_import_test.go:128-130`、`journey_contract_test.go:123-124` | fixture を「きれいに」する、oracle を本番の関数に置き換える | 無し |
| R30 | テストの実行環境（process 全体の状態を子プロセスに隔離する、時間待ちで同期しない、本番に hook を置かない） | `db_permissions_test.go:12`、`repo_path_test.go:100-112`、`import_concurrency_test.go:22,120` | `t.Parallel()` を足す、sleep で同期する、本番に hook を足す | 無し |
| R31 | cgo なしで build できる SQLite を使う | ADR 0001:20,22 | `mattn/go-sqlite3` に替える | 無し（`go.mod` の差分が版を切るときの一覧に出るだけ） |
| R32 | 共通の `ingest.ImportTransaction` は source 中立に保ち、source 固有の書き込みはその source の package の interface に置く | ADR 0008:22,28、ADR 0029:9 | `LastCursorBodyNumber` などを共通 interface に足す | 無し |
| R33 | title・agent name は本文と同じ transaction で書く | ADR 0008:23 | title の更新を commit 後の別 tx に移す | 無し |
| R34 | 旧 JSON 設定を探さず、変換しない | ADR 0021:11 | `~/.somniloq/config.json` を見つけて読む・変換する | 無し（TOML が無いときの終了 2 だけを見る） |
| R35 | project alias と日境界を保存値に入れない | ADR 0021:13、ADR 0022:11 | import で alias により `repo_path` を書き換える、timestamp を日境界で直す | 構造だけ（core が alias・日境界の型を持たない） |
| R36 | 検索の `total` と項目は同じ read snapshot から返す | ADR 0022:13 | cmd で total を snapshot の外で数える | core は `TestSearchGroupsSnapshotConsistentWithWriter`。cmd は無し |
| R37 | サブコマンドの集合（`migrate`・`backfill`・`import-codex` を持たない、`config` は `init` だけ） | ADR 0027:9,13、ADR 0021:9、superseded 0005:22・0014:16 | flag の無いサブコマンドを足す | flag を持つものは `cli-flags.golden`。flag の無いものは無し |
| R38 | cmd は SQL を使わない。物理行の処理は共有 runner に置き、source の意味づけは adapter に閉じる | ADR 0029:9,17 | cmd で `database/sql` を使う、adapter が自前で行を分ける | 無し（`codex/group.go:80-100` が自前で行を読む例外になっている） |
| R39 | 書き込み transaction の中で外部プロセス（git）を起動しない | superseded 0003:30 | resolver を handler の中で呼ぶ「共通化」 | 無し。Codex の `--full` が既に破っている |
| R40 | Codex の import で本文を同時に持つのは 1 owner だけにする | superseded 0025:18、0026:18、`codex/group.go:53-56` | index と owner ごとの読み込みを 1 回の走査にまとめる | 無し |
| R41 | goimports の整形と import の並び | ADR 0030:9 | 整形しない、import の組を崩す | `scripts/verify.sh` の `goimports -l` |

---

## 2. 役割ごとの設計案

2.1 節の横断の仕組みと、案 1〜11 からなる。somniloq は mdhop より小さく、package を大きく分ける必要は無い。型と lint で止められるところは止め、残りはテストにする。

各案の「検査」欄の記号:

- 【compiler】: 可視性と型で compile error にするもの。第一の手段とする。
- 【lint】: golangci-lint の検査（横断 E）。
- 【既存】: 今ある検査。
- 【新】: 足す検査。
- 【補助】: `go/types` を使う convention test。抜け道を塞ぐために補う。

### 2.1 横断の仕組み

#### A. 外から見える面の固定と、版を切るときの確認（済み）

v0.16.1 で入った。flag・設定・JSON・TSV・DB の schema・REF の golden（`cmd/somniloq/testdata/*.golden`、`internal/core/testdata/*.golden`）と、`scripts/human-review.sh <前の tag>` である。`docs/release.md` の「版を切るときに同梱する更新」の先頭に、実行の行がある。この設計は A を作り直さず、次の形で使う。

- 面を足したときは、A の golden の差分に出る。golden に載っていない面は、その案で A の golden に足す（案 7 のサブコマンドの集合）。
- **検査の例外**は 1 か所に集めない。まず構造で例外をなくし、残るものは該当箇所に理由だけを付けて置く。lint の抑制は `//nolint:<linter> // <理由>`（横断 E の nolintlint で必須にする）。今の `t.Skip*` 12 か所は、すでに理由の文字列を持つ。
- `human-review.sh` の Exceptions 節に `//nolint` の増減を足す。今は `t.Skip*` だけを出す。Checks 節に `.golangci.yml` と `tools/` を足す。
- **限界**: 緩めた例外は、次の版を切るまで main に残る。1 人での開発なので、版を切るときに見て戻せば足りるとした（mdhop と同じ）。

#### B. コメントの ratchet

- ファイルごとのコメント行数の上限の表を `internal/conventions/testdata/comment-budget.golden` に置く（mdhop と同じ置き場と形。パスと上限をタブ区切り）。`//go:` の指令、`// Code generated` の行、`//nolint` の行は数えない。ほかに例外は無い。新しいファイルの上限は 0。
- 【新】`TestCommentBudget`: 上限を超えたら失敗する。上限を下回ったら、表を下げるよう失敗する。
- 上限の値を増やしていないことは、横断 D の「基準の commit と比べる規則」で確かめる。
- D のコメントを消すときは、1.1 節の分類ごと（D1、D3、D4、テストの D2）に commit を分け、分類の誤りを分類単位で戻せるようにする。
- 失敗文の案: `%s has %d comment lines, budget %d: this repository is removing code comments, so new ones are not accepted. Express the reason as a name, a type, or a check's failure message; put history in the commit body`

#### C. source を読む検査を型付きにし、違反の fixture で効くことを示す

- **置き場**: source を読む検査を `internal/conventions` に集める。今 `cmd/somniloq` と `internal/core` にある `dependency_direction_test.go`、`surface_output_source_test.go` の型検査の部分、`scripts/internal/skipdiff` の判定が対象になる。
- **型付きにする**: 標準の `go/types` と `importer.ForCompiler` で型を付け、名前ではなく型と呼び出し先の object で判定する。依存は増えない。今わかっている抜け道は次の 2 つ。
  - `skipdiff` は `tb.Skip`、`b.Skip`、`s.T().Skip` を拾わない。受け手の型（`testing.TB` を満たすもの）で判定する。
  - JSON・TSV の golden の呼び出し元の検査は、識別子による直接の呼び出しだけを拾う。関数値の代入と selector 経由の呼び出しを拾う。
- **違反の fixture**: 検査ごとに `internal/conventions/testdata/violations/<check>/` を置く。中身は、既知の抜け道を書いた小さな Go の source。検査が fixture で失敗することをテストで確かめる。段の完了条件にする（4.2）。

#### D. 重い検証と、基準の commit と比べる規則

- **TLC を CI に入れる**（利用者の決定）:
  - 先に、`maintain-formal-verification-skill` skill の手順で、モデルを今のコードと照合し直す。基準の commit 7f2c73d から、`internal` と `cmd` を変えた commit が 18 個ある。照合が済んだら、skill の基準の commit を更新する。
  - 【新】`scripts/verify-formal.sh` を置く。基準の commit から HEAD までに変わったファイル（`git diff --name-only`）が対象の path に当たるときだけ、`specs/import-concurrency/check.sh` を走らせる。当たらなければ、走らせなかったことを 1 行出して exit 0 で終わる。対象の path の表は script に置く。少なくとも `specs/import-concurrency/`、`internal/core/import*.go`、`internal/core/operation_lock*.go`、`internal/core/db*.go`、`internal/ingest/` を入れる。表は照合のときに、モデルが扱うコードに合わせて決める。
  - CI に job `formal` を足す。Java と、版を固定した `tla2tools.jar` を入れて `scripts/verify-formal.sh` を走らせる。ローカルでも同じ script を走らせる。`scripts/verify.sh` には入れない（Java が要るため）。
  - `docs/verification.md` の「Codex・Claude Code import の…操作 lock」の行は、`scripts/verify-formal.sh` を指すように書き換える。
- **基準の commit と比べる規則**: 横断 B のコメント上限（値を増やさない）、案 9 の `testdata/revision2.sql`（変えない）は、基準の commit と比べる script で確かめ、`scripts/verify.sh` から呼ぶ。`scripts/verify-formal.sh` も同じ基準を使う。
  - 基準は環境変数で受け取る。CI は `fetch-depth: 0` にし、push では `github.event.before`（全部 0 のときは `git merge-base HEAD origin/main`）、pull request では base の commit を使う。ローカルで基準が無いときは、環境変数を指定するよう求めて失敗する（mdhop の 4.4 の 5 と同じ）。基準が取れなければ skip せず失敗にする。
- **失敗文の案**: `formal model not checked: files covered by specs/import-concurrency changed since %s (%s). Run scripts/verify-formal.sh with Java and TLC 2.19; the model checks that a stale read never overwrites newer bodies and that --full racing an incremental import never reports unchanged with missing bodies`

#### E. golangci-lint を入れる（利用者の決定）

- **入れ方**: mdhop と同じく、`tools/go.mod` で版を固定し、製品の依存の版を変えない。`scripts/verify.sh` に `lint` の段として足す。CI も同じ script を呼ぶ。設定は `.golangci.yml` 1 つに置く。
- **ADR 0030**: 「linter は追加しない」が今の判断と合わなくなる。この段で ADR 0030 を消す。superseded の ADR は消すと決めたので、superseded を挟まない。goimports の gate は `scripts/verify.sh` と `docs/enforced-rules.md` が持つので、失う内容は無い。`docs/enforced-rules.md:25` の `（ADR 0030）` も同じ段で消す。
- **有効にする linter と、置き換えるもの**:

| linter | 使いどころ | 置き換える・補うもの |
| --- | --- | --- |
| depguard | package ごとに import してよいものを決め、理由の文を付ける | `dependency_direction_test.go`（cmd → ingest、ingest → SQL）、R38（cmd → `database/sql`） |
| forbidigo | 使ってはいけない関数を禁じ、代わりを示す | ingest のファイル書き込み、adapter の自前の行読み（R38）、`os.Remove` を lock の path に使うこと（R13） |
| nolintlint | `//nolint` に linter 名と理由を求める | 横断 A の例外の置き方 |
| staticcheck | 一般的な不具合の検出 | 全体 |

- **抑制**: 抑制は該当箇所に `//nolint:<linter> // <理由>` の形で置く。横断 B の上限では `//nolint` の行を数えない。
- **未確認**: somniloq では、どの linter もまだ試していない。各設定で上の検査を本当に置き換えられるかは、導入時に違反の fixture で確かめる。

### 案 1. 依存の向きと書き込みの置き場を lint にする

- **設計**: depguard で、cmd は `internal/ingest/...`・`database/sql`・`modernc.org/sqlite` を import しない（テストを除く）。ingest は `database/sql`・`modernc.org/sqlite`・`internal/core` を import しない。forbidigo で、ingest の本番コードの `os.WriteFile`・`os.Create*`・`os.OpenFile`・`os.Remove*`・`os.Rename`・`os.Mkdir*`・`os.Link` を禁じる。今の本番のファイル書き込みは 12 か所で、すべて cmd と core にある。
- **検査**: 【lint】depguard と forbidigo の規則。【既存】`TestPackageDependenciesFollowCmdCoreIngest` は lint に移したら消す（同じ規則を 2 か所に置かない）。
- **失敗文の案**:
  - `cmd must not import internal/ingest: cmd parses flags and formats output; core owns import and passes ingest results to SQLite. Call a core API`
  - `internal/ingest must not import database/sql: adapters read logs and return records; core owns every SQLite write and transaction`
- **手間**: S。**解く役割**: R24、R38 の cmd の部分。

### 案 2. DB の入口を読み取り・snapshot・書き込みの型に分ける

- **設計**:
  - `OpenDBRead` は読み取りの型（例 `*ReadDB`）を返す。読み取りの型は `ReadSnapshot` だけを持ち、`Begin` と書き込みの method を持たない。
  - 検索・一覧・本文の取得の method は、`ReadSnapshot` の callback だけが受け取る型（例 `*Snapshot`）に置く。cmd は snapshot の外で読めなくなる。
  - `OpenDB`・`OpenDBForImport` は書き込みの型を返す。
  - 本番で `*DB` に対して呼ばれていない書き込みの method（`UpsertSession`、`InsertMessage`、`UpsertImportState`、`DeleteInputs`、`GetMessages`）は、テスト専用（`export_test.go`）に移すか消す。移す前に、道具（`deadcode`）で本番から呼ばれていないことを確かめる。
- **検査**: 【compiler】読み取りで書けない。snapshot の外で検索できない。【既存】`TestSearchGroupsSnapshotConsistentWithWriter`、`TestOpenDBRead_MissingDoesNotCreate`、`TestWriteTransactionRetainsMemoryAndForeignKeys`。
- **手間**: M。cmd の `search.go`・`search_detail.go`・`show.go`・`projects.go` と、core の読み取りの method。テストの `*DB` の使い方（UpsertSession 68 か所、InsertMessage 34 か所、GetMessages 45 か所）は helper に寄せる。
- **解く役割**: R14、R36、R12 の一部。

### 案 3. 操作 lock を型で求める

- **設計**: `LockOperation` は unexported の field を持つ `*OperationLock` を返す。import のための DB を開く関数と `Import` は、`*OperationLock` を引数に取る。lock を取る前に DB を開く道が無くなる。lock ファイルを消す操作は `OperationLock` に持たせない。
- **検査**: 【compiler】lock なしで import の DB を開けない。【lint】forbidigo で、core の本番コードの `os.Remove` を、許した関数の外で禁じる（未確認。forbidigo で関数単位に絞れなければ【補助】にする）。【新】import の後に lock ファイルが同じ inode で残っていることを見るテスト。【既存】`TestImportOperationLockBeforeOpenAcrossProcesses`、`TestOperationLockSharesCanonicalAliases`。
- **失敗文の案**: `operation lock file %s was removed after import: a second process that opened the old path would lock a different inode and run concurrently`
- **手間**: S〜M。**解く役割**: R13。

### 案 4. import の段階を型にし、書き込み transaction の中で外部プロセスを起動しない

- **設計**:
  - repo の解決（git）は、`Begin` の前に作る snapshot の型を組み立てる段だけで行う。`ImportTransaction` や書き込みの tx を受け取る関数の signature に、resolver を渡せないようにする。
  - Codex の `--full` を直す。`BuildGroups` を `Begin` の前に呼び、git の解決を済ませてから tx を開く（`internal/core/import_codex.go:243-257`）。
  - Codex の `BuildGroups` は、1 owner の paths を表す型だけを受け取る。全 owner の paths を一度に渡せないようにする（R40）。
  - import 時刻は `Import` の入口で 1 回だけ決め、書き込みの型が持つ。書き込みの関数は時刻を引数に取らない（R25）。`timeNow` の差し替えはテストの側だけにする。
  - title・agent name の更新は、本文と同じ書き込みの型の method だけにする（R33）。
- **検査**:
  - 【compiler】tx を持つ関数は resolver を受け取れない。全 owner の paths を `BuildGroups` に渡せない。
  - 【新】resolver の callback の中で、同じ DB file を別の handle で開き、`busy_timeout=0` で `BEGIN IMMEDIATE` が成功することを見る。Claude と Codex の、差分と `--full` の 4 経路を表で回す。今の HEAD では Codex の `--full` の行で失敗することを確かめてから直す。
  - 【新】1 回の import で書いた行の `imported_at` がすべて同じであることを見るテスト。
  - 【新】本文の insert を trigger で失敗させ、title も変わっていないことを見るテスト（`TestCodexGroupStorageFailureRollsBackAllCursors` と同じ作り）。
  - 【既存】`TestGroupRepoResolutionLifetime`、TLC のモデル（横断 D）。
- **失敗文の案**: `%s: repo resolver ran while a write transaction was open (BEGIN IMMEDIATE on a second handle returned SQLITE_BUSY): resolve repositories before db.Begin so git never runs while readers wait on the write lock`
- **手間**: M。core の import の 4 ファイルと codex の adapter。横断 D の TLC を先に入れ、この案の前後でモデルを走らせる。
- **解く役割**: R39、R40、R25、R33、R19 の cache の寿命。

### 案 5. source の性質を表にする

- **設計**: source ごとに違う性質（identity の要素の数、親子関係の持ち方、cycle を許すか、本文の要約に含めるか、拡張 interface の有無）を、`internal/ingest` の 1 つの表に置き、method で出す。
  - 今の `==` の比較 5 か所、`importTx` の `allowCyclicParents` の literal、SQL の文字列の `IN ('codex', 'claude_code')` を、表から導く形に置き換える。
  - `Source` を作るのは `ParseCLIName` と、DB から読む値の検証だけにする。`core.ImportSource` も constructor だけで作る。
  - `Source` を比較できない struct にするかは 4.4 の 1。
- **検査**: 【compiler】（struct にする場合）`==`、`switch`、map の key。【新】`TestSourceTraitsGolden`（表を 1 行 1 項目で書き出し、横断 A の golden の形で比べる）。【既存】`TestEverySourceIsAcceptedByEveryCommand`、`TestSchemaAcceptsEverySource`。
- **失敗文の案**: `source trait for codex changed (allowCyclicParents): Codex rollouts can name each other as parents, so cycles keep both bodies instead of dropping one; Claude Code and Cursor Agent parents come from explicit evidence and never cycle`
- **手間**: M。`Source` は ingest・core・cmd・DB の列・TOML にまたがる。struct にするなら `Scan`・`Value`・TOML の decode が要る。
- **解く役割**: R32 の一部、ADR 0029 の source ごとの証拠の分担。

### 案 6. 共有 runner と adapter の分担を検査にする

- **設計**:
  - 【新】`ingest.ImportTransaction` の method の集合を golden にする（`go/types` で書き出す）。source 固有の書き込みは、その source の package の interface が `ingest.ImportTransaction` を埋め込んで足す（今の `cursoragent.ImportTransaction` の形）。
  - adapter の package（`internal/ingest/{claudecode,codex,cursoragent}`）の本番コードで、`bufio.NewReader`・`bufio.NewScanner` を forbidigo で禁じる。`codex/group.go:80-100` の `readImportOwner` は `ingest.ForEachLine` に寄せる。寄せられなければ、該当箇所に理由だけを付けた `//nolint` にする。
  - Claude の record に `input_text`・`output_text` の block を足し、本文にならないことを見る（R20）。
  - session_meta より前の Codex の message が Ignored に数えられることを見る（R18）。
- **検査**: 【lint】forbidigo。【新】`TestImportTransactionMethodsGolden`、上の 2 つのテスト。【既存】`process_test.go` の `ProcessJSONL` のテスト、`TestClassifyLineUsesExactEventTypeKey`。
- **失敗文の案**: `ingest.ImportTransaction gained %s: the shared transaction is source-neutral; add source-specific writes to an interface in that source's package that embeds ingest.ImportTransaction (see cursoragent.ImportTransaction)`
- **手間**: S〜M。**解く役割**: R18、R20、R21、R22、R32、R38 の runner の部分。

### 案 7. CLI の面と設定の規則をテストにする

- **設計**:
  - 【新】サブコマンドの集合を横断 A の golden に足す。`cli-flags.golden` に flag の無いコマンドも 1 行で出すか、別の golden にする。`config` の下位コマンドも含める（R37）。dispatch の表（`cmd/somniloq/main.go:116-122`、`configCommandFlagSets`）から書き出す。
  - 【新】`~/.somniloq/config.json` を置いた home で、終了 2・stdout が空・JSON が変わらない・TOML が作られないことを見る（R34）。
  - 【新】`projectAliases` と `dayBoundary` を持つ設定で `import` し、`sessions.repo_path` と timestamp が元ログの値のままであることを見る（R35）。
  - 【新】`<`・`>`・`&` を含む本文を JSON で出し、byte 列で比べる（R07）。
  - 【新】`~` を含む出力先の名前で `config init` を走らせる（R02）。
- **失敗文の案**:
  - `subcommands differ from cmd/somniloq/testdata/commands.golden (+backfill): commands are somniloq's external surface. Run go test -update only if the task asks for this change; golden changes are reviewed with the user at the next release`
  - `import stored repo_path %q for %s, want the raw log value %q: project aliases are applied when searching, so changing the alias config must not change saved values`
- **手間**: S〜M。**解く役割**: R02、R07、R34、R35、R37。

### 案 8. cgo なしの build と依存の整理を gate にする

- **設計**: `scripts/verify.sh` の build を `CGO_ENABLED=0 go build` にし、`go mod tidy -diff` を足す（どちらも今 exit 0）。直接依存は `go.mod` を正本とし、許可リストは置かない。直接依存の増減は、版を切るときの一覧（横断 A）で見る。
- **失敗文の案**: `CGO_ENABLED=0 go build failed: somniloq ships one cgo-free binary for go install; replace the dependency that needs cgo with a pure-Go one (the database uses modernc.org/sqlite)`
- **手間**: S。**解く役割**: R31。

### 案 9. テストの性質を検査で守る

- **設計**:
  - `internal/core/testdata/revision2.sql` は、横断 D の「基準の commit と比べる規則」で、変わったら失敗させる（R28）。
  - 【補助】`t.Parallel` を、process 全体の状態（umask、環境変数、`time.Local`、`timeNow`）を変えるテストのある package で禁じる。今は 0 件である（R30）。
  - 【補助】テスト用の差し替え変数（`timeNow` など）への代入を `_test.go` に限る（R30）。
  - oracle と fixture の識別力（R29）は、検査にできる部分だけを入れる。UUID を件数でなく値で比べる箇所は、今のテストの期待値が持つ。残りは N4 とする。
- **検査**: 【補助】上の 2 つ。【新】fixture の不変の検査（横断 D）。【既存】`TestOpenDB_OpensReleasedRevision2Database`。
- **失敗文の案**: `%s changed since %s: revision2.sql is a database written by a released binary; regenerating it from the current schema makes the migration test compare the schema with itself. Add a new fixture for a new revision instead`
- **手間**: S〜M。**解く役割**: R28、R29 の一部、R30。

### 案 10. 文書の参照を整え、ADR を引く道を塞ぐ

- **設計**:
  - **参照の検査**: 【新】`ADR \d{4}` と `decisions/` の文字列を、`AGENTS.md`・`README*.md`・`docs/`・`.agents/skills`・Go のファイル（コメントと文字列）で拒否する。移行の間は superseded への参照だけを拒否する。今失敗するのは、ADR 0023 を引く Go のコメント 2 か所だけである。`CHANGELOG*.md` は過去の版の記録なので対象にしない。
  - **superseded を消す前に検査にするもの**: 退けた案のうち、ほかのどこでも止まっていない 3 件（R37、R39、R40）と、current の ADR にしか否定が無い項目（`backfill`・`migrate`・`import-codex` を作らない＝R37、runner と adapter の分担＝R38）。R39・R40 は案 4、R37 は案 7、R38 は案 1 と案 6 で入れる。
  - **ADR 0008**: 今のコードと合っていない。R32 の検査（案 6 の method の集合の golden）を入れた段で消す。ADR 0029:9 の後半も同じ段で直す。
  - **ADR を指すほかの箇所**: `internal/core/dependency_direction_test.go:48` の失敗文の `(decisions/0029)`、`cmd/somniloq/jsonout.go:23` と `internal/core/db_sessions_projects.go:174` のコメント（ADR 0022）は、着手順 1 で処理する。
  - **最後まで残すもの**: `AGENTS.md:10,16,17`、`docs/development.md:3`、`docs/information-management.md` の ADR の記述は、`decisions/` を消すときに一緒に直す。
- **検査**: 【新】`TestNoReferencesToSupersededDecisions` → 最後に `TestNoReferencesToDecisions`。
- **失敗文の案**: `%s:%d mentions ADR 0023, which is superseded and describes old behavior; reference the test or check that holds the current rule`
- **手間**: S。**解く役割**: 全体の完了条件。

### 案 11. テストが欠けている局所の規則を埋め、R のコメントを消す

1.2 節で「止めている検査」が「無し」か「一部」の役割のうち、ほかの案で扱わないものを、振る舞いのテストか名前に移す。テストが既にある役割は、テスト名が規則を言い表していることを確かめてからコメントを消す。

| 役割 | 移し先 |
| --- | --- |
| R13 の lock ファイル | 案 3 のテスト |
| R15 の `WriteTo` を隠す・raw bytes を早く捨てる・診断の遅延生成 | 割り当て回数の比（`testing.AllocsPerRun`）で固定できるかを測る。比が安定しなければ N3 とし、名前のある helper にする |
| R19 の cwd が `-` で始まる場合・stderr を捨てる点 | `repo_path_test.go` に行を足す |
| R22 の handler をファイルごとに作る点 | 2 つのファイルで handler の状態が持ち越されないことを見るテスト |
| R11 の時刻列の区別 | `timestampColumn` を unexported の field を持つ struct にし、untyped の定数を渡せなくする |
| R23 | N1（設定にしないことは面の golden で版を切るときに見る） |

- **手間**: S〜M。**解く役割**: R11、R15、R19、R22、R23。

---

## 3. どうしても検査にできないもの

| # | 内容 | 理由 | 残す形と置き場 |
| --- | --- | --- | --- |
| N1 | 製品の境界・非目標（一般的な保存値の補正をしない、診断の保持数を設定にしない、alias の管理コマンドを足さない） | 「足さない」は、足したときの形を前もって列挙できない | 文では残さない。足すと面が変わり、flag・設定・JSON・TSV・schema・サブコマンドの golden と `go.mod` の差分に出る。版を切るときに利用者が見る（横断 A）。面に出ない変更は止めない |
| N2 | 外部の挙動が正本のもの（Claude Code・Codex・Cursor Agent の JSONL の形、SQLite の lock と journal） | 正しさの基準がリポジトリの外にある | `docs/jsonl-format.md` と `cache/` の観測、テストの fixture と名前。この設計では動かさない |
| N3 | 性能の時間とメモリの保持（R15 の一部） | マシンと GC で揺れる | 測定の数値と条件は commit 本文。割り当て回数で固定できる部分は案 11 |
| N4 | 判断を含む面の固定と検査の例外の正当性、fixture の識別力（R29 の残り） | 変更は検出できるが、正当かは人が判断する | 版を切るときに `scripts/human-review.sh` の一覧で利用者が判断する（横断 A）。理由は例外の該当箇所に置く |

`docs/requirements.md`・`docs/cli-contract.md`・`docs/jsonl-format.md` は、この設計の対象の外である。消す ADR の文がこれらと同じ内容なら、ADR の側を消すだけにする。

---

## 4. 全体の見立て

### 4.1 着手の順番

| 順 | 内容 | 理由 | 消せるようになるもの |
| --- | --- | --- | --- |
| 0 | 横断 E（golangci-lint）、横断 C（型付きの検査と違反の fixture）、横断 B（ratchet）。同時に D のコメントを分類ごとの commit で消す | この後の検査の土台になる。ratchet を置くので、消した後に戻らない | ADR 0030、D のコメント約 204 行 |
| 1 | 案 1、案 8、案 10 の参照の検査、案 7 のサブコマンドの golden | 安い。古い ADR を開く道を塞ぎ、superseded を消す前提を揃える | superseded の ADR 23 件、ADR 0001 |
| 2 | 横断 D（モデルの照合、`scripts/verify-formal.sh`、CI の job、基準の commit と比べる script） | 案 3・4 は import の並行処理を変えるので、先に TLC を gate にする | — |
| 3 | 案 3 と案 4（lock の型、import の段階、`--full` の修正） | 案 2 より先に書き手の形を決める | R13・R19・R25・R33・R39・R40 のコメント |
| 4 | 案 2（DB の型） | 書き手が決まった後に読み取りの型を分ける | ADR 0022 の snapshot の部分 |
| 5 | 案 5 と案 6 | source の表と runner の分担 | ADR 0008、ADR 0029 |
| 6 | 案 7 の残り、案 9、案 11 | 互いに独立 | ADR 0021、ADR 0022、ADR 0027 |
| 7 | ratchet をすべて 0 にし、`decisions/` を消し、`docs/information-management.md` と `AGENTS.md` を改める | 対応表がすべて埋まった後 | 残りの ADR とコメントすべて |

### 4.2 段の完了条件

1. **ADR の文の対応表**: 消す ADR の文を 1 つずつ、「固定するテスト・検査の名前」「requirements・cli-contract・jsonl-format の行」「消してよい理由」のどれかに対応づける。表は commit 本文に置く。
2. **違反の fixture**: その段で足した検査ごとに、横断 C の fixture で検査が失敗することを確かめる。
3. **実際のミスで失敗すること**: 過去に実際に起きた違反がある検査は、その commit（または今の HEAD の違反、例 案 4 の Codex `--full`）で失敗し、直した後に通ることを示す。過去の commit は使い捨ての worktree で確かめる。
4. **重い検証**: その段で変えたファイルが横断 D の対象の path に当たるなら、`scripts/verify-formal.sh` が通る。
5. **ratchet**: その段で触ったファイルの上限が、消した R のコメントの分だけ下がっている。
6. **規則表**: 足した検査を `docs/enforced-rules.md` に足し、置き換えた検査の行を直す。

### 4.3 `docs/information-management.md` の改訂の方向

「理由は実体の隣に」（原則 3）を、違反した瞬間に出る失敗文で満たす。

| 今の置き場 | 新しい置き場 |
| --- | --- |
| current の ADR（どう作ると決めたか、なぜか） | 型と package の境界（決定そのもの）、lint と検査の失敗文（何がダメか・なぜか・代わりに何を使うか）、例外の該当箇所に置く理由、commit の本文（比べた案・測定・経緯）。非目標は外から見える面の固定（横断 A） |
| superseded の ADR | git の履歴だけ |
| コードコメント（Why not） | 名前・型・可視性、失敗文、helper の名前 |
| テスト（What） | 変えない |
| `docs/enforced-rules.md` | 表を保つ。ADR の注記は着手順 1 で消す。compiler で止める規則も「強制しているもの: 型」として行に入れる |

改訂で消す文は、ADR とコードコメントの行、ADR の段落、時制の表の superseded の ADR である。足す文は 2 つ。

- 「外から見える面は、各パッケージの `testdata/*.golden` で固定する。検査の例外は、該当箇所に理由だけを付けて置く。面・検査・例外の変更は、版を切るときに `scripts/human-review.sh` の一覧で利用者と確認する」
- 「コードコメントは置かない（`//go:` の指令、生成コードの印、理由付きの `//nolint` を除く）」

### 4.4 利用者が決めること

| # | 問い | 選択肢 | 推奨 |
| --- | --- | --- | --- |
| 1 | `Source` を比較できない struct にするか（案 5） | (a) struct にする。`==`・`switch`・map の key が compile error になる。`Scan`・`Value`・TOML の decode が要る。(b) `type Source string` のまま性質の表を置き、比較は【補助】で拒否する | (a)。比較は今 5 か所と少なく、mdhop の LinkType と同じく compiler で止める。着手時に (b) と手間を比べてから決める |
| 2 | 案 2 で、テストだけが使う `*DB` の書き込みの method をどうするか | (a) `export_test.go` に移す。(b) 消し、テストは import の公開 API か helper で行を作る | (a)。テストの書き換え（150 か所近く）を避ける |

### 4.5 残る危険

- 面の固定と検査の例外の変更が正当かは、機械で判断できない（N4）。利用者が見るのは版を切るときだけで、それまで緩めた例外は main に残る。
- TLC の対象の path の表は手で保つ。モデルが扱うコードが表の外に移ると、TLC が回らないまま通る。照合のたびに表を見直す。
- R15 の性能の工夫は、割り当て回数で固定できなければ検査が無いまま残る（N3）。
