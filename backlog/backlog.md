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

### v0.15.1 全体レビューの指摘

#### 不具合修正

- [x] 消えていたログを同じ内容で戻したとき、通常 import の発言番号を新規の全取り込みと揃える

  Claude Code の同じ会話で、ログの一つ q を削除している間に別のログ p に追記が入り、その後 q をバックアップから同じ内容で戻して通常 import すると、全件スキップになり、番号は q がなかった間の並び（q1#2, p1#3, p2#4）のまま残る。`--full` を実行すると p1#1, p2#2, q1#3 に変わり、控えていた REF と番号が別の発言を指す。本文はすべて残る。ログの削除、別ログへの追記、同じ内容での復元が順に起きたときだけ起きる。利用者の希望は、新規に全部取り込んだときと同じ結果になること。

  完了条件: 消えていたログが戻った場合を検出できるかを確かめ、通常 import の結果が新規の全取り込みと同じになる。

  未決の問い: 取り込み状態（import_state）に不在中の記録が残り、戻ったログを区別できるか（未確認）。検出に、不在中に作り直したことを覚える印を使うか、毎回の追加比較を使うか。

  根拠: `docs/requirements.md:13`、C2-r1-F8。

- [x] ADR 0002 の format gate の記述を、gofmt だけの gate に合わせる

  ADR 0002 は「整形と import 整理の完了は gate で確認する」と書くが、format gate は `gofmt -l` だけを使い、標準ライブラリと外部の import を混ぜたコードも CI を通る。`docs/verification.md:32` は goimports で整理し gate の format check が空であることを確かめると書き、gate は gofmt だけとも読める。利用者は gate を gofmt だけとすると決めた。

  完了条件: current の ADR の記述が `docs/verification.md` の実態（goimports で整形と import 整理を行い、gate は gofmt の整形を確かめる）と食い違わない。

  手がかり: ADR を変えるときは `docs/information-management.md:52` に従い、旧 ADR を superseded にして新 ADR に書き直す。

  根拠: `decisions/0002-go-formatter-goimports.md:34,43`、`docs/verification.md:32`、`.github/workflows/ci.yml:29`、D1-r1-F5。

- [x] Claude Code の直接親の照合を同じ会話の中に限る

  一つのログファイルに複数の会話が混ざり、会話 A の Agent call と別の会話 B の tool_result が同じ tool_use_id を持つと、子会話の直接親が A に確定する。呼び出し結果を受け取っていない A の検索や `show --descendants` に、その子会話がエラーなく含まれる。わざと作らないと起きない。`docs/requirements.md:11` は直接親を明示的な証拠だけで決めるとしており、利用者は照合を同じ会話の中に限ると決めた。

  完了条件: call と result の会話が違うとき直接親を確定しない。同じ会話の中の call と result では今どおり確定する。

  未決の問い: ADR 0023 と `docs/jsonl-format.md:9` の「同一物理親ファイル」の条件に、同じ会話であることを書き足すか。

  根拠: `internal/ingest/claudecode/snapshot.go:120-135`、`decisions/0023-source-evidence-and-ingest-boundaries.md:11`、C2-r1-F9。

- [x] import の imported の説明を今の数え方に揃える

  import が途中で失敗したときの部分概要で、DB に何も書かなかったファイル（Cursor Agent の本文行のない transcript、Codex の metadata と壊れた行だけの rollout）が imported に数えられる。help の "only committed files count as imported" を字義どおりに読むと挙動と食い違う。DB の内容は正しい。利用者は、コードを変えず、エラーなく処理し終えたファイルを数える今の挙動に説明を揃えると決めた。

  完了条件: help と `docs/cli-contract.md` の imported の説明が、エラーなく処理し終えたファイルを数えると読める。

  根拠: `cmd/somniloq/import.go:21`、`internal/core/import_codex.go:107-114`、`internal/core/import.go:257-265`、C1-r1-F2、C3-r1-F5。

- [x] `import --full` が壊れた rollout の旧本文を捨てて作り直す意図を要件に書く

  Codex の同じ会話に rollout が 2 つあり、一方の本文行がすべて読めなくなると、通常 import は止まって旧本文を守る。`import --full` は読めた rollout だけで会話を作り直して成功し、読めなかった rollout 由来の旧本文は消える（未解析行の件数と診断は出る）。利用者は、full は壊れた rollout の旧本文を捨てて作り直すものであり、消えて困るなら元のログを取っておくと決めた。コードは変えない。

  完了条件: `docs/requirements.md` に、full がこの意図で作り直すことと、読めない行を診断に出して捨てることが書かれている。

  根拠: `docs/requirements.md:13`、`internal/core/import_codex.go:192`、C3-r1-F4。

- [x] config init が大小文字違いの DB パスで使えない設定を作らないようにする

  大小文字を区別しない APFS で、まだない設定の親ディレクトリ名と大小文字だけが違う名前を `--db` に渡すと、config init は成功を報告するが、設定の DB は init が作ったディレクトリと同じ実体を指す。以後の import は DB を開けずに失敗する。わざと作らないと起きない。

  完了条件: この指定で config init が設定を書かずにエラーにする。

  手がかり: ディレクトリを作った後、設定を書く前に、DB パスが既存の実体を指していないかを確かめ直す。作成前の検査（`:126`）は残す。

  根拠: `cmd/somniloq/config_init.go:126`、A1-r1-F1。

- [x] 設定パスの symlink と親参照を実体どおりに解決する

  `--config` や `--output` に、symlink のディレクトリの直後に `..` を含むパスを渡すと、OS が解決する設定ではなく字句上の設定を読む。別の DB に import したり、init が別の場所に設定を作ったりし、エラーは出ない。スクリプトが `$DIR/../profile.toml` を組み立て、DIR が symlink のときなどに起きる。

  完了条件: このパスで、OS が解決する実体の設定を読み書きする。init が最終要素を残す扱いは保つ。

  手がかり: 設定パスの絶対化と、同じ字句正規化をする入力パスの正規化の解決順序を変える。入力 root・DB パスの同じ問題は低優先度の「symlink と親参照を含むパスを実体どおりに解決する」にある。

  根拠: `cmd/somniloq/config.go:64`、`internal/core/input.go:33`、A1-r1-F2。

- [x] config init の中断で不完全な設定を残さない

  config init は最終パスにファイルを作ってから内容を書き、削除は通常のエラー経路にしかない。書き終える前にプロセスが殺されるか、その間に別の CLI が読むと、以後のコマンドが設定の構文エラーなどで止まり、init の再実行も already exists で拒否される。利用者がファイルを消すまで戻らない。偶然が重なったときだけ起きる。

  完了条件: 書き込みの途中で止まっても、最終パスに不完全な設定が現れない。既存の設定は上書きしない。

  手がかり: 同じディレクトリの一時ファイルに書いてから、上書きしないリンクで公開する。`internal/core/db_history_upgrade.go:75-100` に同じ手法がある。

  根拠: `cmd/somniloq/config_init.go:147`、A1-r1-F4。

