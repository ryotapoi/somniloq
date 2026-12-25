# Changelog

English · [日本語](CHANGELOG.ja.md)

## v0.16.6 — 2026-12-26

### Fixed

- One missing saved Codex log made every incremental import parse all Codex logs again. Unchanged logs are now skipped, and saved history from missing logs is still kept. As a result, a conflict between unchanged logs is no longer reported with exit 1 only while an unrelated log is missing.
- Every flag that takes a value now rejects an empty one with exit 2. `config init --output=` used to create a configuration file at the default location.
- Every CLI diagnostic, including unknown commands and flag errors, now escapes control characters and stays on one line.

### Changed

- The READMEs now cover only purpose, setup, and a quick start. See `somniloq <command> --help` for flags and output formats.

## v0.16.5 — 2026-12-17

### Changed

- The released binary behaves as in v0.16.4. This version changes only how the repository is checked and documented: the convention checks run only in the host build and several that no mistake had triggered are removed, the formal verification runs when the model changes, the lint now also forbids more `os` file mutations in ingest, and Cursor configuration files are removed.

## v0.16.4 — 2026-12-13

### Changed

- The released binary behaves as in v0.16.3. This version changes only how the repository is checked and documented: CI gates the CLI surface, config handling, test isolation, and ingest contracts, the Go comment budget is 0 for every file, and the remaining decision records are removed in favor of Git history.

## v0.16.3 — 2026-12-13

### Fixed

- Codex `import --full` resolves repositories before it opens the write transaction. It no longer holds SQLite's write lock while running `git`, so other connections are less likely to fail with `SQLITE_BUSY` during a full import.

### Changed

- The rest of this version changes how the repository is checked and documented, not the released binary's behavior: CI gates the import-concurrency model and compares the comment budget against a baseline commit, source-specific rules are defined in one table, and 5 more superseded decision records are removed. `scripts/verify.sh` now requires `VERIFY_BASE`.

## v0.16.2 — 2026-12-13

### Changed

- The released binary behaves as in v0.16.1. This version changes only how the repository is checked and documented: `scripts/verify.sh` now runs a pinned golangci-lint, source-reading checks use type information, Go comment lines are capped per file, and 21 superseded decision records are removed.

## v0.16.1 — 2026-12-12

### Fixed

- `search --project ""` is rejected like the other flags that require a value. It previously dropped the project filter and searched every project.

### Changed

- The README now documents `projects --short`, `show --tail`, and `search --project` and `--day-boundary`.

## v0.16.0 — 2026-12-09

### Fixed

