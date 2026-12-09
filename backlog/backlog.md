# Backlog

## 運用ルール

- Backlog には、今後着手でき、完了を判定できる作業を `- [ ]` 形式のタスクとして置く。
- 完了したタスクは `- [x]` にし、版を切る変更（バージョンを上げてタグを打つ変更）で消す。取りやめたタスクは消す。
- 対応要否を決める調査もタスクにできる。観察事実だけを残さず、判断したい問いと、判断をもって完了とすることを明示する。
- 粗いメモで起票してよいが、着手前に目的と受け入れ条件を読める粒度へ詰める。
- タスクの行には短い作業名を書き、説明は空行を挟んだ字下げ段落に分ける。
- バージョン番号を付ける場合は SemVer に従う。
- タスクは `###` 見出しでグループに分ける。バージョンが確定したグループだけ、`### v0.1.0 名前` のように見出しへ番号を付ける。
- グループが大きい場合は、`####` 見出しでさらに分割してよい。

## タスク

### v0.16.0 workflow 残件の整理

- [x] 設定の root・DB パスの `..` を、symlink を解決した後に当てる

  `CanonicalPath`（`internal/core/input.go:33-78`）は `..` を字句で畳んでから symlink を解決するため、symlink のディレクトリ直後に `..` があると、指定と異なる実体を選ぶ。`d/link -> d/real/a/inner` のとき、`d/link/../inputs` は `d/inputs` に解決され、OS が開く `d/real/a/inputs` と別になる。エラーなしで別の root を走査するか別の DB に書き、実体の root を直接書いた入力とは identity が別になる。呼び出し元は `config.go:138`・`:165`、`import.go:104`、`search.go:99`、`internal/core/import.go:86,96`。

  進め方: `CanonicalPath` で symlink を先に解決してから `..` を当てる。`cc611b6` が足した `config_init.go:99-105` の `/../` 専用の処理と `:125` の Clean を消せるか確かめる。実体 root の直接指定と、入力 identity・重複除外が一致することを確認する。`cc611b6` が直したのは `--config` と `--output` のパスだけ。

  出典: finding-triage の verify（現 HEAD 4a55653 で成立を確認）。

- [x] Claude Code の走査を通常ファイルに限る

  Claude Code の走査は `scan.go` を使わない独自のもので、`IsRegular()` が効かない（`internal/ingest/claudecode/adapter.go:70-72`・`:81-82`、`:60`）。root の外を指す `.jsonl` の symlink、`subagents` 配下の symlink、`.jsonl` という名前の名前付きパイプが走査に入る。リンク先の会話を黙って保存し、両方を入力に登録していれば同じログが二重に出る。名前付きパイプでは import が lock を持ったまま止まる。利用者は「たどらない（通常のファイルだけを対象にする）」でよいとしている。

  進め方: adapter.go の 2 か所の受け付け条件に `Type().IsRegular()` を足す。Codex と Cursor Agent は `246641f` で直っている。

  出典: finding-triage の verify（現 HEAD 4a55653 で成立を確認）。

- [x] Codex の帰属不明の診断が、会話全体の状態から先頭 5 件を出すことを書く

  継承境界を持つ子 rollout に帰属不明（ordinal のない）の発言が 5 件以上あると、通常 import の診断 5 件の枠が報告済みの旧行で埋まり、新しい行は出ない。保存内容は正しく、`import --full` とも出力が揃うため、挙動は変えずに、帰属不明の診断は保存された状態の先頭 5 件を毎回出すと書く。

  完了条件: help か `docs/cli-contract.md` に 1 行書く。

  出典: finding-triage（CR-C4:7）。判断は「今の挙動はわざと」。

