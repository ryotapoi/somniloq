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

- [ ] 設定の root・DB パスの `..` を、symlink を解決した後に当てる

  `CanonicalPath`（`internal/core/input.go:33-78`）は `..` を字句で畳んでから symlink を解決するため、symlink のディレクトリ直後に `..` があると、指定と異なる実体を選ぶ。`d/link -> d/real/a/inner` のとき、`d/link/../inputs` は `d/inputs` に解決され、OS が開く `d/real/a/inputs` と別になる。エラーなしで別の root を走査するか別の DB に書き、実体の root を直接書いた入力とは identity が別になる。呼び出し元は `config.go:138`・`:165`、`import.go:104`、`search.go:99`、`internal/core/import.go:86,96`。

  進め方: `CanonicalPath` で symlink を先に解決してから `..` を当てる。`cc611b6` が足した `config_init.go:99-105` の `/../` 専用の処理と `:125` の Clean を消せるか確かめる。実体 root の直接指定と、入力 identity・重複除外が一致することを確認する。`cc611b6` が直したのは `--config` と `--output` のパスだけ。

  出典: finding-triage の verify（現 HEAD 4a55653 で成立を確認）。

- [ ] Claude Code の走査を通常ファイルに限る

  Claude Code の走査は `scan.go` を使わない独自のもので、`IsRegular()` が効かない（`internal/ingest/claudecode/adapter.go:70-72`・`:81-82`、`:60`）。root の外を指す `.jsonl` の symlink、`subagents` 配下の symlink、`.jsonl` という名前の名前付きパイプが走査に入る。リンク先の会話を黙って保存し、両方を入力に登録していれば同じログが二重に出る。名前付きパイプでは import が lock を持ったまま止まる。利用者は「たどらない（通常のファイルだけを対象にする）」でよいとしている。

  進め方: adapter.go の 2 か所の受け付け条件に `Type().IsRegular()` を足す。Codex と Cursor Agent は `246641f` で直っている。

  出典: finding-triage の verify（現 HEAD 4a55653 で成立を確認）。

- [ ] Codex の最初の `session_meta` の付随値が不正でも、本人 ID を保つ

  rollout の最初の `session_meta` の ID が正しくても、付随値（cwd、git、親 ID など）の型が違うと `parseSessionMeta` が ID ごとその行を捨てる。すると後続の埋め込み metadata の別 ID が本人 ID に採られ、それより前の発言は保存されず、後の発言は別の会話に入る。表示は最初の行の未解析診断 1 件だけ。`docs/jsonl-format.md` は ID 単体が有効なら本人と読め、ADR 0029 は metadata 全体が有効なものとも読める。

  進め方: 本人 ID の確定と付随値の検証を分ける（`readImportOwner` と本文の読み込みの両方）。付随値が不正なときは未解析として診断し、その値は捨てるか決める。ADR 0029 の書き方を `docs/jsonl-format.md` に合わせる。

  最初に確かめる: Codex が付随値の型違いの最初の metadata と、別 ID の埋め込み metadata を実際に書くか。書かないなら取りやめる。

  出典: finding-triage（CR-C4:3、NF-C4-sol-F7）。判断は「今の挙動は誤り」。

- [ ] Codex の帰属不明の診断が、会話全体の状態から先頭 5 件を出すことを書く

  継承境界を持つ子 rollout に帰属不明（ordinal のない）の発言が 5 件以上あると、通常 import の診断 5 件の枠が報告済みの旧行で埋まり、新しい行は出ない。保存内容は正しく、`import --full` とも出力が揃うため、挙動は変えずに、帰属不明の診断は保存された状態の先頭 5 件を毎回出すと書く。

  完了条件: help か `docs/cli-contract.md` に 1 行書く。

  出典: finding-triage（CR-C4:7）。判断は「今の挙動はわざと」。

- [ ] search の期間条件の発言日時比較を、show と同じ `rfc3339_instant_key` に揃える

  `timeFilterConditions` は発言日時を `rfc3339_utc_nanos` の文字列で辞書順に比べるため、UTC にすると年が 5 桁になる値（例 `9999-12-31T23:30:00-02:00`）で上限・下限の判定が逆になる。非 active の一覧は Go で時点比較するので同じ発言で結果が食い違う。show の `messageFilterSQL` が使う `rfc3339_instant_key` と `instantKey` に置き換え、比較規則を 1 通りにする。手で作らない限り現れない入力。

  出典: finding-triage（CR-B6:5、NF-B6-sol-F4）。

- [ ] search の候補で REF を再解析せず、`InputID` を直接使う

  `encodeSearchCandidates` は REF を `parseREF` で再解析して `input_key` を取り出し、エラーを捨てる。identity が正規形でないと key が空になり、`inputs` との結合で候補が黙って消える。候補の JSON に `searchOwner` が持つ `InputID` を入れ、`searchCandidateOwnersCTE` を `input_id` で結合する。今の取り込み経路から非正規形は届かない。

  出典: finding-triage（NF-B6-sol-F2）。

