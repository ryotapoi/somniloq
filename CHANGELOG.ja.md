# 変更履歴

[English](CHANGELOG.md) · 日本語

## v0.16.6 — 2026-12-26

### 修正

- 保存済みの Codex のログが 1 つでも消えていると、差分 import のたびに Codex のログをすべて解析し直していた。変わっていないログは読み飛ばすようにした。消えたログの保存済みの履歴は残る。これに伴い、変わっていないログどうしの食い違いを、無関係なログが消えている間だけ exit 1 で報告することもなくなった。
- 値を取るフラグに空の値を渡すと、すべて exit 2 で拒否するようにした。`config init --output=` は、これまで既定の場所に設定ファイルを作っていた。
- 不明なコマンドやフラグの誤りなど、CLI のすべての診断で制御文字をエスケープし、1 件を 1 行に収めるようにした。

### 変更

- README を、目的・導入・クイックスタートに絞った。フラグと出力形式は `somniloq <command> --help` で確認する。

## v0.16.5 — 2026-12-17

### 変更

- 配布するバイナリの挙動は v0.16.4 と同じである。変更はリポジトリの検査と文書だけである。規約の検査はホストの build だけで動かし、これまで誤りを起こさなかった検査をいくつか消した。形式検証はモデルが変わったときに実行する。ingest で `os` のファイルを書き換える関数を、lint がより広く禁止する。Cursor の設定ファイルを消した。

## v0.16.4 — 2026-12-13

### 変更

- 配布するバイナリの挙動は v0.16.3 と同じである。変更はリポジトリの検査と文書だけである。CI が CLI の面、設定の扱い、テストの分離、ingest の契約を検査する。Go のコメント上限はすべてのファイルで 0 になった。残っていた決定記録は消し、経緯は Git 履歴に置く。

## v0.16.3 — 2026-12-13

### 修正

- Codex の `import --full` が、書き込み transaction を開く前に repository を解決するようにした。full import 中に `git` を実行しながら SQLite の書き込み lock を持つことがなくなり、ほかの接続が `SQLITE_BUSY` で失敗しにくくなった。

### 変更

- そのほかは配布するバイナリの挙動ではなく、リポジトリの検査と文書の変更である。CI が import の並行処理のモデルを検査し、コメント上限を基準の commit と比べる。source ごとの規則を 1 つの表に集めた。superseded の決定記録をさらに 5 件消した。`scripts/verify.sh` は `VERIFY_BASE` を必要とする。

## v0.16.2 — 2026-12-13

### 変更

- 配布するバイナリの挙動は v0.16.1 と同じ。リポジトリの検査と文書だけを変えた。`scripts/verify.sh` が版を固定した golangci-lint を走らせ、source を読む検査が型情報で判定し、Go のコメント行数をファイルごとに制限し、superseded の決定記録 21 件を消した。

## v0.16.1 — 2026-12-12

### 修正

- `search --project ""` を、値を必要とする他の flag と同じく拒否するようにした。以前は project の絞り込みが外れ、すべての project を検索していた。

### 変更

- README に `projects --short`、`show --tail`、`search --project` と `--day-boundary` の説明を足した。

## v0.16.0 — 2026-12-09

### 修正