- [x] search の期間条件の発言日時比較を、show と同じ `rfc3339_instant_key` に揃える

  `timeFilterConditions` は発言日時を `rfc3339_utc_nanos` の文字列で辞書順に比べるため、UTC にすると年が 5 桁になる値（例 `9999-12-31T23:30:00-02:00`）で上限・下限の判定が逆になる。非 active の一覧は Go で時点比較するので同じ発言で結果が食い違う。show の `messageFilterSQL` が使う `rfc3339_instant_key` と `instantKey` に置き換え、比較規則を 1 通りにする。手で作らない限り現れない入力。

  出典: finding-triage（CR-B6:5、NF-B6-sol-F4）。

- [x] search の候補で REF を再解析せず、`InputID` を直接使う

  `encodeSearchCandidates` は REF を `parseREF` で再解析して `input_key` を取り出し、エラーを捨てる。identity が正規形でないと key が空になり、`inputs` との結合で候補が黙って消える。候補の JSON に `searchOwner` が持つ `InputID` を入れ、`searchCandidateOwnersCTE` を `input_id` で結合する。今の取り込み経路から非正規形は届かない。

  出典: finding-triage（NF-B6-sol-F2）。

- [x] time mode の列挙を CLI と core で一つにし、未知の mode をエラーにする

  mode 名が CLI の `buildSearchFilter` と core の `searchGroupInPeriod`・`SearchGroups` で別々に列挙され、core の default 分岐は未知の mode を 0 件の成功として返す。core に検証済みの mode 型を置き、CLI と core の分岐が使う。公開契約は変えない。

  出典: finding-triage（NF-B6-sol-F14）。

- [x] Codex の collector が持つ保存用 transaction の真似を消す

  `HandleLine` は保存用インターフェースを真似た collector に書く。`Commit`・`Rollback` は空実装、`UpsertImportState` は呼ばれず、会話時刻の消去が `normalizeMessage`・`adapter.go:89-92`・`collector.UpsertSession`・`persistCodexGroup` に重なる。`HandleLine` が正規化済みの発言を返す形にして真似の層を消す。`adapter.go`・`group.go`・`rollout.go`・`adapter_test.go` が対象。仮の発言番号と診断整形の部分は `23e312c` で解消済み。

  出典: finding-triage（C4-FR-07、NF-C4-sol-F14）。

- [x] Codex の session_meta を 2 度 decode しない

  `applySessionMeta` は `parseSessionMeta` で decode した後、採用する最初の session_meta で同じ payload をもう一度 `json.Unmarshal` して `HistoryStart` を取る。`parseSessionMeta` が正規化した meta と `HistoryStart` を一緒に返す。`jsonl.go` と `adapter.go` の数行。

  出典: finding-triage（NF-C4-sol-F15）。

- [x] 呼び出し元のない `codex.ExtractText` を消し、`ContentBlock` のコメントを合わせる

  `codex.ExtractText` に呼び出し元はなく、`normalizeMessage` は `extractTextBlocks` と `strings.Join` を使う。`jsonl.go:40-42` のコメントは未使用の `ExtractText` を入口として指している。関数を消し、コメントを `extractTextBlocks` に合わせる。`f77e77b` の Claude Code の同種の整理と同じ向き。

  出典: finding-triage（NF-C4-sol-F16）。

- [x] `ImportResult.UnparsedDiagnostics` の doc コメントを Codex の診断の選び方に合わせる

  `internal/core/import.go:24-25` は全 source で「source/file/line encounter order」の最初の 5 件と書くが、Codex は `import_codex.go:362-424` の `compareCodexDiagnostics` で path・line 順の小さい 5 件を選ぶ。共通のコメントを書き換えるか source ごとの規則を書く。doc コメント 2 行。

  出典: finding-triage（v0.15.1-57 の report_only）。

- [x] 不正な正規表現の診断で入力の制御文字をエスケープする

  `CompilePatterns` は `regexp.Compile` のエラーを `%w` で包み、`regexp/syntax` のエラーは入力の断片をそのまま含む。main が stderr にそのまま書くため、パターン中の改行や ESC が生で出る。`main.go` の出口でエスケープするか、`CompilePatterns` で引用する。stdout は制御文字をエスケープする方針（`docs/cli-contract.md:31`）。下の Codex import の診断のタスクと同じ選択なので、一緒に決める。

  出典: finding-triage（B6-FR-08）。

