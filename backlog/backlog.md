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

### v0.16.2 ADR・コメント削減の土台

このグループから「ADR・コメント削減の残り」までは、ADR とコードコメントをなくす作業である。設計・順番・各段の完了条件は [adr-comment-removal.md](adr-comment-removal.md)。上から順に行う。どのタスクも、設計の 4.2 節の段の完了条件を満たす。条件は、ADR の文の対応表、違反の例で検査が落ちること、実際のミスで落ちること、TLC、コメントの上限の引き下げ、規則表の更新である。消せるようになった ADR とコメントは、そのタスクで消す。外から見える面の golden と `scripts/human-review.sh`（設計の横断 A）は済んでいるので、作り直さない。

- [x] golangci-lint を入れる

  設計の横断 E。今の検査と ADR・コメントが持つ禁止を、理由と代わりを示す lint の失敗文にする土台。golangci-lint を入れ、ADR 0030 の「linter は追加しない」はやめる（利用者、2026-12-12）。

  完了条件:
  - `scripts/verify.sh` から golangci-lint が走り、CI でも同じ script で走る。版は `tools/go.mod` で固定し、製品の依存の版を変えない。
  - 抑制は `//nolint:<linter> // <理由>` の形だけが通る。
  - `scripts/human-review.sh` が、`//nolint` の増減を Exceptions 節に、`.golangci.yml` と `tools/` の変更を Checks 節に出す。
  - ADR 0030 と、`docs/enforced-rules.md` の `（ADR 0030）` の注記が消えている。superseded を挟まずに消す（利用者、2026-12-12）。

- [x] source を読む検査を型付きにし、違反の例で効くことを示す

  設計の横断 C。名前ではなく型で判定し、抜け道を塞ぐ。後の段の検査の土台になる。

  完了条件: source を読む検査（依存の向き、JSON・TSV の出力元、skip の差分）が `go/types` で判定する。`tb.Skip` などの受け手の名前に頼る抜け道と、関数値や selector 経由の呼び出しの抜け道が塞がっている。検査ごとに違反を書いた小さな Go の source があり、検査がそれで落ちることをテストで確かめている。

- [x] コメントの上限を置く

  設計の横断 B。消した後に戻らないよう、上限を先に置く。

  完了条件: ファイルごとのコメント行数の上限が `internal/conventions/testdata/comment-budget.golden` にある。超えると落ち、下回ると上限を下げるよう落ちる（`//go:`、生成コードの印、`//nolint` は数えない）。

- [ ] D1（コードの言い直し）のコメントを消す

  設計の 1.1 節。分類ごとに戻せるよう、この分類だけを 1 commit で消す（利用者、2026-12-12。1 Task = 1 commit のため分類ごとに Task を分けた）。

  完了条件: 1.1 節の D1 のコメント（約 70 行）が消え、`comment-budget.golden` の上限が下がっている。

- [ ] D3（ほかの実体が持つ）のコメントを消す

  設計の 1.1 節。D1 と同じ理由で 1 commit。

  完了条件: 1.1 節の D3 のコメント（約 100 行）が消え、`comment-budget.golden` の上限が下がっている。

- [x] D4（慣習の doc comment）のコメントを消す

  設計の 1.1 節。D1 と同じ理由で 1 commit。

  完了条件: 1.1 節の D4 のコメント（約 30 行）が消え、`comment-budget.golden` の上限が下がっている。

- [x] テストの D2（superseded・経緯）のコメントを消す

  設計の 1.1 節。D1 と同じ理由で 1 commit。

  完了条件: 1.1 節の D2 のテストのコメント（約 4 行）が消え、`comment-budget.golden` の上限が下がっている。

- [x] 依存の向きを lint にし、古い ADR を引く道を塞ぎ、superseded の ADR を消す

  設計の 4.1 の段 1（案 1、案 8、案 10、案 7 のサブコマンドの golden）。superseded の ADR は消し、退けた案を網羅した一覧は作らない（利用者、2026-12-12）。

  完了条件:
  - 案 1 の depguard と forbidigo の規則が入り、`internal/core/dependency_direction_test.go` が消えている。
  - `CGO_ENABLED=0 go build` と `go mod tidy -diff` が `scripts/verify.sh` にある。
  - サブコマンドの集合（`config` の下位を含む）が golden にある。
  - superseded の ADR を引く文字列を拒否する検査がある。
  - superseded の ADR のうち、ADR 0003・0025・0026 を除く 20 件と ADR 0001 が消えている。0003・0025・0026 は、置き換える検査（R39・R40）が入る v0.16.3 の「操作 lock と import の段階を型にし…」で消す（利用者、2026-12-12）。