- [ ] time mode の列挙を CLI と core で一つにし、未知の mode をエラーにする

  mode 名が CLI の `buildSearchFilter` と core の `searchGroupInPeriod`・`SearchGroups` で別々に列挙され、core の default 分岐は未知の mode を 0 件の成功として返す。core に検証済みの mode 型を置き、CLI と core の分岐が使う。公開契約は変えない。

  出典: finding-triage（NF-B6-sol-F14）。

- [ ] Codex の collector が持つ保存用 transaction の真似を消す

  `HandleLine` は保存用インターフェースを真似た collector に書く。`Commit`・`Rollback` は空実装、`UpsertImportState` は呼ばれず、会話時刻の消去が `normalizeMessage`・`adapter.go:89-92`・`collector.UpsertSession`・`persistCodexGroup` に重なる。`HandleLine` が正規化済みの発言を返す形にして真似の層を消す。`adapter.go`・`group.go`・`rollout.go`・`adapter_test.go` が対象。仮の発言番号と診断整形の部分は `23e312c` で解消済み。

  出典: finding-triage（C4-FR-07、NF-C4-sol-F14）。

- [ ] Codex の session_meta を 2 度 decode しない

  `applySessionMeta` は `parseSessionMeta` で decode した後、採用する最初の session_meta で同じ payload をもう一度 `json.Unmarshal` して `HistoryStart` を取る。`parseSessionMeta` が正規化した meta と `HistoryStart` を一緒に返す。`jsonl.go` と `adapter.go` の数行。

  出典: finding-triage（NF-C4-sol-F15）。

- [ ] 呼び出し元のない `codex.ExtractText` を消し、`ContentBlock` のコメントを合わせる

  `codex.ExtractText` に呼び出し元はなく、`normalizeMessage` は `extractTextBlocks` と `strings.Join` を使う。`jsonl.go:40-42` のコメントは未使用の `ExtractText` を入口として指している。関数を消し、コメントを `extractTextBlocks` に合わせる。`f77e77b` の Claude Code の同種の整理と同じ向き。

  出典: finding-triage（NF-C4-sol-F16）。

- [ ] `ImportResult.UnparsedDiagnostics` の doc コメントを Codex の診断の選び方に合わせる

  `internal/core/import.go:24-25` は全 source で「source/file/line encounter order」の最初の 5 件と書くが、Codex は `import_codex.go:362-424` の `compareCodexDiagnostics` で path・line 順の小さい 5 件を選ぶ。共通のコメントを書き換えるか source ごとの規則を書く。doc コメント 2 行。

  出典: finding-triage（v0.15.1-57 の report_only）。

- [ ] 不正な正規表現の診断で入力の制御文字をエスケープする

  `CompilePatterns` は `regexp.Compile` のエラーを `%w` で包み、`regexp/syntax` のエラーは入力の断片をそのまま含む。main が stderr にそのまま書くため、パターン中の改行や ESC が生で出る。`main.go` の出口でエスケープするか、`CompilePatterns` で引用する。stdout は制御文字をエスケープする方針（`docs/cli-contract.md:31`）。下の Codex import の診断のタスクと同じ選択なので、一緒に決める。

  出典: finding-triage（B6-FR-08）。

- [ ] Codex import の診断で、会話 ID とパスの制御文字をエスケープする

  親の記録の衝突の診断は会話 ID を `%s` で、ファイル単位の解析エラーはパスを `%s` で埋め込み、`cmd/somniloq/import.go` が stderr にそのまま書く。改行などで診断が複数行に分かれる。出口 2 か所でエスケープするか、生成箇所で引用する。

  最初に確かめる: Codex が制御文字を含む会話 ID を書くか、入力 root に制御文字を含む名前の rollout が置かれうるか。どちらもないなら取りやめる。

  出典: finding-triage（C4-FR-11）。

- [ ] Codex で片方の rollout だけが親を書いていても、親の衝突にしない

  `BuildGroups` は同じ本人の rollout の `ParentSessionID` を文字列のまま比べ、空（親の記載なし）と明示の親 ID の組も `conflicting explicit parent references` にする。通常 import はその会話で毎回エラー終了し、full も失敗する。空を欠落として扱い、空でない親 ID どうしの違いだけを衝突にする。保存済みの親との比較（`retainMissingCodexRecords`）の規則に揃う。

  最初に確かめる: Codex が同じ本人 ID の rollout の一方だけに親（thread_spawn の source）を書く形（resume など）を作るか。作らないなら取りやめる。同じ内容の backlog 項目が `0beb7aa` で理由の記録なしに削除されているため、削除時にこの確認を済ませていたなら、このタスクも取りやめる。

  出典: finding-triage（CR-C4:2、C4-FR-04、NF-C4-sol-F6）。