- [x] 旧履歴のバックアップの一時ファイルを DB と同じ解決の親に置く

  DB は symlink と `..` を保ったパスで開くが、旧履歴のバックアップは一時ファイルを字句的に整えた親に作り、公開のリンク先は OS が解決する。CLI を通さず、symlink 直後に `..` を含む DB パスを直接渡し、二つの親が別の FS にあるときだけ、旧履歴の変換がバックアップの公開でエラーになり import が失敗する。DB 本体は変換前のまま残る。今の CLI は `..` を消してから渡すので到達しない。

  完了条件: 一時ファイルの置き場が、DB 本体と同じ解決のされ方をする親になる。

  根拠: `internal/core/db_history_upgrade.go:69`、B1-r1-F7。

- [x] schema の版と object 一覧を同じ時点から読む

  DB を開くときの最初の schema 検査は、版と object 一覧をトランザクションなしの別々の文で読む。その間に別プロセスの import が schema 変更を commit すると、有効な DB に対して search・show が `unknown shape` などで終了 2 になり、旧版向けの案内も出ない。再実行すれば成功する。v0.14 DB の初回 import や新規 DB の作成と、search・show の DB open が重なったときだけ起きる。

  完了条件: 最初の schema 検査が一つの読み取りトランザクションの中で行われる。

  根拠: `internal/core/db.go:115`、`internal/core/db_schema.go:145`、B1-r1-F6。

- [x] UTC で 5 桁年になる日時の上限で search と projects が 0 件を返さないようにする

  UTC か西側のタイムゾーンで `--until 9999-12-31` や負の offset 付きの 9999-12-31T23:xx を渡すと、search（active/started/last/overlap、詳細検索）と projects は受理したうえで、エラーなく 0 件で成功終了する。show は同じ入力で発言を返す。利用者は「該当なし」と誤って受け取る。

  完了条件: UTC 換算で 4 桁年を超える境界に対し、search と projects がエラーにするか、範囲内の結果を返す。

  対応: search と projects の日時境界は、日付・タイムゾーンを解決した後の UTC 年が 0000〜9999 の範囲外なら入力エラーにする。search の `--imported-since` にも同じ規則を適用する。

  根拠: `cmd/somniloq/show.go:324`、`cmd/somniloq/filter.go:50`、A2-r1-F1、B2-r1-F1。

- [ ] projects の空の日時引数を拒否する

  `projects --since ""` と `projects --until ""` は期間フィルタなしとして全件を返す。search は同じ入力を終了 2 で拒否する。スクリプトで変数が空になったとき、期間を指定したつもりの projects が期間なしの件数を成功として返す。

  完了条件: projects が、指定された空の `--since`・`--until` を拒否する。

  根拠: `cmd/somniloq/projects.go:36`、A2-r1-F4。

- [ ] UTC で 10000 年になる時刻の保存と範囲比較を正す

  時刻を比較用の文字列にする SQL 関数は、UTC で 10000 年になる時刻を 5 桁年の文字列にし、辞書順で比べて誤る。会話の開始・終了時刻を逆に保存し、projects の期間条件が該当する会話をエラーなく落とす。取り込んだログか projects の境界に、UTC で 10000 年に繰り上がる時刻が含まれるときだけ起きる。

  完了条件: そうした時刻で、開始・終了の選択と projects の範囲条件が誤らない。

  未決の問い: 4 桁年を超える値を不明（NULL）にするか、順序が保たれる表現にするか。

  やめる条件: まず、agent のログに UTC に直すと 10000 年になる時刻（9999 年末で負の offset など）が実際に現れるかを確かめる。現れないなら直さない。

  根拠: `internal/core/db.go:18`、B1-r1-F2。

- [ ] 一覧の日時が解釈できる時刻だけを集約することを公開形式に書く

  `docs/cli-contract.md:17` の「表示日時は既知 raw 値、不正 raw はそのまま、未知 null」は一覧にもかかる位置にある。一方、一覧の startedAt・lastAt は解釈できる時刻だけを集約するので、発言日時が不正な文字列だけのまとまりでは null を返す。詳細検索と show は不正な raw をそのまま返す。公開形式からは、一覧の null が元値なしか不正 raw かを区別できない。

  完了条件: `docs/cli-contract.md` の該当文が、一覧の日時は解釈できる時刻だけを集約することを書き分けている。

  根拠: `docs/cli-contract.md:17`、B2-r1-F2。

- [ ] show の親循環の診断を一度だけ出す

  親の循環を含む Codex 入力について、同じ入力・source の REF を show に複数渡すと、循環と無関係な REF でも同じ「unconfirmed cyclic parent」の警告が REF の数だけ stderr に繰り返される。同じ REF の重複指定でも起きる。stdout の結果は正しい。

  完了条件: show の一回の実行で、同じ診断が一度だけ出る。

  未決の問い: 既出の診断を覚えて一度だけ出すか、namespace ごとに一度出すか。

  やめる条件: まず、Codex の入力で親の記録が循環する会話が実際に作られるかを確かめる。作られないなら直さない。

  根拠: `cmd/somniloq/show.go:121-140`、`internal/core/session_relations.go:160`、A2-r1-F5、B2-r1-F5。

- [ ] 発言の保存で重複以外の制約違反をエラーにする

  発言の挿入は `INSERT OR IGNORE` で、結果の行数を見ない。SQLite の OR IGNORE は CHECK 制約違反の行も黙って捨てるので、membership が body・context・unresolved 以外の発言は保存されないまま成功扱いになり、同じ transaction で cursor が進む。次の差分 import でも拾われず、search や show でその発言が欠ける。今の adapter はこの 3 つのどれかを渡すので、adapter か schema の一方だけを変えたときに起きる。

  完了条件: 重複キー以外の制約違反がエラーとして transaction の持ち主に返る。

  手がかり: 衝突句を重複キー（input_id, identity, uuid）だけを対象にする。

  根拠: `internal/core/db_write.go:132-138`、B1-r1-F3。

- [ ] Cursor Agent の同じ session ID の複数 path で発言番号を重ねない

  Cursor Agent の走査は project の slug を問わず transcript を受理し、会話の本人は session ID だけから作る。番号は path ごとに 1 から振り、発言の ID は path と行から作るので、別の slug に同じ session ID の transcript があると、一つの REF に同じ番号の別々の発言が保存される。`show` で番号を指定すると 2 件が返り、詳細検索の REF と番号から元の発言を一件に特定できない。transcript を移した後も旧 path の履歴が DB に残る場合を含む。

  完了条件: 一つの REF の中で、同じ発言番号が別々の発言を指さない。

  未決の問い: 同じ本人に複数 path が来たとき、衝突として報告して旧本文を守るか、本人単位の正準列と番号を定めるか。どちらでも差分・full の両経路と、DB に残る別 path 由来の旧行との照合が要る。

  やめる条件: まず、Cursor Agent が同じ session ID の transcript を別の project ディレクトリに作る、または移すことがあるか（project の改名や移動のとき）を確かめる。ないなら直さない。

  根拠: `internal/ingest/cursoragent/adapter.go:24-53`、B1-r1-F5、B2-r1-F4、C4-r1-F3。

