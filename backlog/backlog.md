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

### v0.16.3 ADR・コメント削減の型と境界

- [x] TLC を CI の gate にし、基準の commit と比べる script を置く

  設計の 4.1 の段 2（横断 D）。この後の段が import の並行処理を変えるので、先に入れる。TLC は、モデルや対象のコードを変えたときだけ回し、ローカルと CI で同じ script を使う（利用者、2026-12-12）。

  完了条件:
  - `maintain-formal-verification-skill` skill の手順で、モデルを今のコードと照合し直し、skill の基準の commit が更新されている。
  - `scripts/verify-formal.sh` が、基準の commit から変わったファイルが対象の path に当たるときだけ `specs/import-concurrency/check.sh` を走らせ、CI の job でも同じ script が走る。
  - 基準の commit と比べる script が `scripts/verify.sh` から呼ばれ、CI は `fetch-depth: 0` で基準を渡す。基準が取れないときは失敗する。
  - `docs/verification.md` の並行 import の行が `scripts/verify-formal.sh` を指している。

- [x] 操作 lock と import の段階を型にし、書き込み transaction の中で git を起動しない

  設計の 4.1 の段 3（案 3、案 4）。書き込み transaction の中で外部プロセスを起動しない方針は守り、ADR ではなく構造と検査で表す。今それを破っている Codex の `import --full` を直す（利用者、2026-12-12）。

  完了条件:
  - lock なしで import の DB を開けない。tx を持つ関数に resolver を渡せない。Codex の `BuildGroups` は 1 owner の paths だけを受け取る。
  - resolver の中で別の handle の `BEGIN IMMEDIATE` が成功することを、Claude と Codex の差分と `--full` の 4 経路で確かめるテストがある。このテストが直す前の HEAD の Codex `--full` で落ち、直した後に通る。
  - import 時刻が 1 回の import で同じであること、title が本文と同じ tx で書かれること、lock ファイルが残ることを確かめるテストがある。
  - `scripts/verify-formal.sh` が通る。
  - superseded の ADR 0003・0025・0026 が消えている。

- [x] DB の入口を読み取り・snapshot・書き込みの型に分ける

  設計の 4.1 の段 4（案 2）。

  完了条件: 読み取りの DB で書けず、検索の method は `ReadSnapshot` の callback の中でしか呼べない。本番で使われていない `*DB` の書き込みの method が本番の API から消えている。ADR 0022 の snapshot の部分の文が対応表で埋まっている。

  決定（Opus の推奨、2026-12-13）: テストだけが使う書き込みの method は `export_test.go` に移す。別パッケージの CLI テストは、既存の fixture helper か公開の import API へ移す。消す案は、core の 86 件と CLI の 24 件の fixture 移行が先に要るため、この Task では採らない。

- [x] 共有 runner と adapter の分担を検査にする

  設計の 4.1 の段 5（案 6）。1 Task = 1 commit のため、source の性質表と分けた（Opus の推奨、2026-12-13）。

  完了条件: `ingest.ImportTransaction` の method の集合が golden で固定されている。adapter が自前で行を読まない検査がある。ADR 0008 が消えている。

- [x] source の性質を表にする

  設計の 4.1 の段 5（案 5）。

  決定（Opus の推奨、2026-12-13）: `Source` は文字列型のまま保ち、型情報を使う検査で比較を制限する。比較不能な struct にはしない（map キーと SQLite の読み書きまで移行が及ぶため）。

  完了条件: source ごとの性質が 1 つの表から導かれ、golden で固定されている。`Source` の比較を制限する検査がある。ADR 0029 が消えている。

### v0.16.4 ADR・コメント削減の残り

- [ ] CLI の面と設定の規則、テストの性質、欠けた局所の規則をテストにする

  設計の 4.1 の段 6（案 7 の残り、案 9、案 11）。

  完了条件: 案 7・9・11 の検査が入っている。ADR 0021、ADR 0022、ADR 0027 が消えている。

- [ ] 残りの ADR とコメントを消し、情報管理の決まりを改める

  設計の 4.1 の段 7。

  完了条件: 4.2 節の ADR の文の対応表がすべて埋まり、コメントの上限がすべて 0 になっている。`decisions/` が無い。`docs/information-management.md` と `AGENTS.md` が設計の 4.3 節のとおりに改まっている。`backlog/adr-comment-removal.md` が消えている。

### 版未定