- [ ] Codex の相対パスの cwd で、import 実行場所の repository に帰属させない

  `applySessionMeta` はログの cwd をそのまま `ResolveRepoPath` に渡し、相対パスでも `git -C` を実行する。import を実行した作業ディレクトリを基準に repository が決まり、無関係な repository に属して警告も出ない。`ResolveRepoPath` の入口で、空文字と同じく絶対パスでない cwd を Git に渡さない。Claude Code の取り込みも `ResolveRepoPath` を共有するが、その経路は未確認。

  最初に確かめる: Codex と Claude Code が cwd に相対パスを書くか。書かないなら取りやめる。

  出典: finding-triage（CR-C4:6）。

- [ ] Codex の null の payload と type のない行を未解析行に数える

  `response_item` の payload が null でも decode は成功してゼロ値になり、行全体が null や type のないオブジェクトも `ParseRecord` が成功して無視される。どれも未解析行の件数と診断に出ない。`ParseRecord` と `parseResponseItem` で、JSON object でない値と type のない record を未解析にする。`2518bd4` の調査では payload:null は利用者の入力に存在しなかった。

  最初に確かめる: Codex がこれらの形を書くか。書かないなら取りやめる。

  出典: finding-triage（CR-C4:8、NF-C4-sol-F2）。

- [ ] Codex の対象外 block の text が文字列でなくても、有効な本文を未解析にしない

  `extractTextBlocks` は type で選ぶ前に content 配列全体を `Text string` の構造体へ decode するため、対象外の block の text が文字列でないだけで、有効な本文を含む行全体が未解析になり発言が消える。block を type で先に選び、本文対象の種類だけ text を文字列として decode する。

  最初に確かめる: Codex が対象外の block に文字列でない text を書くか。書かないなら取りやめる。

  出典: finding-triage（NF-C4-sol-F3）。

- [ ] Codex の新規 rollout の不正な行で、同じ会話の正常な追記を止めない

  本文も cursor もない新規 rollout が、有効な session_meta と改行済みの不正な行だけを持つと診断だけのグループになり、`codexReplacementParseFailure` が保存状態を見ずに同じ本人の置き換え全体を拒否する。import が終了コード 1 で止まり、既存 rollout の追記が反映されない。保存済みの cursor がない（守る旧本文がない）パスの失敗を拒否の理由から外す。

  最初に確かめる: Codex が session_meta の後に、完結した不正な行だけを持つ rollout を作るか。作らないなら取りやめる。

  出典: finding-triage（C4-FR-02）。

- [ ] Codex でメタデータだけの rollout が消えた後に追記しても、会話情報を空にしない

  メタデータだけの rollout は cursor を持たない。それを削除した後、cwd・branch・version・repository が空の残りの rollout への追記で置き換えると、これらが黙って空になり、projects や project の絞り込みから外れる。`retainMissingCodexRecords` の、保存済み会話情報で空の項目を埋める処理を、本文を残さない場合にも当てる。

  最初に確かめる: 同じ会話で、メタデータだけの rollout と、cwd などが空の本文 rollout が共存する形を Codex が作るか。作らないなら取りやめる。

  出典: finding-triage（C4-FR-05。一部だけ成立）。

- [ ] 詳細検索の照合中に、並行する import のコミットが SQLITE_BUSY で失敗しないようにする

  本番の DB 接続は既定の rollback journal で動く。詳細検索は `ReadSnapshot` の transaction 内で本文を読み終えた後も全一致の照合と結果の構築を続け、共有ロックを保持する。busy_timeout（約 5 秒）を超えると、並行する import のコミットが失敗し得る（既存の保存は保たれ、やり直せる）。`SearchOccurrences` を本文の読み取りと照合に分けて照合を transaction の外へ出す方法と、WAL に切り替える方法がある。後者は sidecar ファイルや既存 DB の扱いに及ぶ。本文の読み取り自体は同一 snapshot の要件（`docs/requirements.md:16`）のため短くできない。一覧検索（`SearchGroups`）も同じ構造だが未確認。

  最初に確かめる: 実際の DB で詳細検索の照合が 5 秒を超える会話とパターンがあるか。ないなら取りやめる。

  出典: finding-triage（B6-FR-06）。