- `--config` and `config init --output` resolve `..` after symlinks as the filesystem does, and the same applies to input roots and database paths in config files. A path such as `link/../inputs` now refers to the directory the OS opens, so an input keeps the same identity whether its root is written directly or through a symlink.
- Claude Code scans only regular log files and skips symlinks and named pipes within each input root ([README](README.md#commands)). History previously imported only through symlinks survives incremental import and is removed by `import --full`. An `import` no longer hangs on a named pipe named `*.jsonl`.
- `search` compares message timestamps as instants, as `show` does, so time filters no longer misjudge values whose UTC year has five digits, such as `9999-12-31T23:30:00-02:00`. An unknown `--time-mode` is rejected in the core as well as in the CLI.
- `search` looks up candidates by saved input ID instead of reparsing the REF, and conversation relations are resolved per input. Sessions with a noncanonical identity are no longer dropped or merged across inputs when the same identity appears in several inputs.
- A new Codex rollout that contains only malformed lines no longer makes `import` exit 1 and block appends to other rollouts of the same conversation.
- When a Codex rollout that held only metadata disappears, appending to another rollout of the conversation keeps the saved working directory, branch, version, and repository.
- Invalid-pattern errors from `search` and file and parse diagnostics from `import` escape control characters and Unicode line separators, so each diagnostic stays on one line.
- Detailed `search` releases its database snapshot before matching, so a concurrent `import` is less likely to fail with `SQLITE_BUSY` while matches are computed. Detailed search keeps the selected message bodies in memory until matching ends, and list search holds the read lock until matching ends. See the [requirements](docs/requirements.md).

### Changed

- Detailed `search` builds output only for the requested page and writes `--format json` incrementally. The output bytes are unchanged.
- Pattern list `search` matches candidate bodies one row at a time without retaining them, and stops evaluating patterns for a conversation once it qualifies.
- Codex full import stops after the first failed rollout owner and keeps the saved history.
- The [output contract](docs/cli-contract.md#出力) documents that Codex diagnostics for messages without an ordinal are selected from the saved conversation state, so reported lines can repeat across incremental imports.
- Internal cleanup of the Codex import path: normalized messages are returned directly, `session_meta` is decoded once per parse, and unused helpers were removed.

## v0.15.1 — 2026-12-08

### Fixed

- Older versions could save an incorrect direct parent when one Claude Code log contained an Agent/Task call and result with the same ID in different conversations. Incremental import keeps saved parents even after their logs are deleted, so correct the parent by rebuilding the affected input with `import --full` if all original logs are available (a full import drops history for missing logs).
- Codex and Cursor Agent log scans now skip symlinks ([README](README.md#commands)).
- If another log in a Claude Code conversation changes while one is missing, restoring the missing log and running incremental import repairs saved message numbers to match a fresh import once all logs are back. Messages from logs that are still missing keep their saved numbers.
- Blank appends to Claude Code logs leave the conversation's import time unchanged when the saved text and metadata are unchanged.
- Claude Code imports now recognize root logs in projects named `subagents`. A regular import recovers skipped messages and retains any copies an older version saved under the wrong child conversation. To remove those copies, check that all original logs are available and rebuild the affected input with `import --full`.
- Cursor Agent reports conflicting transcript paths for the same session ID within one input, including conflicts with saved paths. Incremental import preserves the conflicting session and continues with others. A conflict during `--full` leaves the entire input unchanged. To repair history mixed by an older import, back up the logs, keep exactly one previously imported transcript for that session in the input, and rebuild the input with `import --full`.
- Cursor Agent rejects transcript session IDs with invalid UTF-8 and skips unrelated directories during discovery.
- Cursor Agent records the transcript size it actually reads. The next import skips an unchanged transcript even if the previous run read lines appended during that run.
- Cursor Agent skips `turn_ended` events. Events saved by older versions remain during incremental import, and new messages are numbered after the last saved message. With all original logs available, rebuild the affected input with `import --full` to remove the old events and renumber messages.
- Codex rollouts without messages to save no longer create empty conversations or import cursors. Older cursors can remain until the rollout is reread. A successful `import --full` rebuilds the input's cursors from current logs. Incremental import reports an unfinished final line and preserves that rollout's saved messages and cursor.
- Codex import shows the earliest line diagnostics by relative rollout path and line number, in both incremental and full imports.
- Message writes rejected by database constraints now report an import error and preserve the affected cursor.
- When the import lock file cannot be opened, `import` exits with code 1.
- `--config` and `config init --output` resolve `..` after symlinks as the filesystem does. `config init` rejects destinations ending in `/`, `.`, or `..` before creating directories, catches database paths that would become the config directory, and publishes only complete config files without overwriting an existing one.
- Read commands use a consistent schema snapshot when opening the database, so a concurrent schema upgrade no longer makes a valid database appear invalid.
- `search`, `show`, and `projects` reject RFC3339 filter arguments with single-digit hours or a comma before fractional seconds. `search` and `projects` reject bounds that resolve outside UTC years 0000–9999, including the next-day boundary of a date-only `--until`. `projects` also rejects explicit empty `--since` and `--until` values.

### Changed

- The import help and [output contract](docs/cli-contract.md#出力) clarify that `imported` counts successfully processed files, including files that required no database writes.
- The [output contract](docs/cli-contract.md#出力) clarifies that group dates use parseable timestamps and are null when none are parseable. Detailed `search` and `show` retain the original message timestamp strings, including invalid ones.
- The [import requirements](docs/requirements.md) clarify that `import --full` can rebuild a Codex conversation from other rollouts even if every message line in one rollout fails to parse. A successful rebuild removes the messages previously saved from the corrupt rollout. Keep a copy of the intact logs if that history is needed.
- The daily-message examples in `search --help` and `show --help` now stop with the search exit status when search fails.
- Removed Windows libc file-permission comments that were mistakenly included in the bundled third-party notices.
- Detailed search resolves conversation relationships from metadata. Long parent chains take less work to resolve, and `show --descendants` skips branches already covered by an earlier REF.
- Time-filtered `show` decodes only the message bodies selected for output. Filtered `search` listings read dates only for groups containing candidates, skip bodies in groups outside the requested period for `started`, `last`, and `overlap` pattern searches, and check for activity without loading bodies for `active` period searches with no pattern.
- Claude Code import reuses decoded content for parent matching. Codex streams large rollouts to reduce peak memory, and Cursor Agent updates the conversation once per transcript and skips reparsing processed lines on incremental import.

## v0.15.0 — 2026-12-04

### Changed (breaking)

- Removed the `migrate` command. Databases created by earlier versions are no longer copied by a dedicated command.
- New databases use schema revision 2. `search`, `show`, and `import --full` reject a v0.14 database with exit 2 and ask you to run `somniloq import` with the same configuration first. That differential import upgrades the database once. If the database contains saved history from an earlier migration, import first copies it to `<db>.pre-v0.15.0` and stops if that path already exists. Saved history for Claude Code, Codex, and Cursor Agent becomes normal conversations under a reserved input per source, keeps its message numbers, and returns each message's text as one block. Saved conversations without messages are dropped.
- Legacy REFs (`slq1:legacy:...`) are rejected. Use the REFs that `search` returns after the upgrade.
- `show` no longer returns `provenance`. TSV output has one column fewer.
- In `search` list items, `input` is null for conversations converted from saved history. `import --full` does not remove them.
- The import lock message now reads "another import is running for this database".

## v0.14.9 — 2026-12-03

### Fixed

- A normal Codex import keeps messages that exist only in a rollout path now reused by a different conversation. The earlier conversation retains the text it saved from that path, and the other conversation's messages are saved under its own ID.
- An import that overlaps `search` or `show` no longer fails with `SQLITE_BUSY` while committing. SQLite connections wait up to 5 seconds for readers to release their locks.

### Changed

- README now states that somniloq supports macOS and Linux only.

## v0.14.8 — 2026-12-03

### Fixed

- A normal Claude Code import keeps messages that exist only in logs you deleted, together with their saved message numbers, even when another log of the same conversation changes. Confirmed parent links also survive deleting the parent's log.
- A Codex rollout that is temporarily unparseable, for example while a sync or restore is in progress, no longer lets another rollout of the same conversation replace its text. The import reports a diagnostic and exits 1, and a later import after the file recovers brings the conversation back in line.
- `import --full` no longer erases saved history when a log root is a regular file instead of a directory. It reports a scan error and exits 1. A missing root is still treated as an empty scan.
- Claude Code import keeps the first non-empty message for each UUID in a conversation and reports later copies with different text. Every duplicate shifts subsequent message numbers down by one. Changed conversations are renumbered on their next import. Unchanged conversations may keep existing gaps and retain their text. Run `import --full` if you want to normalize the numbers in existing conversations.
- Configuration paths that differ only in letter case but name the same file are rejected as configuration errors (exit 2). This covers input roots registered twice and a database that points to the configuration file itself.
- `config init` rejects a database path below the configuration file and arguments after a lone `-`, and no longer leaves a partial file that blocks a retry after a write failure. An empty project alias name is rejected instead of matching every project.
- Very large relative durations such as `--since` values are rejected instead of overflowing into a lower bound in the future.
- `--version` exits non-zero when it cannot write to stdout. `import` and `migrate` keep their stderr diagnostics when the summary cannot be written.

### Changed

- Built with Go 1.27.4 and updated dependencies. `THIRD-PARTY-NOTICES.txt` follows the new versions.
- Documentation now states that `search` and `show` end with `SIGPIPE` on Unix when the reader of a pipe closes first, that messages whose text is empty or only whitespace are neither saved nor numbered, and that `projects --short` returns separate rows with the same name when unaliased projects share a basename. Omit `--short` to tell them apart. Help and the example skill also describe Cursor Agent partial scans, the hard-link lock exception, and the daily-note search failure handling.

## v0.14.7 — 2026-12-02

### Fixed

- After a migration copy, a normal import that saved a current Codex conversation no longer makes `search` show the same conversation twice, once from legacy history and once from the current import. Both forms of `search`, including `--session`, now exclude a legacy Codex conversation when a current conversation with the same session ID exists, even if its current body is empty. Legacy history is kept until `migrate` replaces it, and you can still open a saved legacy REF directly with `show`.

### Changed

- Reworked the `migrate` copy, rerun, and per-conversation replacement steps to follow the migration model. Command options, output, and exit codes are unchanged.

## v0.14.6 — 2026-12-01

### Changed

- README now states when the import and migration lock does not provide mutual exclusion: running alongside a version from before the lock was introduced, or opening the same database through different paths that use separate lock files, such as hard links. Those cases are outside the concurrency guarantee.
- Codex and Claude imports no longer recheck saved import positions just before saving. The operation lock already prevents concurrent imports on the same database, so results under the lock are unchanged; operations outside the lock no longer fail with "import state changed during import".

## v0.14.5 — 2026-10-12

### Fixed

- Clarified import help and the example agent skill: incremental imports retain missing Codex rollout history and old Claude conversations after a log session ID changes, while successful `--full` imports rebuild from current logs and may remove that history. Codex help now accounts for retained records from missing rollouts.
- Added same-database concurrency guidance to the example skill: retry after the active import or migration finishes, and keep the lock sidecar in place.

## v0.14.4 — 2026-10-12

### Changed

- Import and migration now share a nonblocking database lock before opening the database or reading logs, preventing stale full imports and migration snapshots from overwriting newer history. A concurrent operation on the same database exits 1; different databases remain independent. Keep the `<db>.lock` sidecar; the lock is released when the operation or process ends.
- Reduced Claude import memory use by releasing raw file bytes after diagnostic collection, and bounded retained parse-failure diagnostics in Claude and Codex imports while preserving failure counts and reported examples. Reduced repeated Claude conversation comparisons and Codex owner replacement scans.
- `show` now fetches only needed bodies for message ranges and pagination without date filters, uses the existing snapshot index for legacy conversations, and avoids unrelated body aggregates when resolving relationships. Detailed search reuses relationship resolution and line boundaries; pattern-free non-active period searches skip unused body reads, and TSV output reuses fixed escape tables. Message numbering, match positions, filtering, and pagination remain unchanged; measurements and limits are recorded in `cache/`.
- Simplified import and CLI internals, removed unused Claude and Codex import paths, and consolidated redundant tests. License notice generation and checking now explicitly use UTF-8, and Windows dependency notices are included.

### Fixed

- Failed Cursor full imports now preserve the selected input's previous conversations, bodies, and cursors. Codex full imports also reject logs whose previously recognized conversation identity disappears during reading, preserving the input's prior history.
- Incremental Codex imports now retain history from missing rollouts when remaining logs change, and include bodyless rollout metadata in change detection. Incremental Claude imports preserve the old conversation when a log's session ID changes. Successful `--full` imports still rebuild selected inputs from current logs and can remove that old history.
- SQLite database paths now escape URI-special characters so imports, queries, and migration use the specified file and preserve new-file permissions. `config init` rejects database destinations that overlap the config file or its parent directories.
- `search` and `show` reject RFC3339 offsets outside hours 00–23 or minutes 00–59 before opening the database. Project searches match full-path aliases against the complete saved repository path; configuration rejects aliases whose full path and basename belong to different groups.
- Repository resolution preserves embedded and trailing newlines in Git paths and recognizes Claude worktrees rooted at `/.claude/worktrees/` as `/`. Previously stored repository values are retained by unchanged incremental imports; a full import can resolve them again.
- `projects`, `search`, and `show` TSV reversibly escape terminal control characters, including ESC as `\x1b`, while preserving stored values and JSON output. `projects` also uses reversible tab, newline, and backslash escaping instead of replacing tabs and newlines with spaces; TSV consumers should follow the updated [output contract](docs/cli-contract.md).

## v0.14.3 — 2026-10-10

### Changed

- Codex import now loads and saves message bodies one conversation at a time instead of retaining all conversations' bodies and source bytes in memory. Peak memory still depends on the largest conversation; original messages, inherited context, ordering, diagnostics, concurrent-import checks, and input-wide atomicity for `--full` are preserved.
- Incremental Codex import now checks complete rollout content hashes and skips body parsing for unchanged conversations. Changed conversations are rebuilt from all their rollouts; `--full` always parses all selected conversations.
- Clarified import failure handling in help and README: an incomplete Codex scan or initial read preserves the input's saved conversations; later failures preserve affected conversations.

## v0.14.2 — 2026-10-10

### Changed

- `migrate` now replaces same-ID Codex legacy history with successfully parsed owner conversations, including empty bodies. History with other IDs and sources remains accessible through legacy REFs.
- Reduced migration work by removing repeated root scans and using metadata indexing followed by one full parse per conversation, without retaining all message bodies in memory. Normal appends and new child logs created during migration require a successful normal import afterward; existing logs must not be edited, deleted, or moved during migration. See the [migration guide](docs/migration.md).

### Fixed

- Fixed transaction cleanup after failed SQLite commits so subsequent imports can proceed, while preserving earlier committed conversations and existing data for failed conversations.
- Import failures after scanning starts now retain the partial stdout summary and original failure diagnostics; only committed files count as imported.

## v0.14.1 — 2026-10-09

### Changed

- Reduced repeated Git calls in Codex import and migration by reusing repository resolution for the same working directory within each processing pass. Later runs retry resolution.
- Reduced migration memory use by retaining ownership evidence first and loading message bodies one conversation at a time. Strict validation and saving now share JSONL parsing results, and snapshot verification hashes files with a reusable buffer instead of allocating their full contents again. Peak memory still depends on the largest conversation.
- Reduced Codex import and migration allocations by comparing duplicate payload IDs against retained messages without copying full JSON signatures. Exact duplicate detection, conflict rejection, and message numbering are preserved.
- Recorded synthetic migration benchmarks and optimization evaluations. Migration continues to preserve ownership checks, snapshot-change detection, existing data on group failure, and rerun behavior; CLI, configuration, and database formats are unchanged.

## v0.14.0 — 2026-10-08

### Added

- Added TOML configuration with multiple log roots per source and `config init`. Database commands use the named `default` config when `--config` is omitted; initialization refuses an existing config or referenced database.
- Added input-scoped conversation identities and complete `slq1:...` REFs. Identical session IDs in different inputs remain separate, and Claude Code children and grandchildren retain independent original messages even when they share the root session ID.
- Added `migrate` to copy a fixed standalone snapshot of the supported legacy database into a separate destination. Only Codex history whose ownership is proven by remaining logs is replaced; other history remains accessible through legacy REFs. Normal commands reject legacy and unsupported schemas without modifying them. See the [migration guide](docs/migration.md).
- Added every-occurrence regular-expression search within a conversation and its confirmed descendants, with multiple `-e` patterns, `-F` literal matching, `--all` AND matching, original UTF-8 byte positions, and message numbers shared with `show`.
- Added third-party and Go license notices, a generation script, and a CI consistency check. Added CI badges and language navigation to the README pair.

### Changed

- Replaced `sessions` with grouped `search` listings. Listings return all results by default, with optional pagination and filters for input, source, project, activity dates, and import time. Results contain complete REFs and metadata without message excerpts; activity modes are `active`, `started`, `last`, and `overlap`.
- Redesigned `show` around original conversation messages. It accepts multiple complete REFs, optionally expands confirmed descendants, and supports role, message-number, and date filters, pagination, tail selection, and one-line text while retaining original blocks and numbering.
- Changed `search` and `show` JSON output to the `{items,total,count,limit,offset,hasMore,nextOffset}` envelope and TSV output to include page metadata and reversible field escaping. `projects` JSON remains an array.
- Replaced legacy JSON configuration with TOML; existing JSON configs are neither discovered nor automatically converted. Bare session IDs and shortened REFs are rejected. Removed `outline`, `show --summary`, turn selection, display-exclusion flags and configuration, Markdown output, and period-only retrieval without a REF. Update scripts and configuration before upgrading.
- Reduced repeated work by reusing Claude repository resolution for the same working directory, narrowing legacy migration reads to relevant UUIDs, and sharing relation resolution across multiple `show` REFs.

### Fixed

- Preserved Codex conversations' own messages separately from inherited context, including stable message ordering across multiple rollouts and parent metadata arriving later.
- Preserved Claude import times when original messages are unchanged, and rebuilt Codex messages after metadata-only rollout edits so incremental and full imports agree.
- Preserved valid Codex messages when parent metadata contains cycles; cyclic relationships remain unresolved.
- Prevented concurrent incremental imports from overwriting newer messages, cursors, and import times with stale snapshots.
- Preserved migrated conversation messages and cursors when a previously imported rollout is missing on a migration rerun.

## v0.13.0 — 2026-10-04

### Changed

- `outline` and `show --summary` now use the same optional `excludeUserMessagePatterns` configuration against each trimmed full user message. Repeated `--exclude-user-message-pattern` flags replace the configured list for one call; `--no-exclude-user-messages` disables exclusions for one call. Excluded outline entries retain the original turn numbering, and summary selects its first N messages after exclusions.
- `show --summary` no longer skips `/clear` and command caveats by default; `--include-clear` has been removed. The former `commandPatterns` setting is not migrated, and `sessions` no longer emits non-command user-turn counts or first-line hints. Its TSV output has eight columns, with `source` last, and its JSON output omits `nonCommandUserTurnCount` and `firstNonCommandUserLine`.
- The `backfill` command and dedicated legacy database migration and repair code have been removed. General schema management remains, but upgrading a v0.3 database to the current source-aware schema is not guaranteed.
- Session message retrieval now uses an index on source and session ID, reducing repeated full-message scans when reading multiple sessions. The index is also created for existing databases when opened.

### Fixed

- Concurrent incremental and full imports now detect a changed import cursor before writing, instead of reporting success while leaving previously imported message bodies missing.
- New database files and their newly created parent directories now have owner-only permissions. Existing files and directories retain their permissions.
- Repository detection for imported Claude Code and Codex sessions now ignores inherited `GIT_*` overrides, so a Git environment for another repository does not assign the wrong project. Previously stored paths are not changed automatically.
- `sessions` TSV now flattens tabs and line breaks in malformed stored timestamps, preserving one row and eight columns per session; JSON retains the original timestamp string.
- Time filters now reject RFC3339 numeric offsets with hours of 24 or greater or minutes of 60 or greater.
- Markdown CI now fails when link diagnostics report basename conflicts, missing targets, or broken anchors, even if the diagnostic command exits successfully.
- Search documentation now places flags before the query, matching the accepted CLI syntax.

## v0.12.5 — 2026-10-02

### Changed

- `search` now loads only message IDs and roles when assigning turn numbers, avoiding an additional fetch of every message body in a matching session. Search results, snippets, and turn numbers remain unchanged.

### Fixed

- Claude Code import now reports user and assistant records with a missing or empty `sessionId` or `uuid` as unparsed instead of saving them under empty IDs. Valid records around them continue to import normally; existing stored data is not repaired automatically.

## v0.12.4 — 2026-10-01

### Changed

- Simplified CLI, database query, and import internals while preserving their existing behavior; consolidated redundant tests and retained coverage for the public command and import contracts.

## v0.12.3 — 2026-10-01

### Fixed

- Differential import now retries an unfinished final JSONL line after the file grows, while still importing a complete final record without a newline.
- Codex import now reports `session_meta` records with a missing or empty ID as unparsed instead of merging subsequent messages into an empty-ID session.
- Malformed stored timestamps are treated as unknown for filtering and ordering, so one bad timestamp no longer prevents `sessions`, `projects`, `show`, or `search` from reading valid data. The original value remains in stored and JSON output.
- Claude Code and Codex sessions from existing linked Git worktrees now group under the main repository in project listings and filters. Previously stored non-NULL paths require a full re-import to update.
- `sessions` and `import` now reject unexpected positional arguments, including arguments that previously caused later flags to be ignored.
- Date-only time filters and `logical_day` now use the configured local clock boundary across daylight saving time changes.
- `sessions` and `projects` now flatten tabs and line breaks in TSV project names, preserving row and column boundaries while leaving JSON values unchanged.

## v0.12.2 — 2026-10-01

### Changed

- Consolidated redundant tests while retaining regression coverage for command output and import behavior; CLI and stored-data behavior are unchanged.

## v0.12.1 — 2026-09-24

### Changed

- The documentation now clarifies that `imported_at` is the start time of processing the JSONL file that last saved or updated a session; processing an unchanged file does not update it.
- Building from source now requires Go 1.27.1 or newer; CI uses Go 1.27.1.

### Fixed

- `import --full` now deletes all rows from the `messages`, `sessions`, and `import_state` tables in one transaction, so a deletion failure preserves their existing data instead of leaving them partly cleared.
- Stored RFC3339 timestamps are now compared by instant when selecting session start and end times and ordering messages, sessions, projects, and search results. Different UTC offsets or fractional-second precision no longer cause chronological misordering; message ordering keeps its existing `rowid` tie-break, and a valid timestamp can fill an empty session start time.
- `import` now returns an error if it cannot write an import diagnostic to stderr, instead of exiting successfully after a failed diagnostic write.

## v0.12.0 — 2026-09-23

### Added

- `sessions`, `projects`, `show`, and `search` now accept RFC3339 instants with seconds, fractional seconds, and `Z` or numeric UTC offsets for `--since` and `--until`; `sessions --imported-since` accepts the same format. An explicit offset specifies the same instant regardless of the runtime time zone.

### Changed

- Search queries and `--project` in `sessions`, `show`, and `search` now treat `%`, `_`, and `\` as literal text rather than wildcards. Existing substring matching, ASCII case-insensitivity, and project-alias expansion remain unchanged; no database migration, backfill, or re-import is required.

### Fixed

- RFC3339 time boundaries now preserve fractional seconds for exact comparisons, treat equivalent UTC offsets as the same instant, include `--since` boundaries, and exclude `--until` boundaries.

## v0.11.0 — 2026-09-21

### Added

- `show` and `outline` now accept `--source` to open a session from a specific import source when the same session ID exists in multiple sources; the existing ambiguity error remains when omitted.
- `search --format json` now emits machine-readable results with source, session ID, turn, timestamp, project, and matching snippet.
- `search --limit` and `--offset` now paginate results while preserving the existing search order; without pagination flags, all results are still returned.
- `sessions --imported-since` now lists sessions imported at or after a specified time, including sessions whose conversation timestamps are unknown.

## v0.10.1 — 2026-09-20

### Fixed

- `import --full` and `backfill` now treat confirmation-prompt read or write failures as command errors and stop before destructive work, rather than treating them as declined confirmations.

## v0.10.0 — 2026-09-16

### Added

- Cursor Agent transcripts under `~/.cursor/projects/` can now be imported by default or with `--source cursor-agent`.

### Changed

- `sessions` and `search` TSV output and `show` Markdown now identify each session's source. `show` and `outline` also report candidate sources when a session ID exists in multiple sources.
- Sessions without timestamp or repository metadata remain visible without filters, but do not match time or project filters; their time range is empty when both timestamps are unknown.

## v0.9.1 — 2026-09-06

### Fixed

- CLI commands now propagate stdout write failures and exit with an error instead of silently succeeding. This applies to `import`, `backfill`, `outline`, `projects`, `search`, `sessions`, and `show`.

## v0.9.0 — 2026-07-24

### Fixed

- Database query errors now include the operation and stage (query, scan, or iteration), while preserving wrapped causes and existing not-found behavior.

## v0.8.1 — 2026-07-23

### Changed

- Consolidated config-command flag declarations so help prechecks derive flag recognition and value consumption from the same `FlagSet` definitions.
- Removed the unused `ingest.Adapter.Source` method; import source identity remains defined by import source registration and JSONL processing.

## v0.8.0 — 2026-07-12

### Added

- `import` now reports up to the first five parse or normalization failures on stderr as `file:line: error`, making schema changes easier to diagnose. Existing summary counts, differential-import offsets, and exit-code semantics are unchanged.

### Changed

- Consolidated import transaction creation, source normalization, query filters, migration/backfill paths, and CLI formatting; expanded regression coverage for cross-source resolution, time boundaries, output schemas, and import/migration contracts.

### Fixed

- Persistence failures no longer mark a line as a successfully written body.

## v0.7.2 — 2026-07-04

### Changed

- Consolidated source-neutral message persistence and CLI/import helper paths, keeping both import adapters on the same write semantics.

## v0.7.1 — 2026-07-04

### Changed

- Split core database responsibilities across schema, write, query, and connection layers, and routed backfill database access through the DB execer abstraction.
- Expanded regression coverage for schema parity, migration race rechecks, unresolved backfill paths, PRAGMA restoration failures, and shrinking-file imports.
- Documented the limited `core` → `claudecode` dependency exception from ADR 0008.

## v0.7.0 — 2026-07-04

### Added

- `sessions` now reports non-command user-turn counts and the first non-command line as skip hints; `commandPatterns` configures which turns count as commands.
- Added logical-day support: configure `dayBoundary` or pass `--day-boundary` for date-only filters in `sessions`/`search`, and get a `logical_day` column from `sessions`.
- `outline` now reports the total body size for each turn, including replies.
- Search results now include turn numbers shared with `outline` and `show --turn`.
- Project aliases now canonicalize project display and merge alias-equivalent rows in `projects`; `--short` only shortens unaliased projects.
- Expanded subcommand help with output schemas, behavior notes, and examples.

### Fixed

- Codex root scan failures are now reported, while missing roots remain unused sources and descendant scan failures remain non-fatal.
- `--help` and commands that do not need config no longer fail because of a broken config file; usage-error formatting is consistent across subcommands.

## v0.6.0 — 2026-06-11

### Added

- Added `outline` for skimming long sessions by user-message turns.
- Added `show --turn` and `--tail` for partial session reads.
- Added `body_size` to `sessions` output.
- Added JSON output for `sessions`, `show`, `projects`, and `outline`.
- Added `search` for cross-session message search.
- Added `projectAliases` config to expand `--project` across repository renames.

## v0.5.0 — 2026-06-11

### Changed

- The `import` summary now includes an `unparsed lines` counter; scripts that parse the summary must account for the additional field.
- Directory scan errors are non-fatal: unreadable directories are skipped while other files continue importing, errors are listed on stderr, and the exit code is 1 when any error occurs. Missing source directories are treated as unused sources.
- Consolidated the shared JSONL import skeleton, subcommand exit-code handling, v0.3 → v0.4 migration preflight, and SQL-side sidechain filtering; reorganized database tests by concern.

## v0.4.0 — 2026-05-05

### Added

- Added Codex rollout JSONL as a first-class import source alongside Claude Code logs.
- Added `somniloq import --source all|claude-code|codex` and aggregate `sessions`/`projects` views across both sources.
- `backfill` now also migrates v0.3 databases to the v0.4 schema.

### Changed

- Sessions are keyed by `(source, session_id)` instead of `session_id`; v0.3 databases must run `somniloq backfill` once before importing with v0.4.
- `import` now defaults to both Claude Code and Codex. `--source` restricts the adapters, while `--full` clears the whole database even when a source is selected.

## v0.3.0 — 2026-05-02

### Added

- Added `somniloq backfill` as the single repair entry point: it resolves missing `repo_path` values, removes orphan sessions left by v0.2.x, prompts before deletion, and supports `--yes` (required for destructive non-interactive runs).

### Changed

- `projects` aggregation and `--project` filtering now use `repo_path` only; the `project_dir` column was removed, and old rows need `somniloq backfill` before they match `--project`.
- `ResolveRepoPath` now falls back to `cwd` when Git resolution fails, giving sessions outside a Git repository a stable key.
- `import` no longer creates sessions for meta-only records; conversation records (`user` / `assistant`) are the gate.

## v0.2.1 — 2026-04-22

### Changed

- `--summary N` now takes a count and shows the first N user messages per session (default 0 disables it); this replaces the boolean flag from v0.1.x.
- Summary output skips `/clear` echoes and `<local-command-caveat>` blocks by default; use `--include-clear` to retain them.
- `--summary` works in both session-ID and time-range modes.

### Fixed

- Corrected `show` usage text so flags appear before `<session-id>`, matching Go flag parsing order.

## v0.1.1 — 2026-04-02

### Added

- Added the `--version` flag backed by build information.

## v0.1.0 — 2026-04-01

### Added

- Initial somniloq CLI for importing and searching Claude Code session logs.
- Differentially import JSONL files from `~/.claude/projects/` into SQLite with `import`.
- List sessions with time and project filters and TSV output.
- List projects with session counts.
- Display session content as Markdown with `show`.
- Support local time zones for all inputs and outputs.
- Normalize sessions from Git worktrees.
- Add `--short` for compact project names.
- Add `--summary` for quick session overviews.