- [ ] Codex と Cursor Agent の走査を通常ファイルに限る

  JSONL 候補の走査はファイルの種類を見ない。Codex の sessions 配下や Cursor Agent の受理 path に `.jsonl` という名前の名前付きパイプがあると、import はエラーも出さず書き手を待って終わらない。その間 lock を持つので、同じ DB への別の import も拒否される。中断すれば DB は変わらない。わざと作らないと起きない。

  完了条件: 通常ファイルでない候補で import が止まらない。

  未決の問い: 走査の採用条件を通常ファイルに限るだけにするか、走査から open までの差し替えも防ぐために open 後にも種類を確かめるか。低優先度の「symlink と親参照を含むパスを実体どおりに解決する」が、Claude Code・Cursor Agent の走査を通常のファイルだけにする扱いを含むので、一緒に進めるか。

  根拠: `internal/ingest/scan.go:28`、`internal/ingest/codex/group.go:102-103`、`internal/ingest/process.go:82-83`、C1-r1-F1。

- [ ] UTF-8 で表せない Cursor Agent の session ID をエラーにする

  Cursor Agent の path から取る session ID が UTF-8 として正しいかを見ない。会話の本人を作る JSON 化は不正なバイトを置換文字に替えるので、無効なバイトだけが違う 2 つの session ID が同じ会話になり、別々の transcript の本文が一つの REF に番号も重なったまま混ざる。バイト列のファイル名を許す環境で、そうした名前を手で置いたときだけ起きる。

  完了条件: そうした path の候補が path 付きのエラーになり、別々の transcript が一つの REF にまとまらない。

  やめる条件: まず、Cursor Agent が UTF-8 で表せない session ディレクトリ名を作ることがあるか、対象の OS でそういう名前を作れるかを確かめる。どちらもないなら直さない。

  根拠: `internal/ingest/cursoragent/adapter.go:46-53`、`internal/ingest/ingest.go:108-114`、C1-r1-F5。

- [ ] lock を開けない I/O 失敗で import の終了コードを 1 にする

  DB の隣の lock ファイルが存在しないディレクトリを指す symlink だと、import は lock を開けずにエラーを出して止まる。import は 1 を返すが、共通の終了処理が「存在しない」エラーを 2 に変えるので、help が約束する 1 ではなく設定・引数エラーを意味する 2 になる。終了コードで分岐するスクリプトが誤って分類する。

  完了条件: この場合の import の終了コードが 1 になり、2 への変換は読み取りコマンドの DB 未存在に限られる。

  根拠: `cmd/somniloq/main.go:40-50`、`internal/core/operation_lock.go:23-25`、C1-r1-F6。

- [ ] Cursor Agent の走査で transcript を含み得ないディレクトリに入らない

  Cursor Agent の走査はどの深さのディレクトリにも入り、読めないサブディレクトリはエラーになる。projects 配下に agent-transcripts 以外の読めないディレクトリがあると、差分 import は毎回エラーで終了 1 になり、`--full` は Cursor Agent 入力を作り直せずに失敗する。無関係なエントリが多いと、その数に比例して走査も延びる。

  完了条件: 受理 path に届き得ない深さや名前のディレクトリを走査せず、そこが読めなくても import が失敗しない。

  手がかり: 受理 path の形の規則を葉用と枝用に写して書かず、同じ分け方から導く。

  やめる条件: まず、実際の Cursor Agent の projects 配下に、transcript を含み得ない読めないディレクトリができることがあるかを確かめる。できないなら直さない。

  根拠: `internal/ingest/cursoragent/adapter.go:18-22`、`internal/ingest/scan.go:14-43`、`internal/core/import.go:283-289`、C1-r1-F7、C4-r1-F8。

- [ ] 本文より先に処理された別ファイルの Claude Code のタイトルと agent 名を保存する

  タイトルや agent 名を持つ別ファイルが、本文を持つファイルより相対パスの辞書順で前に来ると、初回 import でも `--full` でもタイトルと agent 名が空になる。エラーも警告も出ず、`--full` でも回復しないので、検索のまとまりにタイトルが出ない。

  完了条件: この配置でも、タイトルと agent 名が保存される。

  手がかり: transaction の中で対象の本文の保存を終えてからタイトル・名前を適用するよう、書き込みの順を組み替える。

  やめる条件: まず、実際の Claude Code のログで、メタデータを持つ別ファイルが本文ファイルより先に処理される配置が生じるかを確かめる。生じないなら直さない。

  根拠: `internal/core/import_claude.go:147,158`、C2-r1-F2。

- [ ] Claude Code の型のない行と null の本文を未解析に数える

  JSON の null、`{}`、type が user で本文が null の行は、未解析に数えられず無視される。本文はないので失うものはないが、未解析件数と診断に出ず、壊れた行に気づけない。

  完了条件: これらの行が未解析件数と診断に出る。

  やめる条件: まず、Claude Code が型のない JSON 行や本文が null の行を書くことがあるかを確かめる。ないなら直さない。

  根拠: `internal/ingest/claudecode/jsonl.go:44,109`、C2-r1-F4。

- [ ] Codex の null の payload を未解析に数える

  payload が null の response_item 行は、未解析にならず無視される。配列の payload は未解析になる。本文はないので失うものはないが、未解析件数と診断に出ず、不正な行に気づけない。

  完了条件: payload が JSON object でない response_item 行が未解析件数と診断に出る。

  やめる条件: まず、Codex の rollout に payload が null の response_item 行が現れることがあるかを確かめる。ないなら直さない。

  根拠: `internal/ingest/codex/jsonl.go:106`、C3-r1-F3。

- [ ] 別 ID に替わったログの旧本文を、旧 ID の追記で消さない

  Claude Code のあるログファイルが別のセッション ID のログに入れ替わり、同じ回に旧 ID の会話が別のログファイルで追記されると、旧 ID の取込済み発言のうち入れ替わったファイル由来のものが通常 import で消え、発言番号も詰め直される。追記がなければ残る。

  完了条件: この手順の後も、旧 ID の取込済み発言が残る。

  手がかり: 保存行の元ファイルが今回もその会話の record を持つかで、保持を決める。

  根拠: `internal/core/import_claude.go:216`、C2-r1-F5。

- [ ] 欠落ログ由来の本文を残すとき、Claude Code の repository とタイトルを引き継ぐ

  同じ会話のログが複数あり、cwd やタイトルを持つ方だけが削除されて残った方に追記されると、通常 import で残した本文はそのままだが、会話の cwd とタイトルが空になり、開始時刻が残ったログの時刻に変わる。残した発言が project 指定の検索から外れ、まとまりのタイトルが消え、日時指定の結果も変わる。

  完了条件: この手順の後も cwd とタイトルが残り、日時範囲が残した本文から導かれる。

  やめる条件: まず、cwd を持つ record が一つもない Claude Code のログが実際にあるかを確かめる。ないなら直さない。

  根拠: `internal/core/import_claude.go:92`、C2-r1-F6。

- [ ] Claude Code の空行の追記で取り込み時刻を進めない

  会話の途中で git branch を切り替えた（または複数ファイルで異なるタイトルがある）会話のログに、本文のない行だけを追記すると、取り込み時刻が進む。本文もメタデータも変わっていない会話が、`--imported-since` の検索に新しく取り込まれたものとして含まれる。

  完了条件: この追記で取り込み時刻が変わらない。

  手がかり: 変更の有無を比べる前に、保存側と同じ規則（record の順で最後の空でない値）で値を作る。

  根拠: `internal/core/import_claude.go:269`、C2-r1-F7。