- `--config` と `config init --output` に加え、設定ファイル内の入力 root と DB パスでも、symlink を解決した後に `..` を当てるようにした。`link/../inputs` は OS が開くディレクトリを指し、root を直接書いた入力と symlink 経由で書いた入力で identity が一致する。
- Claude Code の走査を通常のログファイルに限り、各入力 root 内のシンボリックリンクと名前付きパイプを除外するようにした（[README](README.ja.md#コマンド)）。シンボリックリンク経由でのみ取り込んだ履歴は、通常 import では残り、`import --full` で消える。`*.jsonl` という名前の名前付きパイプで `import` が止まることはなくなった。
- `search` が発言日時を `show` と同じく時点で比較する。UTC にすると年が 5 桁になる値（例 `9999-12-31T23:30:00-02:00`）で期間条件の判定が逆になることはなくなった。未知の `--time-mode` は CLI に加えて core でも拒否する。
- `search` は REF を再解析せず保存済みの入力 ID で候補を引き、会話の関係も入力ごとに解決する。非正規形の identity が複数の入力にあっても、セッションが消えたり入力をまたいで混ざったりしない。
- Codex の新規 rollout に不正な行しかない場合でも、`import` が終了コード 1 で止まらず、同じ会話の別 rollout への追記を取り込める。
- メタデータだけの Codex rollout が消えた後に同じ会話の別 rollout へ追記しても、保存済みの作業ディレクトリ・ブランチ・版・リポジトリを保つ。
- `search` の不正なパターンのエラーと `import` のファイル・解析の診断で、制御文字と Unicode の行・段落区切りをエスケープし、診断が 1 行に収まる。
- 詳細 `search` は照合の前に DB の snapshot を手放すため、照合中に並行する `import` が `SQLITE_BUSY` で失敗しにくくなった。詳細検索は照合が終わるまで対象の本文をメモリに保持し、一覧検索は照合が終わるまで読み取り lock を保持する。詳細は[要件](docs/requirements.md)を参照。

### 変更

- 詳細 `search` は要求されたページの分だけ出力データを作り、`--format json` を逐次書き出す。出力の bytes は変わらない。
- パターン付き一覧 `search` は候補の本文を保持せず 1 行ずつ照合し、会話が条件を満たした時点で残りのパターンの評価を打ち切る。
- Codex の全件取り込みは、最初に失敗した rollout の所有者が決まった時点で打ち切り、保存済みの履歴を保つ。
- [出力契約](docs/cli-contract.md#出力)に、Codex の帰属不明（ordinal のない）発言の診断は保存された会話全体の状態から選ぶため、通常 import を重ねても同じ行が繰り返し出うることを記載した。
- Codex の取り込み内部を整理した。正規化済みの発言を直接返し、`session_meta` の decode を 1 回にし、未使用の関数を削除した。

## v0.15.1 — 2026-12-08

### 修正

- 旧版では、1 つの Claude Code ログ内の別々の会話に同じ ID の Agent/Task 呼び出しと結果があると、誤った直接親が保存されることがある。通常 import は親の元ログが削除されても保存済みの親を保持するため、元ログがすべて残っていれば該当入力を `import --full` で再構築して修正できる（元ログが欠けていると、その履歴は消える）。
- Codex と Cursor Agent のログ走査でシンボリックリンクを除外するようにした（[README](README.ja.md#コマンド)）。
- Claude Code で、ログが欠けている間に同じ会話の別のログが変わった場合、すべてのログが戻れば、通常 import で発言番号が新規取り込みと揃う。欠けたままのログの発言は保存済みの番号を保つ。
- Claude Code のログに空行を追記しても、保存する本文とメタデータが同じなら、会話の取り込み時刻は変わらない。
- Claude Code で、名前が `subagents` のプロジェクト直下のログを取り込めるようにした。通常 import は取りこぼした発言を復元し、旧版が誤って子会話に保存した発言も保持する。その旧コピーを消すには、元ログがすべて残っていることを確かめて該当入力を `import --full` で再構築する。
- Cursor Agent は、同じ入力内で同じ session ID の transcript パスが競合すると報告する。保存済みパスとの競合も対象になる。通常 import は競合した会話を保って他の会話を処理し、`--full` で競合があれば入力全体を変更しない。旧版で混ざった履歴を直すには、元ログをバックアップし、該当会話の取り込み済み transcript を入力内に 1 つだけ残して `import --full` で再構築する。
- Cursor Agent は UTF-8 として不正な session ID を拒否し、transcript の配置と無関係なディレクトリを走査から外す。
- Cursor Agent は実際に読んだ transcript のサイズを記録する。取り込み中の追記まで読んだ場合も、次回に変更がなければ、その transcript をスキップする。
- Cursor Agent は `turn_ended` を発言として保存しない。旧版が保存したイベントは通常 import で残り、新しい発言は保存済みの末尾の番号から続く。元ログがすべて残っていれば、該当入力を `import --full` で再構築して旧イベントを除き、発言番号を振り直せる。
- Codex は保存対象の発言がない rollout から空の会話や取り込み位置を作らない。旧版の取り込み位置は rollout を読み直すまで残ることがある。`import --full` が成功すると現存ログから取り込み位置を作り直す。通常 import は書きかけの末尾行を診断し、その rollout の保存済み発言と取り込み位置を保つ。
- Codex の通常 import と `--full` は、最も早い行診断を、rollout の相対パスと行番号の順に表示する。
- DB の制約で発言を保存できない場合は import エラーを報告し、該当する取り込み位置を更新しない。
- import の lock ファイルを開けない場合、`import` は終了コード 1 を返す。
- `--config` と `config init --output` は、シンボリックリンク直後の `..` をファイルシステムと同じ順で解決する。`config init` は末尾が `/`・`.`・`..` の出力先をディレクトリ作成前に拒否し、作成後の設定ディレクトリと同じ実体になる DB パスも拒否する。設定ファイルは書き終えてから公開し、既存ファイルは上書きしない。
- 読み取りコマンドは DB を開くときに一貫した schema を読み、同時に schema が更新されても有効な DB を拒否しなくなった。
- `search`・`show`・`projects` の RFC3339 条件で、時が 1 桁の値と秒の小数点にカンマを使う値を拒否する。`search` と `projects` は UTC 換算で 0000〜9999 年を外れる境界を拒否する。日付だけの `--until` では翌日の境界が対象になる。`projects` は明示した空の `--since`・`--until` も拒否する。

### 変更

- import のヘルプと[出力形式](docs/cli-contract.md#出力)に、`imported` は処理が正常に完了したファイル数で、DB への書き込みが不要だったファイルも含むことを明記した。
- 一覧の日時は解釈できる発言日時から求め、該当する時刻がなければ null になることを[出力形式](docs/cli-contract.md#出力)に明記した。詳細検索と `show` は不正な値も含め発言日時の元の文字列を返す。
- Codex の会話に本文行を一つも解析できない rollout があっても、別の rollout から本文を読めれば `import --full` で会話を再構築できることを[要件](docs/requirements.md)に明記した。再構築が成功すると、壊れた rollout から保存していた発言は消える。その履歴が必要なら、壊れる前の元ログを保存しておく。
- `search --help` と `show --help` の日次メッセージ取得例は、検索に失敗した場合に検索の終了コードで停止する。
- 同梱のサードパーティ通知から、誤って含めていた Windows libc のファイル権限に関するコメントを除いた。
- 詳細検索が会話の関係をメタデータから解決するようになり、長い親子関係を解決する作業量が減った。`show --descendants` は、先に指定した REF ですでに選択した枝を再走査しない。
- 期間で絞った `show` は出力対象の本文だけをデコードする。`search` の絞り込み付き一覧は候補を含むまとまりの日時だけを読み、パターン付きの `started`・`last`・`overlap` では期間外のまとまりの本文を読まない。パターンなしの `active` で期間を指定した場合は本文を読まずに発言の有無を調べる。
- Claude Code は直接親の照合に解析済みの内容を再利用する。Codex は大きな rollout を逐次処理してピークメモリを抑える。Cursor Agent は会話行の更新を transcript ごとに 1 回にし、差分取り込みで処理済み行の再解析を省く。

## v0.15.0 — 2026-12-04

### 変更（互換性のない変更）

- `migrate` コマンドを廃止した。以前の版の DB を専用コマンドでコピーする方法はなくなった。
- 新しい DB は schema revision 2 を使う。`search`・`show`・`import --full` は v0.14 の DB を終了 2 で拒否し、同じ設定で先に `somniloq import` を実行するよう案内する。その差分 import が DB を一度だけ更新する。以前の移行で保存した旧履歴があれば、import は先に DB を `<db>.pre-v0.15.0` にコピーし、そのパスが既にあれば停止する。Claude Code・Codex・Cursor Agent の旧履歴は、source ごとの予約入力に属する通常の会話になり、発言番号を保ち、各発言の本文を 1 つの block として返す。発言のない旧会話は消える。
- 旧 REF（`slq1:legacy:...`）は拒否する。更新後に `search` が返す REF を使う。
- `show` は `provenance` を返さなくなった。TSV は列が 1 つ減る。
- `search` の一覧で、旧履歴から変換した会話の `input` は null になる。`import --full` はこれらの会話を消さない。
- import のロックのメッセージを「another import is running for this database」に変えた。

## v0.14.9 — 2026-12-03

### 修正

- Codex の通常 import は、別の会話に再利用された rollout パスにしかない発言を残す。元の会話はそのパスから保存済みの本文を保持し、別の会話の発言はその会話の ID で保存する。
- `search` や `show` と重なった import が、確定時に `SQLITE_BUSY` で失敗しなくなった。SQLite 接続は、読み取り側がロックを解放するまで最大 5 秒待つ。

### 変更

- README に、macOS と Linux のみをサポートすることを明記した。

## v0.14.8 — 2026-12-03

### 修正

- Claude Code の通常 import は、削除したログにしかない発言を、保存済みの発言番号のまま残す。同じ会話の別のログが変わった場合も同じ。親のログを削除しても、確定済みの親子関係は残る。
- Codex の rollout が同期や復元の途中などで一時的に解析できなくても、同じ会話の別の rollout がその本文を置き換えなくなった。診断を出して終了 1 になり、ファイルが元に戻った後の import で会話が揃う。
- ログ root がディレクトリでなく通常ファイルのとき、`import --full` が保存済みの履歴を消さなくなった。走査エラーを出して終了 1 になる。root がない場合は、従来どおり空の走査として扱う。
- Claude Code の取り込みでは、会話内の同じ UUID について、空でない本文の初出を保存し、後の行で本文が異なる場合は診断を出す。重複 1 件につき、それより後ろの発言番号が 1 つずつ小さくなる。変更された会話は次の取り込みで採番し直す。変更のない既存の会話には、本文を保持したまま欠番が残ることがある。既存の会話の番号も揃えたい場合は `import --full` を実行する。
- 大文字小文字だけが違い、同じファイルを指す設定パスを設定エラー（終了 2）にする。同じ入力 root を二度登録した場合と、データベースが設定ファイル自身を指す場合が対象。
- `config init` は、設定ファイルの下にあるデータベースパスと、単独の `-` の後の引数を拒否する。書き込みに失敗したとき、再実行を妨げる中途半端なファイルを残さない。空のプロジェクト alias 名は、すべてのプロジェクトに一致せず拒否する。
- `--since` などの非常に大きな相対期間は、未来の下限へあふれず拒否する。
- `--version` は標準出力へ書けないとき、0 以外で終了する。`import` と `migrate` は、summary を書けない場合も stderr の診断を残す。

### 変更

- Go 1.27.4 と依存モジュールの最新版でビルドする。`THIRD-PARTY-NOTICES.txt` も新しい版に合わせた。
- 文書で、Unix で読み手が先に閉じたパイプへ `search`・`show` が書くと `SIGPIPE` で終了すること、本文が空または空白だけの発言は保存も採番もされないこと、alias に一致しない project の basename が重なると `projects --short` が同名の別行を返すこと（`--short` を外すと見分けられる）を明記した。help と例の skill にも、Cursor Agent の部分走査、hard link による lock の例外、日次メモ用の検索失敗の扱いを書いた。

## v0.14.7 — 2026-12-02

### 修正

- 移行のコピー後に通常 import が新しい Codex 会話を保存すると、`search` で同じ会話が旧履歴と新しい取り込みの 2 回出ていた問題を直した。同じ session ID の新会話があれば、一覧・詳細の `search`（`--session` を含む）は旧 Codex 会話を候補から外す。新会話の本文が空の場合も同じ。旧履歴は `migrate` で置き換わるまで保持し、保存しておいた旧 REF を直接 `show` に渡せば読める。

### 変更

- `migrate` のコピー、再実行、本人ごとの置き換えの処理を、移行モデルに沿って作り直した。コマンドのオプション、出力、終了コードは変わらない。

## v0.14.6 — 2026-12-01

### 変更

- README に、import と migrate の lock が排他しない場合を明記した。lock 導入前の版と同時に実行する場合と、ハードリンクなどで同じ DB を別のパスから開いて異なる lock ファイルを使う場合で、いずれも同時実行の保証の対象外となる。
- Codex・Claude の import で、保存直前に取り込み位置を照合し直す処理を外した。同じ DB の import は操作 lock で同時に動かないため、lock 下の結果は変わらない。lock の対象外の操作で `import state changed during import` により失敗することはなくなった。

## v0.14.5 — 2026-10-12

### 修正

- import help と agent 向け skill のサンプルに、差分取り込みは欠落した Codex rollout の履歴と session ID が変わった Claude の旧会話を保持し、正常な `--full` は現在のログから再構築してその履歴を除去し得ることを明記した。Codex の説明も欠落 rollout の保存済み record の保持に合わせた。
- skill のサンプルに、同じ DB への import・migrate が実行中なら終了後に再実行し、lock sidecar を削除しない案内を加えた。

## v0.14.4 — 2026-10-12

### 変更

- import と migrate は DB open・ログ読取より前から共通の待機しない DB 排他を保持し、古い full 取込や移行 snapshot による新しい履歴の上書きを防ぐ。同じ DB の後発操作は終了1、別 DB は独立して実行できる。`<db>.lock` sidecar は削除しない。操作・プロセスの終了で排他は解放される。
- Claude import は診断集計後に元ファイル bytes を解放してメモリ使用量を削減した。Claude・Codex の解析失敗診断の保持量も制限し、失敗総数と公開する例は維持する。Claude の会話比較と Codex owner 置換の反復走査も削減した。
- `show` は日時条件のない発言範囲・ページ指定で必要な本文だけを取得し、legacy 会話には既存の snapshot 索引を使い、関係解決で無関係な本文集約を行わない。詳細検索の関係解決と行境界を再利用し、pattern なし・非 active の期間検索で不要な本文読取を省き、TSV 出力では固定 escape 表を再利用する。発言番号・一致位置・絞り込み・ページングは維持する。計測と限界は `cache/` に記録した。
- import・CLI の内部処理を整理し、使われない Claude・Codex の旧取込経路と重複テストを除去した。ライセンス通知の生成・照合は UTF-8 を明示し、Windows の依存通知も同梱した。

### 修正

- Cursor full import の失敗時に、選択入力の旧会話・本文・cursor を保持するようにした。Codex full import も、走査時に認識した会話 ID が読取時に消えたログを拒否し、入力の旧履歴を保持する。
- Codex の通常 import は残存ログが変わっても欠落 rollout 由来の履歴を保持し、本文なし rollout の metadata も変更判定に含める。Claude の通常 import はログの session ID が変わっても旧会話を保持する。正常な `--full` は引き続き選択入力を現在のログから再構築し、その旧履歴を除去し得る。
- SQLite の DB パスで URI の特殊文字を escape し、import・読取・移行が指定ファイルと新規ファイルの権限を守るようにした。`config init` は DB 先が設定ファイル自身または親ディレクトリと重なる指定を拒否する。
- `search`・`show` は RFC3339 offset の時00–23・分00–59の範囲外を DB open 前に拒否する。project 検索は full-path alias を保存 repository path 全体へ照合し、full path と basename が別 group に属する alias 設定は拒否する。
- Git パス内・末尾の改行を repository 解決で保持し、`/.claude/worktrees/` 直下の Claude worktree を `/` として認識するようにした。変更なしの通常 import は保存済み repository 値を保持し、full import で再解決できる。
- `projects`・`search`・`show` の TSV は ESC の `\x1b` など端末制御文字を可逆に escape し、保存値と JSON は維持する。`projects` の tab・改行も空白置換から backslash を含む可逆 escape へ変更した。TSV を読む処理は更新した [出力形式](docs/cli-contract.md) に従う。

## v0.14.3 — 2026-10-10

### 変更

- Codex import の本文を会話単位で読み込み・保存し、全会話の本文と元 bytes の同時保持をなくした。ピークメモリは引き続き最大会話の大きさに依存する。本人原文、継承文脈、順序、診断、同時 import の競合検出、`--full` の入力全体の原子性は維持する。
- Codex の差分 import は rollout 全内容の hash を確認し、変更なし会話の本文解析を省くようにした。変更会話は全 rollout から再構築し、`--full` は選択会話をすべて解析する。
- help と README の失敗時の説明を明確にした。Codex の走査・初期読み取りが不完全な場合は入力の保存済み会話を保持し、その後の失敗では対象会話を保持する。

## v0.14.2 — 2026-10-10

### 変更

- `migrate` は正常解析した Codex 本人会話で同じ ID の旧履歴を置換するようにした。本人本文0件も置換し、別 ID・他 source の旧履歴は legacy REF で保持する。
- 移行時の反復 root 走査をなくし、metadata による所属確認後、会話ごとに全文を1回解析するようにした。全件の本文をメモリに常駐させない。移行中の正常な追記と新しい子ログは、後続の通常 import を正常終了させて取り込む。移行中は既存ログを編集・削除・移動しない。[移行手順](docs/migration.md)を参照。

### 修正

- SQLite の commit 失敗後に transaction が残り、後続 import が失敗する問題を修正した。成功済み会話と、失敗した会話の既存データは保持する。
- 走査開始後の import 失敗でも、確定済み件数を含む途中集計を stdout に出し、初発の失敗診断を保持するようにした。

## v0.14.1 — 2026-10-09

### 変更

- Codex の import と移行で、同じ cwd の repository 判定を処理 pass 内で再利用し、Git の反復呼び出しを削減した。後続の実行では判定をやり直す。
- 移行時は所属証拠を先に保持し、本文を会話単位で読み込むことでメモリ使用量を削減した。strict 検証と保存処理で JSONL 解析結果を共有し、snapshot 検証は全文を再確保せず再利用 buffer で hash を計算する。ピークメモリは引き続き最大会話の大きさに依存する。
- Codex の import と移行で、重複 payload ID を保持済みメッセージと直接比較し、全文 JSON 署名の複製をなくした。完全一致による重複排除、衝突拒否、発言番号は維持する。
- 合成入力による移行の性能計測と改善候補の評価を記録した。所属検証、snapshot 変更の検出、group 失敗時の既存データ保持、再実行の挙動を維持し、CLI・設定・DB 形式は変更しない。

## v0.14.0 — 2026-10-08

### 追加

- source ごとの複数ログ root を指定する TOML 設定と `config init` を追加。DB コマンドは `--config` 省略時に名前付きの `default` 設定を使い、設定生成時は設定ファイルまたは参照 DB が既存なら拒否する。
- 入力ごとに分離した会話 identity と完全な `slq1:...` REF を追加。別入力の同名 session ID を分け、Claude Code の子・孫も root と session ID を共有していても独立した原文を保持する。
- 対応する旧 DB の固定 standalone snapshot を別の移行先へコピーする `migrate` を追加。残存ログで本人への帰属を証明できた Codex 履歴だけを置換し、他の履歴は legacy REF で参照できる状態で保持する。通常コマンドは旧形式・非対応 schema を変更せず拒否する。[移行手順](docs/migration.md)を参照。
- 本人と確定子孫内の正規表現全一致検索を追加。複数 `-e`、`-F` の固定文字列、`--all` の AND 照合に対応し、原文の UTF-8 byte 位置と `show` に共通する発言番号を返す。
- 外部ソフトウェアと Go のライセンス通知、生成スクリプト、CI の整合性確認を追加。README 両言語に CI バッジと言語切り替えを整備した。

### 変更

- `sessions` をまとまり単位の `search` 一覧へ統合。既定で全件を返し、任意のページングと入力・source・project・活動日・取り込み日時の条件に対応する。一覧は本文抜粋を含まず完全 REF と metadata を返し、活動日の mode は `active`・`started`・`last`・`overlap` とする。
- `show` を会話の原文取得へ再設計。複数の完全 REF、任意の確定子孫展開、role・発言番号・日時の条件、ページング、末尾選択、一行表示に対応し、原文 blocks と番号を保持する。
- `search` と `show` の JSON を `{items,total,count,limit,offset,hasMore,nextOffset}` envelope に、TSV をページ情報と可逆な field escape を含む形式に変更。`projects` の JSON は配列を維持する。
- 旧 JSON 設定を TOML に置き換え、既存 JSON の探索・自動変換は行わない。裸の session ID・短縮 REF を拒否し、`outline`、`show --summary`、turn 選択、表示除外フラグ・設定、Markdown 出力、REF なしの期間取得を廃止した。更新前にスクリプトと設定を変更する必要がある。
- 同じ cwd の Claude repository 解決を再利用し、移行時の旧履歴読取を関係する UUID に限定し、複数 REF の `show` で関係解決を共有して反復処理を減らした。

### 修正

- Codex の本人原文を継承文脈と分けて保持し、複数 rollout の発言順と親 metadata の後着に対応した。
- 原文が不変な Claude 会話の取り込み日時を保持し、Codex rollout の metadata-only 編集後も本文を再構築して通常・全件取り込みの結果を揃えた。
- Codex の親 metadata が循環しても正常本文を保持し、循環する関係だけを未確定として扱うようにした。
- 同時に実行した通常取り込みの古い snapshot が、新しい本文・cursor・取り込み日時を上書きする問題を防いだ。
- 移行再実行時に以前取り込んだ rollout が欠けていても、移行済み会話の本文と cursor を保持するようにした。

## v0.13.0 — 2026-10-04

### 変更

- `outline` と `show --summary` の user message 表示除外を、trim した本文全文に適用する任意の `excludeUserMessagePatterns` 設定へ統一した。繰り返し指定する `--exclude-user-message-pattern` はその呼び出しで設定値を置き換え、`--no-exclude-user-messages` は除外を一時的に無効化する。`outline` は除外後も元の turn 番号を保ち、summary は除外後の先頭 N 件を選ぶ。
- `show --summary` は `/clear` と command caveat を既定では除外しなくなり、`--include-clear` を廃止した。旧 `commandPatterns` 設定は自動移行せず、`sessions` の非コマンド user turn 件数と先頭行のヒントも廃止した。TSV は `source` を最後に置く 8 列となり、JSON から `nonCommandUserTurnCount` と `firstNonCommandUserLine` を削除した。
- `backfill` コマンドと旧 DB 専用の移行・補正コードを廃止した。一般的な schema 管理は続けるが、v0.3 形式の DB から現在の source 付き schema への移行成功は保証しない。
- source と session ID によるメッセージ索引を追加し、複数セッションの本文取得で全メッセージを繰り返し走査する負荷を減らした。既存 DB を開く際にも索引を作る。

### 修正

- 差分 import と全件 import が並行したとき、古い取り込み位置によって保存済み本文が欠落したまま成功扱いになる問題を防いだ。
- 新規 DB ファイルと新規作成する親ディレクトリを所有者限定の権限にした。既存のファイル・ディレクトリの権限は変更しない。
- Claude Code・Codex の repository 判定で親プロセスの `GIT_*` 環境変数を無視し、別 repository の Git 設定による project の誤認を防いだ。保存済み path は自動更新しない。
- `sessions` TSV の保存済み不正 timestamp にタブ・改行があっても、1 セッション 1 行・8 列を保つようにした。JSON は元の文字列を維持する。
- 時刻 filter が RFC3339 の数値 offset で 24 時以上、または分が 60 以上の値を拒否するようにした。
- Markdown の link 診断が basename の競合・存在しない参照先・壊れた anchor を報告したとき、診断コマンド自体が成功しても CI を失敗させるようにした。
- search の文書で flag を検索語より前に置き、CLI が受理する構文に合わせた。

## v0.12.5 — 2026-10-02

### 変更

- `search` の turn 番号を付ける際、対象 session の全メッセージ本文を追加取得せず、メッセージ ID と role だけを取得するようにした。検索結果、snippet、turn 番号は従来どおり。

### 修正

- Claude Code の user / assistant レコードで `sessionId` または `uuid` が欠落・空の場合、空 ID で保存せず unparsed として診断するようにした。前後の正常なレコードは引き続き取り込まれ、保存済みデータは自動修復しない。

## v0.12.4 — 2026-10-01

### 変更

- CLI、DB クエリ、取り込み処理の内部構造を、既存の挙動を保ちながら簡素化した。重複するテストも整理し、公開コマンドと取り込みの契約に対する検証は維持した。

## v0.12.3 — 2026-10-01

### 修正

- 差分 import が、追記中の JSONL の未完成な最終行をファイルの伸長後に再試行するようにした。改行のない完成済み最終行は従来どおり取り込む。
- Codex の `session_meta` で ID が欠落・空の場合、後続メッセージを空 ID のセッションに混ぜず、unparsed として診断するようにした。
- 保存済み timestamp が不正な場合は時刻比較で未知として扱い、1 件の不正値が `sessions`、`projects`、`show`、`search` で正常なデータを読む妨げにならないようにした。保存値と JSON 出力には元の値を残す。
- 実在する Git linked worktree の Claude Code・Codex セッションを、project 一覧と filter で本体 repository に集約するようにした。保存済みの非 NULL path を更新するには全件再取り込みが必要。
- `sessions` と `import` が予期しない位置引数をエラーにするようにした。後続の flag が黙って無視される場合も防ぐ。
- date-only の時刻 filter と `logical_day` が、夏時間の切り替えを跨いでも設定したローカル時計の境界を使うようにした。
- `sessions` と `projects` の TSV project 名に含まれるタブ・改行を空白に置換し、列と行の境界を保つようにした。JSON の値は変更しない。

## v0.12.2 — 2026-10-01

### 変更

- 重複するテストを統合し、コマンド出力と取り込みの回帰検証を維持した。CLI と保存データの挙動は変わらない。

## v0.12.1 — 2026-09-24

### 変更

- `imported_at` は、その session を最後に保存または更新した JSONL ファイル処理の開始時刻であり、変更なしとして処理したファイルでは更新されないことを文書で明確にした。
- ソースからのビルドに Go 1.27.1 以降が必要になり、CI も Go 1.27.1 を使用する。

### 修正

- `import --full` で `messages`、`sessions`、`import_state` の全行を1つの transaction で削除するようにした。削除に失敗した場合も3表の既存データを保ち、一部だけ削除された状態にならない。
- 保存された RFC3339 timestamp を文字列ではなく時点として比較し、メッセージ・セッション・プロジェクト・検索結果の順序と、session の開始・終了時刻の選択を正しくした。UTC offset や小数秒の精度の違いで時系列が誤らず、メッセージの同時刻順は従来どおり `rowid` で決まり、空の開始時刻は有効な時刻で補われる。
- `import` が stderr への診断出力に失敗した場合、成功終了せずエラーを返すようにした。

## v0.12.0 — 2026-09-23

### 追加

- `sessions`、`projects`、`show`、`search` の `--since` と `--until` が、秒・小数秒・`Z` または数値の UTC offset を含む RFC3339 instant を受け付けるようになった。`sessions --imported-since` も同じ形式を受け付ける。明示した offset により、実行時のタイムゾーンにかかわらず同じ時点を指定できる。

### 変更

- 検索クエリと、`sessions`、`show`、`search` の `--project` で、`%`、`_`、`\` をワイルドカードではなくリテラルな文字列として扱うようにした。既存の部分一致、ASCII の大文字小文字を無視する挙動、project alias の展開は維持し、DB migration、backfill、再取り込みは不要。

### 修正

- RFC3339 の時刻境界が小数秒を保持して正確に比較され、等価な UTC offset を同じ時点として扱うようにした。`--since` の境界は含み、`--until` の境界は含まない。

## v0.11.0 — 2026-09-21

### 追加

- `show` と `outline` が `--source` を受け付けるようになった。同じ session ID が複数の source に存在する場合、特定の import source からセッションを開ける。未指定時は従来どおり曖昧性エラーとなる。
- `search --format json` が、source、session ID、turn、timestamp、project、検索に一致したスニペットを含む機械可読な結果を出力するようになった。
- `search --limit` と `--offset` が、既存の検索順を維持したまま結果をページ分割するようになった。ページネーション指定がない場合は、従来どおり全件を返す。
- `sessions --imported-since` が、指定時刻以降に取り込まれたセッションを一覧できるようになった。会話の timestamp が不明なセッションも含まれる。

## v0.10.1 — 2026-09-20

### 修正

- `import --full` と `backfill` で、確認プロンプトの読み書きに失敗した場合は確認拒否として扱わず、破壊的処理の前にコマンドエラーとして停止するようにした。

## v0.10.0 — 2026-09-16

### 追加

- `~/.cursor/projects/` 配下の Cursor Agent transcript を、デフォルトまたは `--source cursor-agent` で取り込めるようにした。

### 変更

- `sessions` / `search` の TSV 出力と `show` の Markdown 出力で、各セッションの source を識別できるようにした。`show` / `outline` は、同じ session ID が複数 source に存在する場合に候補 source も表示する。
- timestamp または repository metadata がないセッションも、フィルタなしでは表示するようにした。time / project filter には一致せず、両方の timestamp が不明な場合は time range を空で表示する。

## v0.9.1 — 2026-09-06

### 修正

- CLI コマンドで標準出力への書き込み失敗を検出し、成功扱いせずエラー終了するようにした。対象は `import`、`backfill`、`outline`、`projects`、`search`、`sessions`、`show`。

## v0.9.0 — 2026-07-24

### 修正

- DB query のエラーに、操作名と段階（query / scan / iteration）を付けるようにした。原因エラーのラップと既存の not-found 挙動は維持する。

## v0.8.1 — 2026-07-23

### 変更

- config を読むサブコマンドの flag 宣言を統合し、help の事前判定で使う flag の認識と値消費判定を、実際の `FlagSet` 定義から導くようにした。
- 未使用の `ingest.Adapter.Source` メソッドを削除した。import source identity は引き続き import source の登録と JSONL 処理で決まる。

## v0.8.0 — 2026-07-12

### 追加

- `import` が parse / normalize に失敗した先頭5件までを、`file:line: error` 形式で stderr に表示するようになり、スキーマ変更の原因を追いやすくなった。既存のサマリ件数、差分取り込みの offset、終了コードの意味は変わらない。

### 変更

- import の transaction 生成、source 別 normalize、query filter、migration / backfill、CLI 整形を共通化し、source 横断の解決、時刻境界、出力スキーマ、import / migration 境界の回帰テストを拡充した。

### 修正

- 永続化に失敗した行を、本文を書き込めた行として数えないようにした。

## v0.7.2 — 2026-07-04

### 変更

- source 共通のメッセージ永続化と CLI / import の補助処理を共通化し、両方の import adapter の保存動作を揃えた。

## v0.7.1 — 2026-07-04

### 変更

- core の DB 責務を schema、write、query、connection の層に分割し、backfill の DB アクセスを DB execer 経由に統一した。
- schema の同等性、migration 競合の再確認、backfill で解決できないパス、PRAGMA 復元失敗、縮小されたファイルの import に対する回帰テストを拡充した。
- ADR 0008 にある `core` → `claudecode` の限定的な依存例外を文書化した。

## v0.7.0 — 2026-07-04

### 追加

- `sessions` が、コマンドでない user turn の件数と先頭行をスキップ判断用ヒントとして出すようになった。`commandPatterns` でコマンド扱いする turn を設定できる。
- 論理日を追加した。`dayBoundary` の設定または `--day-boundary` で `sessions` / `search` の date-only フィルタの基準を指定でき、`sessions` に `logical_day` 列が加わった。
- `outline` が各 turn の本文合計サイズ（応答を含む）を出すようになった。
- 検索結果に、`outline` / `show --turn` と共通の turn 番号を追加した。
- project alias に一致する表示を canonical 名に統一し、`projects` では alias 同士の行をまとめるようにした。`--short` は alias 非一致の project だけを短縮する。
- サブコマンドの help に、出力スキーマ、挙動の注意点、例を追加した。

### 修正

- Codex のルート走査失敗をエラーとして報告するようにした。一方、存在しないルートは未使用 source のまま扱い、子孫の走査失敗は非致命のままとした。
- 壊れた config があっても、`--help` と config 不要のコマンドが失敗しないようにした。サブコマンド間の usage error 整形も統一した。

## v0.6.0 — 2026-06-11

### 追加

- 長いセッションを user-message turn 単位で俯瞰する `outline` を追加した。
- セッションの一部だけを読む `show --turn` と `--tail` を追加した。
- `sessions` 出力に `body_size` を追加した。
- `sessions`、`show`、`projects`、`outline` の JSON 出力を追加した。
- セッション横断検索の `search` を追加した。
- リポジトリ名の変更をまたいで `--project` を展開する `projectAliases` 設定を追加した。

## v0.5.0 — 2026-06-11

### 変更

- `import` のサマリに `unparsed lines` 件数を追加した。サマリを解析するスクリプトは新しい項目に対応する必要がある。
- ディレクトリ走査エラーを非致命にした。読めないディレクトリをスキップして他のファイルを取り込み、エラーは stderr に表示し、エラーが1件でもあれば終了コードは1になる。存在しない source ディレクトリは未使用 source として扱う。
- JSONL 取り込み骨格、サブコマンドの終了コード処理、v0.3 → v0.4 migration の事前条件、SQL 層の sidechain フィルタを共通化し、DB テストを関心ごとに整理した。

## v0.4.0 — 2026-05-05

### 追加

- Claude Code ログに加えて Codex rollout JSONL を正式な取り込み source として追加した。
- `somniloq import --source all|claude-code|codex` と、両 source を横断する `sessions` / `projects` 表示を追加した。
- `backfill` が v0.3 データベースの v0.4 スキーマ移行も行うようになった。

### 変更

- セッションキーを `session_id` だけでなく `(source, session_id)` にした。v0.3 のデータベースは v0.4 で import する前に `somniloq backfill` を1回実行する必要がある。
- `import` は Claude Code と Codex の両方をデフォルトで取り込むようになった。`--source` で adapter を絞り、`--full` は source 指定時でもデータベース全体を削除する。

## v0.3.0 — 2026-05-02

### 追加

- `somniloq backfill` を修復処理の入口として追加した。欠けた `repo_path` を解決し、v0.2.x 由来の孤立セッションを削除する。削除前に確認し、`--yes` で省略できる（破壊的な非対話実行では必須）。

### 変更

- `projects` の集約と `--project` フィルタを `repo_path` のみにした。`project_dir` 列を削除し、古い行は `--project` に一致させる前に `somniloq backfill` が必要になった。
- Git 解決に失敗した場合の `ResolveRepoPath` は `cwd` にフォールバックし、Git 管理外で開始したセッションにも安定したキーを与えるようになった。
- `import` はメタデータだけのレコードからセッションを作らず、会話レコード（`user` / `assistant`）がある場合だけ作るようになった。

## v0.2.1 — 2026-04-22

### 変更

- `--summary N` は件数を受け取り、各セッションの先頭 N 件の user message を表示するようになった（未指定または 0 で無効）。v0.1.x の boolean フラグからの破壊的変更。
- `--summary` はデフォルトで `/clear` の echo と `<local-command-caveat>` ブロックをスキップするようになった。残す場合は `--include-clear` を使う。
- `--summary` が session ID 指定と時間範囲指定の両方で動作するようになった。

### 修正

- `show` の usage 表示で、Go の flag 解析順に合わせて `<session-id>` より前にフラグを置くよう修正した。

## v0.1.1 — 2026-04-02

### 追加

- build 情報に基づく `--version` フラグを追加した。

## v0.1.0 — 2026-04-01

### 追加

- Claude Code のセッションログを import / search する somniloq CLI の初回リリース。
- `~/.claude/projects/` の JSONL ファイルを差分取り込みして SQLite に保存する `import`。
- 時刻・プロジェクトで絞り込み、TSV で出力するセッション一覧。
- セッション数を表示するプロジェクト一覧。
- `show` によるセッション内容の Markdown 表示。
- すべての入力・出力でローカルタイムゾーンをサポート。
- Git worktree のセッションを正規化。
- プロジェクト名を短縮する `--short`。
- セッション概要を素早く確認する `--summary`。