- [ ] Claude Code で、本文を持たない別ファイルのタイトル・agent 名の変化を通常 import で取り込む

  `internal/core/import_claude.go:51-65` は変わったファイルの `f.Owners` の identity だけを比較対象にする。本文 record のない別ファイルは `Owners` が空（`internal/ingest/claudecode/snapshot.go:168`）なので、その `Titles`・`AgentNames` が変わっても取り込まれず、保存されたタイトルが古いまま残る。`--full` では新しくなる。owner の選び方にメタデータの変化を含める方法と、そのファイルにも import_state を持たせる方法があり、毎回比較が走らない扱いを決める。

  最初に確かめる: Claude Code が通常の操作で、本文 record のないファイルに既存会話の custom-title・agent-name だけを書くか。書かないなら取りやめる。

  出典: finding-triage（v0.15.1-27 の report_only）。

- [ ] パターン付き検索で、候補の本文をすべて読み込まずに照合する

  `candidateBodies` は候補本人の本文を全行 `[]searchBody` に読み込んでから照合するため、ピークメモリが一致数ではなく候補本文の総バイト数に比例する。`candidateBodies` を行ごとに処理する形へ変える（一覧と詳細の 2 つの呼び出し側）。SQL 側で絞る方法もある。一覧では本人ごとの一致状態の map が代わりに要る。

  最初に確かめる: 本文の総量が大きい DB で、一致の少ないパターン付き一覧検索のピークメモリと時間を、変更の前後で測る。改善がない、または読みにくくなるなら取りやめる。

  出典: finding-triage（CR-B6:1、NF-B6-sol-F8）。

- [ ] 詳細検索で、ページ内の一致だけ出力データを作る

  `SearchOccurrences` は全一致について `FindAll` と `SearchOccurrence` を作って保持し、CLI が後で `paginate` で切る。`--limit 1` でも全一致分を確保するため、ピークメモリと処理量が会話内の全一致数に比例する。`SearchOccurrences` にページ範囲を渡し、total と `--all` の判定は数えながら、ページ内の行だけを作る（core と CLI の 2 か所、公開形式は変えない）。既存の計測（`cache/2026-10-12-search-line-scan.md`）では 1,000 一致で差は見えていない。

  最初に確かめる: 一致数の多い会話で `--limit 1` と `--limit 0` の詳細検索のピークメモリと時間を、変更の前後で測る。改善がない、または読みにくくなるなら取りやめる。

  出典: finding-triage（CR-B6:2、B6-FR-11、NF-B6-sol-F12）。

- [ ] 詳細検索の JSON 出力を、ページ全体を一度にエンコードせず逐次書く

  `writeJSON` は `json.Encoder`（`SetIndent` 付き）でページ全体を一度にエンコードする。詳細の既定の件数は無制限なので、長い行に一致が多いと出力前のメモリが「行長 × 同じ行の一致件数」に比例する。envelope を手で書き出して items を 1 件ずつエンコードする処理を `jsonout.go` に作り、今の整形（2 スペース、HTML escape なし）と同じ bytes を保つ。ただし `page[T]`・`pageMetadata` の field 名・順序・indent を手書きの側にも写すので、コードは悪くなる。ページを小さくする運用に任せる方法もある。`encoding/json` が出力全体をバッファに持つ点は、使っている版のソースで未確認。

  最初に確かめる: 長い行に一致が集中する会話で `--format json` のピークメモリを、変更の前後で測る。改善がない、または envelope の写しが増える割に効果が小さいなら取りやめる。

  出典: finding-triage（B6-FR-09）。

- [ ] 一覧検索の OR で、成立した時点で残りのパターンを評価しない

  `searchGroupMatches` は OR（`--all` なし）でどれか 1 つが当たった後も、残りのパターンをまとまりの全本文に評価し続ける。上限は一致しないまとまりの全走査と同じで定数倍。OR なら最初の一致、AND なら全パターン成立の時点で返す（数行）。省けるのは正規表現の CPU だけで、本文は読み込み済み。

  最初に確かめる: 大きなまとまりへの複数パターンの OR 検索の時間を、変更の前後で測る。改善がない、または読みにくくなるなら取りやめる。

  出典: finding-triage（NF-B6-sol-F9）。

- [ ] full import で、失敗が決まった後に残りの rollout の解析を続けない

  full import は payload ID の衝突などのエラーが 1 件でも出ると保存とコミットを止めるが、残りの owner に `BuildGroups` を呼び、全 rollout を読み、正規化と整列を続ける。その間、書き込み transaction と操作ロックを持ち続ける。`replaceCodexInput` の loop で `result.Errors` が出た時点で抜ける（数行）。ただし後続の会話のエラー行は出なくなる。一度に全部見たいなら、軽い検査だけ続ける方法を選ぶ。後続のエラーを一度に見たいかを決めた文書はない。

  最初に確かめる: 早い会話で失敗する大きな入力で、full import が失敗を報告するまでの時間を、変更の前後で測る。改善がない、または読みにくくなるなら取りやめる。

  出典: finding-triage（C4-FR-15）。