- [ ] 親の記録がない Codex rollout を親参照の競合にしない

  同じ会話 ID の rollout が複数あり、一方の最初の metadata だけが親 ID を持つと、通常・full とも `conflicting explicit parent references` で失敗する。通常 import ではその会話への追記が毎回取り込まれずエラーが出続け、full では選択入力全体の作り直しが失敗する。

  完了条件: 一方だけが親 ID を持つとき import が成功し、明示された親を採る。空でない親 ID どうしが違うときは今どおり競合にする。

  手がかり: `internal/core/import_codex.go:420-425` と同じ規則にする。

  やめる条件: まず、Codex が同じ本人 ID の rollout の一方だけに thread_spawn の source を書く形（resume など）を作ることがあるかを確かめる。ないなら直さない。

  根拠: `internal/ingest/codex/group.go:203`、C3-r1-F1。

- [ ] format gate でファイル列挙のエラーを失敗にする

  format gate はパイプでファイルを列挙するが、GitHub Actions の既定の shell は pipefail を付けないので、列挙が読めないディレクトリで失敗しても gate は成功する。その中の Go ファイルを確かめないまま通る。stderr に Permission denied は出る。わざと作らないと起きない。

  完了条件: ファイルの列挙が失敗すると、CI とローカル手順の format gate が失敗する。

  やめる条件: まず、GitHub Actions の既定の shell で、ファイル列挙のエラーが整形チェックの失敗にならないことを確かめる。失敗になるなら直さない。

  根拠: `.github/workflows/ci.yml:29`、`docs/verification.md:10`、D1-r1-F1。

- [ ] format gate の対象から gitignore されたローカルの一時コードを外す

  format gate のファイル列挙は .gitignore を見ず、`.tmp/` 配下の Go ファイルも整形確認の対象にする。go test と go vet の `./...` は `.` で始まるディレクトリを除くので、同じ gate の中で対象が食い違う。`.tmp/` に未整形の Go ファイルを置いたままローカルで gate を実行すると、無関係なファイル名で失敗し、原因の切り分けに手間がかかる。

  完了条件: `.tmp/` の Go ファイルで format gate が失敗しない。CI とローカル手順が同じ列挙を使う。

  未決の問い: 追跡ファイルの一覧（`git ls-files` 系）で列挙するか、`.tmp` を除外するか。

  根拠: `.github/workflows/ci.yml:29`、`docs/verification.md:10`、D1-r1-F2。

- [ ] ライセンス通知にファイル権限の説明を入れない

  libc 向けの抽出パターンが単語 permission にも一致し、ファイル権限を説明するコメントが通知に入っている。必要な通知は欠けないが、依存の更新時に差分が読みにくくなる。

  完了条件: 再生成した通知にファイル権限の説明が入らず、必要な項目は残る。

  根拠: `scripts/update-third-party-notices.py:33`、D1-r1-F3。

- [ ] 通知の再生成の失敗で既存の通知ファイルを欠けさせない

  通知の書き込みは既存ファイルを切り詰めてから書くので、書き込み中の失敗や中断で `THIRD-PARTY-NOTICES.txt` が空か途中までになる。スクリプトは異常終了し、git の差分で気づいて戻せる。

  完了条件: 書き込みが途中で止まっても、既存の通知ファイルが残る。

  手がかり: 同じディレクトリの一時ファイルに書いてから置き換える。

  根拠: `scripts/update-third-party-notices.py:126`、D1-r1-F4。

- [ ] 通知の生成で go.work の置換を使わない

  スクリプトは子プロセスの GOWORK を指定せず、置換があれば置換先のディレクトリからライセンス文を読み、見出しには置換前の版を書く。go-licenses も同じ workspace で解決する。gitignore された go.work で依存を別ライセンスのローカル fork に置換したまま再生成すると、公開版の版名で fork のライセンス文の通知がエラーなく作られる。

  完了条件: go.work があっても、通知が公開依存のソースから作られる。

  手がかり: 子プロセスの環境に `GOWORK=off` を加える。

  やめる条件: まず、go-licenses が go.work の置換に従って置換元のソースを読むかを確かめる。従わないなら直さない。

  根拠: `scripts/update-third-party-notices.py:40`、D1-r1-F6。

- [ ] 改行入りのモジュールキャッシュパスで通知の生成を止めない

  依存の Go ファイルの一覧を行で区切って読むので、パスに改行などの行区切りを含むと切れたパスになり、通知の生成・照合が Python の例外で止まる。わざと改行入りのパスを GOMODCACHE に設定したときだけ起きる。

  完了条件: 行区切りを含むパスでも、生成・照合が止まらない。

  手がかり: `go list -deps -json` の出力を JSON として読む。

  やめる条件: まず、Go と go-licenses が改行を含む GOMODCACHE を受け付けて、スクリプトのその箇所まで進むかを確かめる。手前で止まるなら直さない。

  根拠: `scripts/update-third-party-notices.py:58-63`、D1-r1-F8。

- [ ] 形式検証の作業場所を作れないときの終了コードを 2 にする

  検査スクリプトは作業場所（`.tmp` や一時ディレクトリ）を作れないと、TLC を起動する前に終了コード 1 で終わる。手順は 1 を検査結果、2 を起動・解析の異常に割り当てているので、終了コードだけを見る呼び出し元はモデルの違反と取り違えうる。

  完了条件: 作業場所や設定ファイルを作れないとき、終了コード 2 で終わる。

  根拠: `specs/import-concurrency/check.sh:12`、D2-r1-F1。

- [ ] 診断保持量の計測で負の差を巨大値にしない

  allocations モードが作る benchmark は保持量の差を符号なしのまま引くので、計測中に解放が起きて差が負になると約 1.8e19 bytes という値になり、その run の保持量は使えない。

  完了条件: 差が負のとき、巨大な正の値を報告しない。

  未決の問い: 負の差を 0 に丸めるか、負のまま報告するか。

  根拠: `cache/diagnostic-retention-measure.py:141`、D3-r1-F1。

- [ ] query plan を出す helper で走査のエラーを検査する

  Codex の owner 走査の plan helper は plan 行の読み取りエラーを捨て、走査後のエラーも確かめない。legacy show の helper の 2 つの EXPLAIN ループは走査後のエラーを確かめない。SQLite の走査が途中で止まると、欠けた plan を正常に出力し、記録者が完全な plan として索引の判断に使う。

  完了条件: plan の走査がエラーで止まると helper が失敗する。

  根拠: `cache/codex-owner-scan-eqp.go.txt:28`、`cache/legacy-show-measure.go.txt:104,113`、D3-r1-F2。

- [ ] 少量表示の対比較で出力の違いと RSS 超過を失敗にする

  show の性能計測 helper は子の終了値だけを検査し、出力の hash、total・count、peak RSS は記録するだけなので、両版の不一致や記録上の予算 512 MiB の超過でも成功する。違う仕事をした版や予算外の版の時間を、比較結果としてそのまま採ってしまう。

  完了条件: 対ごとに hash か件数が一致しないとき、または RSS が予算を超えたときに helper が失敗する。

  根拠: `cache/show-performance-measure.py:70`、D3-r1-F5。

