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

### v0.16.1 版を切る前の確認

- [x] 版を切るときに、前の tag からの面・検査・例外の変化を一覧にする script を足す

  外から見える面（CLI の flag、出力の形式、設定ファイル、DB の schema、REF、依存）が前の版から変わっても、版を切るときに気づく仕組みがない。面の変化と、検査やその例外の変化が正当かは機械で判断できない。そこで、版を切るときに一覧で出して利用者と確かめる。手順の文章ではなくテストと script で実現し、skill や作業途中の確認は作らない（利用者、2026-12-12）。見本は `~/Sources/ryotapoi/mdhop` の commit a3c7cd0 の `scripts/human-review.sh` と、`docs/release.md` の human-review の行。

  `scripts/human-review.sh <前の tag>` を足す。見本と同じく、空でない節だけを次の 3 節で出す。
  - Surfaces: `*.golden`、`go.mod`、`examples/skills/` の差分（name-status）。package と OS 別ファイルの増減は見本と同じロジックで出す。golden は下の 2 件で足すが、この script は golden がなくても動く。
  - Checks: `scripts/`、`.github/workflows/`、`docs/enforced-rules.md`、`specs/`、`.agents/skills/` の差分。加えて、`docs/enforced-rules.md` の表が名指すテストファイルの差分も出す。対象は、tag 時点の表と今の表の両方から path を抜き出した和集合にする。lint は `scripts/verify.sh` の go vet と goimports だけで、設定ファイルはないので、`scripts/` の差分で拾える。
  - Exceptions: `*.go` の差分のうち、`t.Skip`、`t.Skipf`、`t.SkipNow` を足した行と消した行を、ファイル名つきで出す。go vet にも goimports にも抑制コメントがないので、`//nolint` などの lint 抑制は拾わない（利用者、2026-12-12）。

  `docs/release.md` の「版を切るときに同梱する更新」の先頭に「`scripts/human-review.sh <前の tag>` を実行し、出た一覧を利用者と確認する。」を足す。

  完了条件。
  - `bash scripts/verify.sh` が通る。
  - `scripts/human-review.sh v0.16.0` が、v0.16.0 以降に変わった面・検査・skip を該当する節に出す。存在しない tag を渡すと非 0 で終わる。
  - Exceptions の見出しは、変更のあったファイルの path を 1 つだけ出す。見本（mdhop a3c7cd0）の awk は `diff --git` の行を `substr($0, 12)` で切っているので、`a/x b/x` のように 2 回出る。そうではなく、`+++ b/` の行から path を取る。ファイルを消した差分は `+++ /dev/null` になるので、そのときは `--- a/` の行から path を取り、消したファイルにあった skip も path の見出しの下に出す。完了条件の実行例で、見出しが path 1 つになっていることを確かめる。

- [ ] golden の土台を置き、flag・設定ファイル・DB の schema・REF を golden で固定する

  目的は上のタスクと同じ。外から見える面を、版を切るときに差分として読める形で固定する。見本は `~/Sources/ryotapoi/mdhop` の commit a3c7cd0 の `internal/testutil/golden.go`、`*/golden_flag_test.go`、`cmd/mdhop/surface_flags_test.go`、`internal/core/index_schema_pin_test.go`。

  golden は手で一覧を保たない。下の「書き出す元」から生成し、新しい面が増えたら差分に自動で出るようにする。`go test ./... -update` で書き直せるようにする。そのため、見本の `internal/testutil/golden.go` に当たる helper を置く。また、テストを持つすべての package で `-update` の flag を登録し、`./...` に渡しても落ちないようにする。

  | golden | 書き出す元 |
  |---|---|
  | `cmd/somniloq/testdata/cli-flags.golden` | root、`import`、`show`、`search`、`projects`、`config init` の FlagSet を `VisitAll` で回す。1 行に、コマンド、flag 名、bool か値を取るか、default を書く。今は root と `config init` の FlagSet が関数の中で作られ、コマンドの一覧も `configCommandFlagSet` の switch にしかない。そこで FlagSet の constructor と、コマンド名から FlagSet を引く map に切り出し、本体とテストの両方がそれを使う（利用者承認済みの本番コードの変更） |
  | `cmd/somniloq/testdata/config.golden` | `tomlConfig` と `tomlInput` の toml の key と型を reflect で取る。あわせて、HOME を一時 dir にして引数なしの `config init` を実際に走らせ、作られたファイルの中身と置き場所（HOME からの相対）を書き出す |
  | `internal/core/testdata/db-schema.golden` | 新しい DB を開き、`PRAGMA user_version` と `sqlite_master` の type、name、sql を書き出す。revision の上げ忘れは既存の `TestOpenDB_OpensReleasedRevision2Database` が検出するので、見本のような版の検査は足さない |
  | `internal/core/testdata/ref-format.golden` | `ingest.Sources` の source ごとに、固定の input key と identity で `IdentityREF` を作って書き出す |

  固定しないもの。projects の TSV（header がない）、終了コード、DB と lock のファイル権限、`<db>.lock` の置き場所、help と error の文言、`--version` の出力、`--format`・`--time-mode`・`--role` の受け付ける値（default は flag の golden に出る）、読み込む JSONL の形式（外のツールが決める。観測は `cache/`）。

  `docs/enforced-rules.md` に、これらの golden とそのテストの行を足す。

  完了条件。
  - `bash scripts/verify.sh` が通る。
  - `go test ./... -update` が全 package で通り、書き直しても差分が出ない。
  - flag を 1 つ足す、設定の key を 1 つ足す、schema に列を 1 つ足す。それぞれの仮の変更で、対応する golden のテストが落ちる。

- [ ] JSON 出力の field と TSV の列順を golden で固定する

  目的は 1 件目と同じ。上のタスクの golden の helper と `-update` の flag を使うので、その後に着手する。見本は `~/Sources/ryotapoi/mdhop` の commit a3c7cd0 の `cmd/mdhop/surface_json_test.go` と `cmd/mdhop/surface_json_types_test.go`。

  | golden | 書き出す元 |
  |---|---|
  | `cmd/somniloq/testdata/json-output.golden` | `writeJSON` と `writeSearchDetailJSON` を呼ぶ箇所を go/types で拾い、渡す値の型から JSON の field、型、null になりうるかを展開する。embed された `pageMetadata` も展開する。呼び出し元の関数をコマンド名に対応させる表をテストに置き、表にない呼び出し元があれば落とす |
  | `cmd/somniloq/testdata/tsv-output.golden` | `writePageTSVHeader` を呼ぶ箇所を go/types で拾い、header の文字列リテラルを書き出す。表にない呼び出し元があれば落とす。列の集合は既存の `TestTSVColumnsMatchJSONFields` が JSON と揃えているので、ここでは列の順序を固定する |

  `docs/enforced-rules.md` に、これらの golden とそのテストの行を足す。

  完了条件。
  - `bash scripts/verify.sh` が通る。
  - `go test ./... -update` で書き直しても差分が出ない。
  - JSON の field を 1 つ足す、TSV の列を入れ替える。それぞれの仮の変更で、対応する golden のテストが落ちる。JSON を書く関数や TSV の header を書く呼び出しを 1 つ足すと、表への登録を求めて落ちる。

### 版未定
