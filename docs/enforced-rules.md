# 規則と強制手段

規則を足す・直すときにこの表を更新する。強制手段が何も無い規則がまた破られたら、より上の段（構造、型、検査、テスト）で直す。

| 規則 | 強制手段 |
|---|---|
| 完了前と CI の共通 gate に基準 commit を渡す | `scripts/verify.sh`、`scripts/verification-base.sh`、`.github/workflows/ci.yml` |
| schema を変えるときは revision を上げ、配布済み DB からの移行を足す | `internal/core/db_schema_test.go` の `TestOpenDB_OpensReleasedRevision2Database` |
| 配布済みの revision 2 DB の fixture を変更しない | `scripts/verify-baseline.sh` と `TestVerificationBaseline` の違反 fixture |
| プロセス全体の状態を変えるテストと `testing.T.Parallel` を同じテスト実行単位に置かない。テスト用の差し替え変数への代入は `_test.go` に置く | `TestTestIsolation` と `test-parallel`・`test-replacement` の違反 fixture |
| `specs/import-concurrency/` にローカルの未コミットの変更か CI の基準 commit からの変更がある場合、または Git で判定できない場合は、古い読み取り結果による上書きや、本文が欠けたままの全件スキップをモデルで検査する | `scripts/verify-formal.sh`、`.github/workflows/ci.yml`、`specs/import-concurrency/check.sh` |
| import は正規化した DB の操作 lock を DB を開く前に取得し、結果と診断の出力が終わるまで保持する。解放後も lock ファイルを残す | 型（`OperationLock.OpenImportDB` が返す `ImportDB`）、`TestImportDBRequiresActiveOperationLock`、`TestImportOperationLockBeforeOpenAcrossProcesses`、`TestOperationLockSharesCanonicalAliases` |
| 読み取り専用 DB は書き込めない。検索・一覧と関連する関係解決、件数、本文取得は同じ読み取り transaction を使う | 型（`ReadDB` と `Snapshot` の method set）、`TestSearchGroupsSnapshotConsistentWithWriter`、`TestResolveSessionREFReadFailure` |
| 検索の total とページは同じ読み取り結果から求め、詳細の出現箇所の照合と出力は transaction を閉じた後に行う | `searchCmd` の `paginate`、`searchDetailCmd` の `OccurrenceSearch.Match`、`TestSearchListPages`、`TestSearchDetailFixture`、`TestOccurrenceSearchKeepsReadBodiesAndDescendantsAfterImport` |
| Cursor Agent の取り込み位置は保存と同じ書き込み snapshot で照合する | `TestImportConcurrentDeletion` |
| 同じ import の書き込みは一度だけ取得した取り込み時刻を使う。Claude Code の title と agent name は本文と同じ transaction で保存する | 型（`importWriter` と `importTx`）、`TestImportUsesSingleTimestamp`、`TestClaudeBodyFailureRollsBackTitleAndAgentName` |
| Claude Code と Codex の repository 解決と cache は一回の準備に閉じ、書き込み transaction の外で使う | 型（`writeClaudeSnapshot`、`writeCodexOwner`、`replaceCodexInput` の引数）、`TestImportResolvesRepositoryBeforeWrite`、`TestBuildSnapshotsReusesRepositoryPerCWDWithinPass`、`TestGroupRepoResolutionLifetime` |
| Codex の本文は一度に一つの owner 分を読み込む。全件取り込みでは、準備した rollout の範囲を照合し、対象入力の履歴を一つの transaction で置き換える | 型（`OwnerPaths` と `PreparedOwner`）、`TestCodexFullReplayKeepsInputAtomic`、`TestCodexGroupStorageFailureRollsBackAllCursors` |
| CLI のフラグ名、値の有無、既定値を FlagSet から生成する | `cmd/somniloq/testdata/cli-flags.golden` と `TestCLIFlagsGolden` |
| CLI のコマンド集合を dispatch と `config` の下位コマンドの登録から生成する | `cmd/somniloq/testdata/commands.golden` と `TestCLICommandsGolden` |
| TOML の key と型、既定の `config init` の出力先とファイル内容を記録する | `cmd/somniloq/testdata/config.golden` と `TestConfigGolden` |
| `config init` の一時ファイルは設定先・DB 先を占有せず、設定ファイルだけを公開する | `TestConfigStagingPatternCannotNameConfigOrDatabase`、`TestConfigInitPublishesOnlyConfigWithTildeInName` |
| 通常コマンドは HOME の旧 JSON 設定を使わず、変換しない | `TestDefaultCommandsIgnoreLegacyJSONConfig` |
| JSON の field 名と型、null 可否を記録し、出力元を登録する | `cmd/somniloq/testdata/json-output.golden`、`TestJSONOutputGolden`、`internal/conventions/output_test.go` の writer 違反 fixture |
| project alias と日境界は import の保存値に反映させない。本人原文の JSON は `<`、`>`、`&` を HTML escape しない | `TestConfiguredImportKeepsRawValuesInStorageAndJSON` |
| TSV のヘッダーの列順を記録し、出力元を登録する | `cmd/somniloq/testdata/tsv-output.golden`、`TestTSVOutputGolden`、`internal/conventions/output_test.go` の writer 違反 fixture |
| 新規 DB の `user_version` と schema を記録する | `internal/core/testdata/db-schema.golden` と `TestDBSchemaGolden` |
| 全 source の REF 形式を `IdentityREF` の出力で固定する | `internal/core/testdata/ref-format.golden` と `TestREFFormatGolden` |
| 値を取るフラグは空値を「指定なし」として扱わず拒否する | `cmd/somniloq/empty_flag_value_test.go` |
| Codex は有効な `session_meta` の前の message を本文にも診断件数にも含めず、空行を含めた物理行で本文を識別する | `TestCodexImport_IncrementalPreservesMetadataAndPhysicalLines` |
| Cursor Agent は同じ adapter で複数ファイルを処理しても、本人・発言番号・物理行をファイル間で持ち越さない | `TestProcessFileKeepsSessionAndMessageNumbersPerFile` |
| 保持上限を超える行の診断を組み立てない | `TestSnapshotFailuresAllocateOnlyForRetainedDiagnostics` |
| Codex は `message`（user / assistant）を本文に保存し、Claude Code は会話の `text` block を保存する | `TestCodexImportStoresOnlyUserAndAssistantMessages`、`TestClaudeImportStoresOnlyConversationText` |
| 設定ファイルの読み取り失敗は終了 1、設定の誤りと欠落は終了 2 | `cmd/somniloq/config_toml_test.go` の `TestConfigReadFailureExitsOneAndInvalidConfigExitsTwo` |
| source の CLI 名と内部名は `ingest.Sources` と `CLIName` / `ParseCLIName` から導き、一覧を手で写さない。source を足すと設定、import、search、help、`config init`、schema がそれを受け付ける | `cmd/somniloq/source_names_test.go`、`internal/core/db_schema_test.go` の `TestSchemaAcceptsEverySource` |
| source の性質は ingest の順序付きの表から導く。本番では Source と定数を比較せず、Source と ImportSource は検証済みの parser で解釈する | `internal/ingest/testdata/source-traits.golden`、`TestSourceTraitsGolden`、`TestSourceTraitsUse` と違反 fixture |
| 依存は cmd → core → ingest。本番の cmd は ingest や SQL を直接使わず、ingest はテストも含め core や SQL に依存しない | `.golangci.yml` の depguard と `TestDependencyViolations` |
| ingest の本番コードはログを読み、ファイルの書き込みは cmd または core に置く | `.golangci.yml` の型情報を使う forbidigo と `TestDependencyViolations` |
| Claude Code・Codex・Cursor Agent の本番 adapter は共有 ingest で物理行を読む | `.golangci.yml` の型情報を使う forbidigo と `TestDependencyViolations` |
| 共通の `ingest.ImportTransaction` の method 集合を固定し、source 固有の操作はその source の package の拡張 interface に置く | `internal/conventions/testdata/import-transaction-methods.golden`、`TestImportTransactionMethodsGolden` と違反 fixture |
| 製品 module の依存情報を import と揃え、cgo 無効で CLI をビルドする | `scripts/verify.sh` の `go mod tidy -diff` と `CGO_ENABLED=0 go build` |
| `AGENTS.md`、ルートの `README*.md`、`docs/`、`.agents/skills/`、Go のコメント・文字列から過去の設計判断を参照しない | `internal/conventions/adr_test.go` の `TestNoReferencesToDecisions` と `TestDecisionReferenceViolationFixtures` |
| `search`・`show` の TSV の各列は、同じ名前の JSON field と同じ値を持つ | `cmd/somniloq/tsv_json_parity_test.go` |
| project の絞り込みは文字列をそのまま含むかで判定し、`%`・`_`・`\` を LIKE の記号として扱わない | `internal/core/db_sessions_projects_test.go` の `TestListSessions_ProjectFilter_LiteralMetacharacters` |
| 時刻条件の SQL 列は内部の型で表し、session metadata と発言時刻を区別する。選択した metadata 列を scanner と揃える | 型（`timestampColumn`）、`TestTimeFilters_CompareVariableFractionalSecondsAsInstants`、`TestSessionRowQueryPaths_ReturnAllFields` |
| repository 解決で先頭がハイフンの相対 cwd を扱い、Git の stderr を CLI に漏らさない | `TestResolveRepoPath_HyphenPrefixedRelativeCWD`、`TestResolveRepoPath_DoesNotForwardGitStderr` |
| day boundary は時 00〜23・分 00〜59 だけを受け付ける | `cmd/somniloq/search_test.go`、`cmd/somniloq/show_filters_test.go` の拒否の表 |
| `search --input` の相対 path は設定ファイルの directory を基準にする | `cmd/somniloq/search_test.go` の `TestSearchInputPathIsRelativeToConfigDirectory` |
| `import`・`show`・`search`・`projects` の各フラグは help、README.md、README.ja.md のすべてに載せる | `cmd/somniloq/flag_docs_test.go` |
| Go ファイルは既定設定の goimports の整形と import の並びにする | `scripts/verify.sh` の `goimports -l` |
| Go コードを固定版の staticcheck で検査する | `scripts/verify.sh` の `lint`、`.golangci.yml`、`internal/conventions/lint_test.go` の違反 fixture |
| lint の抑制は該当箇所に `//nolint:<linter> // <理由>` の形で置く | `.golangci.yml` の nolintlint と `internal/conventions/lint_test.go` の `TestNolintDirectiveFormat` |
| Go ソースのコメント行数はファイルごとの上限と一致させ、削減時は上限も下げる。上限は基準 commit から増やさない。表にないファイルの上限は 0 | `internal/conventions/testdata/comment-budget.golden`、`TestCommentBudget`、`scripts/verify-baseline.sh` と `TestVerificationBaseline` の違反 fixture |
| テストの skip と lint 抑制の増減を版のレビューに出す | `scripts/human-review.sh` の Exceptions、`internal/conventions/exceptions.go` の型付き skip 判定、`scripts/human_review_test.go` の違反 fixture |