#### コード改善

- [ ] 時刻引数の RFC3339 の検査を厳密にして一つにまとめる

  search・show と projects の時刻の読み取りは、時が 1 桁の表記（`2026-10-01T1:23:45Z`）や小数点がコンマの表記（`2026-10-01T01:23:45,1Z`）を受理する。見たとおりの時刻として解釈され結果は正しいが、RFC3339 を要求するという help・README と食い違い、形式の誤りに気づけない。わざと作らないと起きない。offset の範囲検査も同じ規則の写しが 2 か所にある。

  完了条件: これらの表記を search・show・projects が形式エラーにし、RFC3339 の構文検査が CLI と core から使う一つの関数にまとまっている。

  根拠: `cmd/somniloq/show.go:338,345-350`、`internal/core/duration.go:17,22-28`、A2-r1-F2。

- [ ] help の日別取得例を search の失敗で止まる形にする

  search と show の help にある POSIX sh の例は、search が失敗しても終了値 0 で終わる。例をそのまま自動実行に使い、DB の欠落、非対応の schema、設定の誤りなどで search が失敗すると、「その日の発言なし」と区別できず、空の日別記録を成功として扱う。2 つの help は同じ例を写しで持つ。

  完了条件: 2 つの help の例が README と同じく search の失敗で止まり、例は共有の一つの定数から出る。

  根拠: `cmd/somniloq/search.go:17`、`cmd/somniloq/show.go:16`、A2-r1-F3。

- [ ] 会話一覧の内部 API の imported-since の文字列比較を消す

  内部 API の会話一覧（ListSessions）は取り込み時刻の下限を文字列で比べるので、小数秒付きの下限より古い会話を返す。呼び出し元はテストだけで、今の CLI からは到達しない。同じ比較規則が検索側の時刻比較と 2 か所にあり、食い違っている。

  完了条件: 本番で使われていない文字列比較の条件がなくなり、imported-since の比較規則が検索側の一か所になる。本番の挙動は変わらない。

  未決の問い: 条件を消して、それを使うテストを検索側（SearchGroups）へ移すか、比較を正規化するだけ（1 行）にするか。

  根拠: `internal/core/db_sessions_projects.go:35,178-180`、B2-r1-F3。

- [ ] ページの続きの計算を一か所にまとめる

  hasMore と nextOffset の規則が、一覧のページ分けと show の件数を先に数える経路に写されている。今は同じ式で害はないが、片側だけを変えると食い違いうる。TSV の header もページのメタデータの欄を匿名の型に写している。

  完了条件: total・count・limit・offset からページ情報を作る小さな関数（またはメタデータ型）が一つあり、2 つの経路と、必要なら TSV の header がそれを使う。

  根拠: `cmd/somniloq/jsonout.go:52`、`cmd/somniloq/show.go:44`、`cmd/somniloq/format.go:13`、A2-r1-F11。

- [ ] 詳細検索の REF 解決で本文の集計をしない

  詳細検索の REF 解決は集計付きの解決を使い、本人と namespace 全体の会話について本文件数と本文バイト数を計算するが、どちらも使わない。会話が多く本文の多い Codex か Claude Code の入力で、本文の少ない REF を詳細検索するたびに、同じ入力・source の無関係な会話を含む全本文量に比例して待ちが延びる（show の同種測定で無関係本文 10,000 件あたり数十 ms）。

  完了条件: 詳細検索の REF 解決がメタデータだけの解決を使い、集計付きの解決との切り替え（`internal/core/session_relations.go:36,48-52,71-74`）がなくなる。

  手がかり: show は f9e2de6 で既に移っている。テストの比較は直す必要がある。

  根拠: `cmd/somniloq/session_resolution.go:11`、A2-r1-F6、B2-r1-F6。

- [ ] 本人本文の SQL 条件を一つにまとめる

  本人本文の条件式（membership が body で、Codex・Claude Code か sidechain でない）が 3 ファイル 6 か所に写され、MessageCount だけ欠けた形もある。今の adapter では利用者に見える食い違いはないが、条件を変えるときに更新漏れが起きうる。

  完了条件: 6 か所の SQL が一つの定数を参照する。alias の有無の違いも扱う。

  根拠: `internal/core/db_sessions_projects.go:59-60`、`internal/core/db_messages_summary.go:61,73`、`internal/core/search_groups.go:143,180`、B2-r1-F13。

- [ ] project の alias の一致規則を検索側の一つにまとめる

  alias の一致条件が、使われない project フィルタ経路（expandProject）と検索（searchProjects）に二重に書かれている。前者の製品の呼び出し元は projects だけで、そこは常に空の値を渡すので何も返さない。開発者がコメントを信じて前者だけを直すと、実行されない経路を直して検索が変わったと誤解する。

  完了条件: alias の一致条件が検索側の一か所になり、使われない経路と、一致しないときの再走査がなくなる。

  根拠: `cmd/somniloq/config.go:265,280,295`、`cmd/somniloq/filter.go:46`、`cmd/somniloq/projects.go:53`、A1-r1-F8。

- [ ] projects の日時フィルタから使われない project 条件を外す

  日時フィルタを組む関数は project と設定を受け取ってフィルタに入れるが、テスト以外の唯一の呼び出し元 projects は空の値を渡し、projects の一覧はその値を無視する。値を渡しても絞られず、関数名とコメントが約束する project の絞り込みが効かないことで開発者が誤解する。上の alias のタスクも同じ引数を外す。

  完了条件: 関数から使われない project と設定の引数、その代入、実装と食い違うコメントがなくなる。

  根拠: `cmd/somniloq/filter.go:12,17,46`、`cmd/somniloq/projects.go:53`、A2-r1-F10。

- [ ] Claude Code の title と agent name の未使用の更新関数を消す

  title と agent name を更新する 4 つの関数は session ID で対象を選び、取り込み時刻も書き換えるが、本番の呼び出し元はない。今の importer は会話の本人で更新し、取り込み時刻を触らない。Claude の子は root と同じ session ID を持ちうるので、今後これを再利用すると root と子の title・agent name が同じ値で上書きされ、検索結果に誤った title が出る。

  完了条件: 4 つの関数とそれだけを見るテストがなくなり、テスト fixture の title の設定が別の方法になる。

  根拠: `internal/core/db_write.go:141,152`、B1-r1-F10。

- [ ] 本番経路のない裸 ID の検索関数を消す

  裸の session ID で入力・source をまたいで検索する関数が、本番の呼び出し元なしに残る。最後の呼び出し元は 1314b54 で消えた。公開形式は完全な REF だけを受理する。開発者が公開契約にない SQL と専用テストを保守し続けるか、契約の一部と誤解する。

  完了条件: 関数と専用テストがなくなり、cmd のテスト用 REF の作り方が REF を組み立てる方式になる。

  根拠: `internal/core/db_sessions_projects.go:261`、B2-r1-F14。