### v0.16.3 ADR・コメント削減の型と境界

- [ ] TLC を CI の gate にし、基準の commit と比べる script を置く

  設計の 4.1 の段 2（横断 D）。この後の段が import の並行処理を変えるので、先に入れる。TLC は、モデルや対象のコードを変えたときだけ回し、ローカルと CI で同じ script を使う（利用者、2026-12-12）。

  完了条件:
  - `maintain-formal-verification-skill` skill の手順で、モデルを今のコードと照合し直し、skill の基準の commit が更新されている。
  - `scripts/verify-formal.sh` が、基準の commit から変わったファイルが対象の path に当たるときだけ `specs/import-concurrency/check.sh` を走らせ、CI の job でも同じ script が走る。
  - 基準の commit と比べる script が `scripts/verify.sh` から呼ばれ、CI は `fetch-depth: 0` で基準を渡す。基準が取れないときは失敗する。
  - `docs/verification.md` の並行 import の行が `scripts/verify-formal.sh` を指している。

- [ ] 操作 lock と import の段階を型にし、書き込み transaction の中で git を起動しない

  設計の 4.1 の段 3（案 3、案 4）。書き込み transaction の中で外部プロセスを起動しない方針は守り、ADR ではなく構造と検査で表す。今それを破っている Codex の `import --full` を直す（利用者、2026-12-12）。

  完了条件:
  - lock なしで import の DB を開けない。tx を持つ関数に resolver を渡せない。Codex の `BuildGroups` は 1 owner の paths だけを受け取る。
  - resolver の中で別の handle の `BEGIN IMMEDIATE` が成功することを、Claude と Codex の差分と `--full` の 4 経路で確かめるテストがある。このテストが直す前の HEAD の Codex `--full` で落ち、直した後に通る。
  - import 時刻が 1 回の import で同じであること、title が本文と同じ tx で書かれること、lock ファイルが残ることを確かめるテストがある。
  - `scripts/verify-formal.sh` が通る。
  - superseded の ADR 0003・0025・0026 が消えている。

- [ ] DB の入口を読み取り・snapshot・書き込みの型に分ける

  設計の 4.1 の段 4（案 2）。

  完了条件: 読み取りの DB で書けず、検索の method は `ReadSnapshot` の callback の中でしか呼べない。本番で使われていない `*DB` の書き込みの method が本番の API から消えている。ADR 0022 の snapshot の部分の文が対応表で埋まっている。

  未決の問い: テストだけが使う書き込みの method を `export_test.go` に移すか消すか（設計の 4.4 の 2）。

- [ ] source の性質を表にし、共有 runner と adapter の分担を検査にする

  設計の 4.1 の段 5（案 5、案 6）。

  完了条件: source ごとの性質が 1 つの表から導かれ、golden で固定されている。`ingest.ImportTransaction` の method の集合が golden で固定されている。adapter が自前で行を読まない。ADR 0008 と ADR 0029 が消えている。

  未決の問い: `Source` を比較できない struct にするか（設計の 4.4 の 1）。

### v0.16.4 ADR・コメント削減の残り

- [ ] CLI の面と設定の規則、テストの性質、欠けた局所の規則をテストにする

  設計の 4.1 の段 6（案 7 の残り、案 9、案 11）。

  完了条件: 案 7・9・11 の検査が入っている。ADR 0021、ADR 0022、ADR 0027 が消えている。

- [ ] 残りの ADR とコメントを消し、情報管理の決まりを改める

  設計の 4.1 の段 7。

  完了条件: 4.2 節の ADR の文の対応表がすべて埋まり、コメントの上限がすべて 0 になっている。`decisions/` が無い。`docs/information-management.md` と `AGENTS.md` が設計の 4.3 節のとおりに改まっている。`backlog/adr-comment-removal.md` が消えている。

### 版未定
