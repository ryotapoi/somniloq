# 規則と強制手段

規則を足す・直すときにこの表を更新する。強制手段が何も無い規則がまた破られたら、より上の段（構造、型、検査、テスト）で直す。

| 規則 | 強制手段 |
|---|---|
| 完了前と CI で同じ共通 gate を通す | `scripts/verify.sh`。CI は同じ script だけを実行する |
| schema を変えるときは revision を上げ、配布済み DB からの移行を足す | `internal/core/db_schema_test.go` の `TestOpenDB_OpensReleasedRevision2Database` |
| CLI のフラグ名、値の有無、既定値を FlagSet から生成する | `cmd/somniloq/testdata/cli-flags.golden` と `TestCLIFlagsGolden` |
| TOML の key と型、既定の `config init` の出力先とファイル内容を記録する | `cmd/somniloq/testdata/config.golden` と `TestConfigGolden` |
| JSON の field 名と型、null 可否を記録し、出力元を登録する | `cmd/somniloq/testdata/json-output.golden`、`TestJSONOutputGolden`、`internal/conventions/output_test.go` の writer 違反 fixture |
| TSV のヘッダーの列順を記録し、出力元を登録する | `cmd/somniloq/testdata/tsv-output.golden`、`TestTSVOutputGolden`、`internal/conventions/output_test.go` の writer 違反 fixture |
| 新規 DB の `user_version` と schema を記録する | `internal/core/testdata/db-schema.golden` と `TestDBSchemaGolden` |
| 全 source の REF 形式を `IdentityREF` の出力で固定する | `internal/core/testdata/ref-format.golden` と `TestREFFormatGolden` |
| 値を取るフラグは空値を「指定なし」として扱わず拒否する | `cmd/somniloq/empty_flag_value_test.go` |
| 本文に保存するのは Codex の `message`（user / assistant）と Claude Code の会話の text block だけ | `internal/core/import_body_boundary_test.go` |
| 設定ファイルの読み取り失敗は終了 1、設定の誤りと欠落は終了 2 | `cmd/somniloq/config_toml_test.go` の `TestConfigReadFailureExitsOneAndInvalidConfigExitsTwo` |
| source の CLI 名と内部名は `ingest.Sources` と `CLIName` / `ParseCLIName` から導き、一覧を手で写さない。source を足すと設定、import、search、help、`config init`、schema がそれを受け付ける | `cmd/somniloq/source_names_test.go`、`internal/core/db_schema_test.go` の `TestSchemaAcceptsEverySource` |
| 依存は cmd → core → ingest。cmd は ingest を直接使わず、ingest は SQL に依存しない | `internal/conventions/dependency_test.go` の型付き依存検査と違反 fixture |
| `search`・`show` の TSV の各列は、同じ名前の JSON field と同じ値を持つ | `cmd/somniloq/tsv_json_parity_test.go` |
| project の絞り込みは文字列をそのまま含むかで判定し、`%`・`_`・`\` を LIKE の記号として扱わない | `internal/core/db_sessions_projects_test.go` の `TestListSessions_ProjectFilter_LiteralMetacharacters` |
| day boundary は時 00〜23・分 00〜59 だけを受け付ける | `cmd/somniloq/search_test.go`、`cmd/somniloq/show_filters_test.go` の拒否の表 |
| `search --input` の相対 path は設定ファイルの directory を基準にする | `cmd/somniloq/search_test.go` の `TestSearchInputPathIsRelativeToConfigDirectory` |
| `import`・`show`・`search`・`projects` の各フラグは help、README.md、README.ja.md のすべてに載せる | `cmd/somniloq/flag_docs_test.go` |
| Go ファイルは既定設定の goimports の整形と import の並びにする | `scripts/verify.sh` の `goimports -l` |
| Go コードを固定版の staticcheck で検査する | `scripts/verify.sh` の `lint`、`.golangci.yml`、`internal/conventions/lint_test.go` の違反 fixture |
| lint の抑制は該当箇所に `//nolint:<linter> // <理由>` の形で置く | `.golangci.yml` の nolintlint と `internal/conventions/lint_test.go` の `TestNolintDirectiveFormat` |
| Go ソースのコメント行数はファイルごとの上限と一致させ、削減時は上限も下げる。表にないファイルの上限は 0 | `internal/conventions/testdata/comment-budget.golden` と `internal/conventions/comment_budget_test.go` の `TestCommentBudget`、違反 fixture |
| テストの skip と lint 抑制の増減を版のレビューに出す | `scripts/human-review.sh` の Exceptions、`internal/conventions/exceptions.go` の型付き skip 判定、`scripts/human_review_test.go` の違反 fixture |