- [ ] 呼び出し元のない Claude Code の ExtractText を消す

  Claude Code の ExtractText は text block の抽出と連結を呼ぶだけで、リポジトリ内（テストを含む）に呼び出し元がない。発言の解析は同じ連結を自分で行う。ContentBlock のコメントは ExtractText を入口のように書く。開発者が使われない入口を直して本文の振る舞いを直したと誤解する。

  完了条件: 関数がなくなり、ContentBlock のコメントが ExtractTextBlocks に合う。

  根拠: `internal/ingest/claudecode/jsonl.go:104`、C2-r1-F14。

- [ ] source の登録表に import の実行方法を持たせる

  import は adapter を 3 つの型で順に判定し、どれにも当たらないと何もせず次へ進む。adapter の作成関数の戻り値の型を変えるか、新しい source を登録表にだけ足すと、その source は取り込まれないまま import が成功として 0 件を表示し、利用者は検索に履歴が出ないことで後から気づく。

  完了条件: 登録表の各項目が source ごとの実行関数を持ち、型の判定と、当たらないときの素通りがなくなる。

  根拠: `internal/core/import.go:55`、C1-r1-F9。

- [ ] 入力の作り直しで消す表と順序を一つにまとめる

  発言・会話・取り込み状態を消す表と順序が、3 つの source の full と、本番の呼び出し元がない DeleteInputs の 4 か所にある。新しい保存表を足すか順序を変えるときに一部だけを直すと、ある source の full だけが作り直したはずの入力に古い行を残すか、順序違いの FK エラーで失敗する。

  完了条件: 既存の transaction を受け取る入力単位の削除関数が一つあり、3 つの full と DeleteInputs（またはテスト）がそれを使う。

  根拠: `internal/core/import_claude.go:108-113`、`internal/core/import_codex.go:250-255`、`internal/core/import.go:300-304`、`internal/core/db_write.go:182-199`、B1-r1-F9、C4-r1-F12。

- [ ] Cursor Agent の発言番号に含める行の判定を一つにする

  Cursor Agent の再開時に番号を数え直す処理と保存の処理が、番号に含める行の判定（role、正規化、空でない本文）を別々に持つ。今は同じ結果だが、保存側だけを変えると、追記後の差分 import と full で同じ発言に違う番号が付き、要件の番号一致が崩れる。

  完了条件: 一行を分類して本文の有無を返す関数が一つあり、再開と保存の両方がそれを使う。

  根拠: `internal/ingest/cursoragent/adapter.go:63,93`、C4-r1-F10。

- [ ] Codex の番号と未解決の診断を一か所で作る

  Codex の行処理は暫定の番号と未解決の診断を作るが、どちらも製品の経路では使われず、番号は後の正規化で上書きされる。core は同じ診断の文言を差分と full の 2 か所で別に作り、診断を上限に足す順序も経路で違う。同じ会話に壊れた行と ordinal 欠落の本文があると、通常と full で診断一覧の項目と順序が変わり、上限 5 件を超えると片方でしか見えない診断がある。取り込み結果は同じ。

  完了条件: 行処理の暫定の番号と診断がなくなり、診断の生成と順序が一か所にまとまり、通常と full で同じ診断一覧が出る。

  根拠: `internal/ingest/codex/adapter.go:105`、`internal/core/import_codex.go:285-289,375-379`、C3-r1-F12。

- [ ] Cursor Agent の transcript path の規則を一つにする

  走査の path 判定と、取り込み時の session ID の抽出が、transcript path の末尾の規則（agent-transcripts の位置、空でない ID、ID ディレクトリ名と basename の一致）を別々に持つ。片方だけを変えると、走査だけ広げたときは `--full` がその path のエラーで入力全体を取り消し、抽出だけ広げたときは新しい形の transcript がエラーなく取り込まれない。

  完了条件: 末尾の受理条件と ID の導出が一つの関数になり、走査の判定は深さの検査とその関数の呼び出しになる。

  根拠: `internal/ingest/cursoragent/adapter.go:24,46`、C4-r1-F11。

- [ ] Cursor Agent の cursor に、実際に読んだ範囲のサイズを保存する（追記の場合）

  Cursor Agent は取り込み前に測ったサイズを cursor に保存し、読み取り位置は後から開いて読んだ範囲から作る。測った後に追記が入ると位置がサイズを超え、次の import で、追記が止まっていてもそのファイルを取り込んだと数える。本文は正しく取り込まれる。Cursor Agent の書き込み中に import したときに偶然重なって起きる。Claude Code と Codex は読んだデータの長さを保存している。

  完了条件: 保存するサイズが実際に読んだ範囲になり、測ったサイズの受け渡しの引数がなくなる。

  根拠: `internal/core/import.go:216,257,313`、`internal/ingest/process.go:116,153`、C1-r1-F4。

- [ ] Cursor Agent の cursor のサイズと解析した範囲を揃える（短くなった場合）

  サイズを測った後に transcript が一時的に短くなると、full は短い内容で入力全体を置き換え、差分は残りを読めないまま元のサイズを保存する。その後元のサイズに戻ると skip され、発言が欠けたままになる。import は成功と報告する。わざと作らないと起きない。上の追記の場合と同じく、読んだ範囲のサイズを保存すれば解ける。

  完了条件: 一時的に短くなって元のサイズに戻った後、通常 import が残りを取り込む。

  根拠: `internal/core/import.go:226,257,313`、C4-r1-F6。

- [ ] Codex の差分 import の診断を出会った順にする

  通常 import は、未解決の発言の診断を、壊れた行の診断より先に上限 5 件へ足す。ordinal のない発言が 5 件以上ある rollout に壊れた行もあると、前にある壊れた行の位置が stderr に出ず、利用者はどこが壊れているか探せない。full は逆の順に足す。取り込み結果のコメントは出会った順と述べる。保存内容は正しい。

  完了条件: 差分と full で診断が物理行の順に並び、上限で捨てられるのが後ろの診断になる。

  未決の問い: 未解決の診断と壊れた行の診断を物理行の順に一つの列にまとめてから上限を掛けるか、順序を full に揃えるだけ（数行）にするか。上の「Codex の番号と未解決の診断を一か所で作る」と同じ診断の写しに触れる。

  根拠: `internal/core/import_codex.go:180-186,375-381`、`internal/core/import.go:24-26,191-200`、`internal/ingest/codex/adapter.go:104`、C1-r1-F3。

- [ ] subagents という名の project の root ログを子ログとして読まない

  Claude Code の projects root の直下に subagents という名前の project ディレクトリがあると、その中の root ログは root として列挙されるが、子ログとして解釈されて本文が取り込まれない。import の要約に未解析行の件数と agentId 不一致の診断が出るので気づける。root と子の配置の規則が、走査とスナップショット作成の 2 か所に別の形で書かれている。わざと作らないと起きない。

  完了条件: その root ログの本文が取り込まれ、root と子の分類が projects root からの相対階層による一つの判定にまとまる。

  根拠: `internal/ingest/claudecode/adapter.go:44-65`、`internal/ingest/claudecode/snapshot.go:52-57`、C2-r1-F3。

- [ ] Claude Code の本文と親子証拠を一度の decode から取り出す

  Claude Code の会話 record ごとに、本文の抽出と親子証拠の抽出が同じ message を別々に decode する。import のたびに decode と一時割り当てが約 2 倍になる（定数倍）。

  完了条件: 親子証拠の抽出が本文抽出の decode 結果を使い、再 decode がなくなる。

  根拠: `internal/ingest/claudecode/jsonl.go:81-86,115-118`、`internal/ingest/claudecode/snapshot.go:118-121`、C2-r1-F12。

