# 規則と強制手段

規則を足す・直すときにこの表を更新する。強制手段が何も無い規則がまた破られたら、より上の段（構造、型、検査、テスト）で直す。

| 規則 | 強制手段 |
|---|---|
| 完了前と CI で同じ共通 gate（format、vet、build、通知、全体テスト）を通す | `scripts/verify.sh`。CI は同じ script だけを実行する |
| schema を変えるときは revision を上げ、配布済み DB からの移行を足す | `internal/core/db_schema_test.go` の `TestOpenDB_OpensReleasedRevision2Database`（`testdata/revision2.sql` は配布済みの形で固定） |
| 値を取るフラグは空値を「指定なし」として扱わず拒否する | `cmd/somniloq/empty_flag_value_test.go`（各コマンドの FlagSet から全フラグを導く） |
| 本文に保存するのは Codex の `message`（user / assistant）と Claude Code の会話の text block だけ | `internal/core/import_body_boundary_test.go` |
| 設定ファイルの読み取り失敗は終了 1、設定の誤りと欠落は終了 2 | `cmd/somniloq/config_toml_test.go` の `TestConfigReadFailureExitsOneAndInvalidConfigExitsTwo` |
| source の CLI 名と内部名は `ingest.Sources` と `CLIName` / `ParseCLIName` から導き、一覧を手で写さない | `cmd/somniloq/source_names_test.go`（`ingest.Sources` の全 source を設定・import・search・help に通す） |
| 依存は cmd → core → ingest。cmd は ingest を直接使わず、ingest は core と SQL に依存しない | `internal/core/dependency_direction_test.go` |
| `search`・`show` の TSV の各列は、同じ名前の JSON field と同じ値を持つ | `cmd/somniloq/tsv_json_parity_test.go` |