- [x] Codex import の診断で、会話 ID とパスの制御文字をエスケープする

  親の記録の衝突の診断は会話 ID を `%s` で、ファイル単位の解析エラーはパスを `%s` で埋め込み、`cmd/somniloq/import.go` が stderr にそのまま書く。改行などで診断が複数行に分かれる。出口 2 か所でエスケープするか、生成箇所で引用する。

  最初に確かめる: Codex が制御文字を含む会話 ID を書くか、入力 root に制御文字を含む名前の rollout が置かれうるか。どちらもないなら取りやめる。

  出典: finding-triage（C4-FR-11）。

- [x] Codex の新規 rollout の不正な行で、同じ会話の正常な追記を止めない

  本文も cursor もない新規 rollout が、有効な session_meta と改行済みの不正な行だけを持つと診断だけのグループになり、`codexReplacementParseFailure` が保存状態を見ずに同じ本人の置き換え全体を拒否する。import が終了コード 1 で止まり、既存 rollout の追記が反映されない。保存済みの cursor がない（守る旧本文がない）パスの失敗を拒否の理由から外す。

  最初に確かめる: Codex が session_meta の後に、完結した不正な行だけを持つ rollout を作るか。作らないなら取りやめる。

  出典: finding-triage（C4-FR-02）。

- [x] Codex でメタデータだけの rollout が消えた後に追記しても、会話情報を空にしない

  メタデータだけの rollout は cursor を持たない。それを削除した後、cwd・branch・version・repository が空の残りの rollout への追記で置き換えると、これらが黙って空になり、projects や project の絞り込みから外れる。`retainMissingCodexRecords` の、保存済み会話情報で空の項目を埋める処理を、本文を残さない場合にも当てる。

  最初に確かめる: 同じ会話で、メタデータだけの rollout と、cwd などが空の本文 rollout が共存する形を Codex が作るか。作らないなら取りやめる。

  出典: finding-triage（C4-FR-05。一部だけ成立）。

- [x] 詳細検索の照合中に、並行する import のコミットが SQLITE_BUSY で失敗しないようにする

  本番の DB 接続は既定の rollback journal で動く。詳細検索は `ReadSnapshot` の transaction 内で本文を読み終えた後も全一致の照合と結果の構築を続け、共有ロックを保持する。busy_timeout（約 5 秒）を超えると、並行する import のコミットが失敗し得る（既存の保存は保たれ、やり直せる）。`SearchOccurrences` を本文の読み取りと照合に分けて照合を transaction の外へ出す方法と、WAL に切り替える方法がある。後者は sidecar ファイルや既存 DB の扱いに及ぶ。本文の読み取り自体は同一 snapshot の要件（`docs/requirements.md:16`）のため短くできない。一覧検索（`SearchGroups`）も同じ構造だが未確認。

  最初に確かめる: 実際の DB で詳細検索の照合が 5 秒を超える会話とパターンがあるか。ないなら取りやめる。

  出典: finding-triage（B6-FR-06）。

- [x] パターン付き一覧検索で、候補の本文を保持せずに照合する

  一覧は候補本文を 1 行ずつ照合し、まとまりごとのパターンの一致を保持する。詳細は同じスナップショットで範囲と本文を確定し、transaction 終了後に照合して並行 import のコミットを妨げないよう本文を保持する。

  出典: finding-triage（CR-B6:1、NF-B6-sol-F8）。