- [ ] 保存する本文のない Codex rollout に cursor を作らない

  本文が空白だけ、または画像などの非テキストだけの発言を持つ rollout は、保存する本文がないのに発言 0 件の会話行と cursor が保存され、一覧に発言 0 件・日時なしの会話が出る。metadata だけの rollout は会話行も cursor も保存されないので、扱いが違って見える。本文は失われない。

  完了条件: cursor を付ける条件が収集した発言の有無から決まり、本文の有無を別に持つ状態がなくなる。

  根拠: `internal/ingest/codex/adapter.go:93-106`、`internal/ingest/codex/group.go:166-176`、`internal/ingest/persist.go:15`、C3-r1-F2。

- [ ] Cursor Agent の turn_ended 行を発言として扱わない

  Cursor Agent の行の読み取りは type を持たず、role だけで発言かを判定する。turn_ended の行に既知の role と本文が付くと発言として保存され、会話本文でないイベントが show・search に出て、以後の発言番号が一つずつずれる。Cursor Agent の形式が変わったときに起きる。

  完了条件: type が turn_ended の行は role と本文があっても発言にならず、その判定を再開と保存の処理で共有する。

  根拠: `internal/ingest/cursoragent/jsonl.go:15-18`、`internal/ingest/cursoragent/adapter.go:77-84,99-113`、C4-r1-F4。

- [ ] go-licenses の版を一か所で持つ

  go-licenses の版が CI、`docs/verification.md`、`docs/release.md` の install 手順と、スクリプトの通知ヘッダーの 4 か所に書かれ、スクリプトは PATH 上の go-licenses を版を確かめずに実行する。一部だけを更新したときや、PATH で先に見つかる版が違うときに、ヘッダーの版の記録が実際と食い違う。

  完了条件: 版がスクリプトの一か所にあり、スクリプトがその版の実行ファイルでヘッダーを作り、CI と文書はスクリプトを呼ぶ。

  根拠: `.github/workflows/ci.yml:42`、`docs/verification.md:17`、`docs/release.md:28`、`scripts/update-third-party-notices.py:111`、D1-r1-F10。

- [ ] 形式検証の必須 coverage ラベルを一か所で持つ

  必須の経過ラベルが TLA+ の Coverage と check.sh のループに別々に書かれ、check.sh は Coverage の違反を一般の違反から除く。TLA+ にだけラベルを足すと、その経過に届かなくても検査が合格する。今は 2 つの一覧が一致している。

  完了条件: check.sh が一覧を一度だけ定義し、生成する設定の CONSTANTS で TLA+ に渡す。

  根拠: `specs/import-concurrency/ImportConcurrency.tla:267`、`specs/import-concurrency/check.sh:50,67-68`、D2-r1-F5。

- [ ] 計測 helper の追記モードが失敗した後も元の入力から測る

  2 つの計測 helper の measure は、追記モードで原本のログを書き換え、元に戻すのはループが正常に終わった後だけ。途中で例外や中断が起きると追記済みのファイルが残り、次の measure はそれを原本として読んで件数不一致で止まる。prepare からやり直すまで計測できない。

  完了条件: 追記モードが途中で止まった後に measure だけを再実行しても、元の入力から計測する。

  未決の問い: 復元を確実にするか、各モードの入力を固定の原本から作り直すか。

  根拠: `cache/diagnostic-retention-measure.py:84,98`、`cache/claude-import-memory-measure.py:74,91`、D3-r1-F4。

- [ ] 計測 helper の prepare と measure の件数を一つの値にする

  Claude import のメモリ計測 helper の prepare は引数の件数だけ fixture を上書きし、余分なファイルを消さない。measure は期待する出力に 32 件を固定で持つ。32 以外を渡すと、新しい作業場所では件数不一致で止まり、以前 32 件で準備した場所では指定と違う 32 件のまま計測が通る。

  完了条件: 件数が一つの値になり、prepare と measure の両方がそれを使う。

  未決の問い: 固定の 32 にする（引数をなくす）か、件数を measure に引き継ぐか。

  根拠: `cache/claude-import-memory-measure.py:55`、D3-r1-F6。

- [ ] legacy show の計測 helper の count SQL を一つにする

  plan の確認（EXPLAIN）と実測が、同じ count SQL を別々に組み立てている。今は一致しているが、片方だけを変えると食い違う。

  完了条件: count SQL を一度だけ組み立てて、EXPLAIN と実行の両方に渡す。

  根拠: `cache/legacy-show-measure.go.txt:108,120`、D3-r1-F10。

#### 性能改善

- [ ] 日時付き show の少量ページでページ外の本文を読まない

  `--since` か `--until` を付けた show は、表示する件数にかかわらず、選んだ会話の全本文と blocks を読んで decode してから、期間とページを切り出す。待ち時間とメモリが表示件数ではなく選んだ会話の全本文の量に比例し、既存の測定では 2,000 件・16 MB で少量取得の約 3 倍の時間と RSS になる。普通の使い方で起きる。

  完了条件: 日時付き show で、ページに残る発言だけ本文と blocks を読む。契約は変えない。

  未決の問い: 日時ありと日時なしのページ経路を一本にまとめるか。まとめれば分岐が減る可能性があるが、二段の取得でクエリと分岐が増える面もあり、直し方を詰めて決める。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `cmd/somniloq/show.go:119,192-206,227`、`internal/core/db_messages_summary.go:70-106`、A2-r1-F7。

- [ ] show の子孫展開で、既に選んだ REF の部分木を展開し直さない

  show は REF ごとに全子孫を新しく展開し、重複の除去は展開の後に行う。長い親子の鎖の REF をすべて渡して `--descendants` を付けると、展開とコピーが REF 数の二乗の半分に増える。`--descendants` が子孫を含めるので、普通は全 REF を並べる理由はない。

  完了条件: 既に選ばれた REF は子孫を展開せず、検証だけ行う。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `cmd/somniloq/show.go:125-150`、`internal/core/session_relations.go:184-196`、A2-r1-F9。

- [ ] 長い親チェーンの関係解決を二次時間にしない

  関係の構築は、循環の検出と Codex のまとまりの根の算出の両方で、会話ごとに親チェーンを終端までたどり、途中の結果を再利用しない。subagent が subagent を起こし続けた長い直列の親チェーンがある Codex 入力で、search や show の関係解決の時間がチェーンの長さの二乗で増える。

  完了条件: 訪問中・処理済みの印と根の到達結果を再利用し、チェーンを一度ずつたどる探索になる。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/core/session_relations.go:99,107-121,133-137`、B2-r1-F12。

- [ ] 一覧検索で、候補を含むまとまりの日時だけを読む

  一覧検索は候補の選択より前に、DB 全体の本文行を絞らず走査して全会話の最初と最後の時刻を求める。`--input` や `--project` で小さな範囲に絞っても、待ち時間が DB 全体の発言量に比例する。普通の使い方で起きる。

  完了条件: 会話のメタデータからまとまりを先に求め、候補を含むまとまりのメンバーだけ時刻を読む。契約は変えない。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/core/search_groups.go:138-162,210-229,295`、B2-r1-F8。