- [x] 詳細検索で、ページ内の一致だけ出力データを作る

  `SearchOccurrences` は全一致について `FindAll` と `SearchOccurrence` を作って保持し、CLI が後で `paginate` で切る。`--limit 1` でも全一致分を確保するため、ピークメモリと処理量が会話内の全一致数に比例する。`SearchOccurrences` にページ範囲を渡し、total と `--all` の判定は数えながら、ページ内の行だけを作る（core と CLI の 2 か所、公開形式は変えない）。既存の計測（`cache/2026-10-12-search-line-scan.md`）では 1,000 一致で差は見えていない。

  最初に確かめる: 一致数の多い会話で `--limit 1` と `--limit 0` の詳細検索のピークメモリと時間を、変更の前後で測る。改善がない、または読みにくくなるなら取りやめる。

  出典: finding-triage（CR-B6:2、B6-FR-11、NF-B6-sol-F12）。

- [x] 詳細検索の JSON 出力を、ページ全体を一度にエンコードせず逐次書く

  `writeJSON` は `json.Encoder`（`SetIndent` 付き）でページ全体を一度にエンコードする。詳細の既定の件数は無制限なので、長い行に一致が多いと出力前のメモリが「行長 × 同じ行の一致件数」に比例する。envelope を手で書き出して items を 1 件ずつエンコードする処理を `jsonout.go` に作り、今の整形（2 スペース、HTML escape なし）と同じ bytes を保つ。ただし `page[T]`・`pageMetadata` の field 名・順序・indent を手書きの側にも写すので、コードは悪くなる。ページを小さくする運用に任せる方法もある。`encoding/json` が出力全体をバッファに持つ点は、使っている版のソースで未確認。

  最初に確かめる: 長い行に一致が集中する会話で `--format json` のピークメモリを、変更の前後で測る。改善がない、または envelope の写しが増える割に効果が小さいなら取りやめる。

  出典: finding-triage（B6-FR-09）。

- [x] 一覧検索の OR で、成立した時点で残りのパターンを評価しない

  一覧検索は、まとまりごとに OR の最初の一致、または AND の全パターンの一致が成立した時点で正規表現の評価を終える。SQLite の本文行の読み取りは続ける。

  出典: finding-triage（NF-B6-sol-F9）。

- [x] full import で、失敗が決まった後に残りの rollout の解析を続けない

  Codex の全件取り込みは、再構築中に致命的な失敗が起きた時点でその入力の処理を打ち切り、保存済みの履歴を保つ。

  出典: finding-triage（C4-FR-15）。

- [x] 取り込み診断の `SnapshotFailures.Add` から未使用の戻り値をなくす

  Codex が正規化した発言を直接返すようになり、`internal/ingest/snapshot_diagnostics.go` の `Add` の戻り値を使う呼び出し元がなくなった。戻り値がなくなり、Codex と Claude Code の診断件数、最初の失敗、報告する診断の上限が既存テストで保たれれば完了。

- [x] 一覧の関係解決で、非正規形 REF の行を入力ごとに区別する

  `internal/core/session_relations.go:227-232` の `resolveSessionGroups` は REF を `parseREF` で解析し直してエラーを捨てる。identity が正規形でないと入力キーが空になり、名前空間が `":codex"` に潰れ、別の入力にある同じ identity の行が `:89` の `byID` で後から入った行に上書きされる。上書きされた入力のセッションは一覧検索の結果からエラーなしで消える。DB を直接編集して 2 つの入力に同じ非正規形 identity の Codex セッションを置き、一方に絞って一覧検索したときだけ起きる。通常の取り込みは正規形を保存する。

  進め方: `SessionRow` に input key（または `InputID`）を持たせ、REF を再解析せずに名前空間と GroupKey を作る。非正規形の行も入力ごとに別のセッションとして出す。`b785f59`（search の候補を `InputID` で結合）と同じ向き。名前空間だけを `sessionNamespace{InputID, Source}` に替えても、GroupKey が入力間で同じ値になり一致の map で衝突する点に注意する。

  完了条件: 同じ非正規形 identity を別入力に置いた DB で、どちらの入力に絞っても該当セッションが一覧に出る。REF の再解析と文字列の名前空間キーが消える。

  出典: finding-triage（v0.16.0-06 の report_only）。

### 版未定