- [ ] active 以外の一覧検索で、期間外のまとまりの本文を読まない

  パターン付きで time-mode が active 以外の一覧検索は、まとまりの期間判定より前に、選んだ候補の全期間の本文を読んで照合する。判定に要る時刻は本文を読む前に揃っている。何年分もの履歴がある DB で短い期間を指定しても、待ち時間とメモリが候補全体の本文量に比例する。

  完了条件: 時刻からまとまりの期間判定を先に行い、残ったまとまりの候補だけ本文を読む。契約は変えない。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/core/search_groups.go:215,231-240,281-292`、B2-r1-F9。

- [ ] パターンのない active 一覧で本文を読まず、発言の有無だけを問う

  パターンなし・active・期間ありの一覧検索は、候補に期間内の発言が 1 件あるかだけを知るために、期間内の全発言の本文をメモリに読む。ピークメモリが期間内の本文の bytes に比例する（待ち時間の次数は変わらない見込み）。

  完了条件: この経路で本文を返さず、候補ごとの発言の有無だけを問い合わせる。

  未決の問い: 有無を問うクエリで本人本文の条件の写しが増えうる。コード改善の「本人本文の SQL 条件を一つにまとめる」と合わせて共通化するか。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/core/search_groups.go:169-206,231,281-282,299`、B2-r1-F10。

- [ ] Cursor Agent の取り込みで会話行の upsert を一度にする

  Cursor Agent の取り込みは、受理した発言ごとに同じ内容の会話行の upsert を実行する。2 回目以降は取り込み時刻を同じ値で上書きするだけで結果を変えない。発言の数だけ SQL 文がおよそ倍になる（定数倍）。普通の使い方で起きる。

  完了条件: ファイル内の最初の受理 record のときだけ会話行を upsert し、以降は発言の挿入だけになる。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/ingest/cursoragent/jsonl.go:37`、`internal/ingest/cursoragent/adapter.go:93`、C4-r1-F9。

- [ ] Codex の rollout 全体をバイト配列に確保しない

  Codex の取り込みは rollout ごとに全 bytes を確保し、prefix の hash、行の処理、全体の hash に使う。巨大な tool 出力などで大きい rollout を取り込むと、一時メモリが保存する本文量ではなく最大の rollout の bytes に比例して増える。

  完了条件: 行を流しながら全体と旧 prefix の hash を求め、rollout 全体を一度に確保しない。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/ingest/codex/group.go:150,184`、`internal/ingest/snapshot_diagnostics.go`、C3-r1-F11。

- [ ] Cursor Agent の差分 import で処理済みの先頭を再解析しない

  Cursor Agent の差分 import は追記のたびに、ファイル先頭から前回の位置までの全行を decode・正規化して行番号と本文番号を数え直す。追記量ではなく transcript 全体の bytes に比例して解析し、追記を繰り返すと累積の作業は追記回数の二乗で増える。普通の使い方で起きる。

  完了条件: 差分 import が処理済みの先頭を解析し直さずに番号を続けられる。

  未決の問い: 行数と本文数を cursor と一緒に保存するか、DB から引くか。どちらも取り込み状態の形や ingest と core の境界に及び、旧 cursor の扱いも要りうる。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `internal/ingest/cursoragent/adapter.go:63-91`、`internal/core/import.go:229-230`、C4-r1-F7。

- [ ] 通知の生成で、複数ターゲットが共有する Go ファイルを一度だけ走査する

  通知の生成は 6 つのターゲットそれぞれで Go ファイルを列挙し、同じファイルが現れるたびに全文を読んで正規表現で走査する。2 回目以降の走査は結果を変えない。通知の生成・照合（CI の `--check` を含む）のたびに起きる。

  完了条件: 走査済みのパスを記録し、2 回目以降を飛ばす。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `scripts/update-third-party-notices.py:58-63`、D1-r1-F9。

- [ ] 形式検証で、2 ファイルを読む前からファイル順を分けない

  TLA+ のモデルは初期状態でファイル順の両方の値を選ぶが、その値を読むのは両 path が未処理のときだけなので、片方を列挙する前の状態が 2 通りに増える。形式検証を実行するたびに 12 の設定すべてで、探索時間が 2 倍以下の定数倍だけ延びる。

  完了条件: 順序を両 path の初回の列挙時に選ぶ。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `specs/import-concurrency/ImportConcurrency.tla:6,30,50`、D2-r1-F4。

- [ ] 検索の計測 helper で出力の上限を読み込む前に確かめる

  検索の計測 helper は出力ファイル全体を読んでから 256 MiB の上限と比べるので、上限を超える出力も全量をメモリに読んでから拒否し、メモリ不足なら MemoryError で止まる。比較対象が 256 MiB を超える出力をしたときだけ起きる。

  完了条件: 読み込む前にファイルサイズを確かめる。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `cache/search-line-measure.py:52`、D3-r1-F8。

- [ ] Codex の計測 helper の等値確認を逐次 hash にする

  Codex の owner 走査の計測 helper は、等値確認で各テーブルの全行、ソートキー、全体の repr、bytes を同時にメモリに持つ。数万件の本文を保存した DB で、各 run 後の検証のメモリと時間が保存行数に比例して増える。CLI の計時には入らない。

  完了条件: 順序付きの行を逐次 hash する。

  やめる条件: まず、該当する操作の時間を変更前後で測る（手順は `~/.agents/skills/improve-performance/SKILL.md` に従う）。測って改善効果がない、または読みやすさが悪化するなら直さない。

  根拠: `cache/codex-owner-scan-measure.py:10`、D3-r1-F9。

### 低優先度

- [ ] 大文字小文字だけが違うパスの表記を揃えるかを決める

  「大文字小文字だけが違う同じパスを、設定エラーにする」では、`--input` の表記違いで入力を選べない問題が残る。直すには実体の表記を OS に問い合わせて揃える（macOS なら `F_GETPATH` など）必要があり、表記が変わる既存の入力は REF が変わる。下の「symlink と親参照を含むパスを実体どおりに解決する」と同じく、パスの正規化と REF の安定性に関わる。

  完了条件: やるか、やるなら symlink のタスクと一緒に設計するかを決める。

- [ ] symlink と親参照を含むパスを実体どおりに解決する

  設定の入力 root・DB パスに symlink 直後の `..` があると、字句正規化が指定と異なる実体を選ぶ。`internal/core/input.go` で絶対・相対パスが指定した実体へ解決され、実体 root の直接指定と入力 identity・重複除外が一致することを確認する。

  関連して、入力 root の中にある、root の外を指す symlink の扱いも決める。今は Claude Code・Cursor Agent の走査がリンク先の会話をこの入力の履歴として保存し、両方を入力に登録していれば同じログが二重に出る（`internal/ingest/claudecode/adapter.go:55`、`internal/ingest/cursoragent/adapter.go:18`）。利用者は「たどらない（通常のファイルだけを対象にする）」でよいとしたが、このタスクに着手するときに合わせて検討する。通常のファイルだけにすれば、`.jsonl` という名前の名前付きパイプで import が止まる問題も一緒に解ける。
