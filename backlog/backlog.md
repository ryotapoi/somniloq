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

### v0.16.5 形式検証の実行条件

- [x] `scripts/verify-formal.sh` の TLC 実行条件を、`specs/` の未コミットの変更に合わせる

  今は `VERIFY_BASE` と `HEAD` の間で、`specs/import-concurrency/` か import 関係の Go ファイルが変わったときに TLC を実行する。TLC はモデルだけを読むので、Go ファイルだけの変更では結果が変わらず、時間だけかかる。一方、`VERIFY_BASE=main` のまま main で作業すると基準と `HEAD` が同じになり、未コミットのモデルの変更があっても TLC が実行されない（スクリプトを読んだ推論で、実行しては確かめていない）。Markhop は、`specs/` に未ステージ・ステージ済み・未追跡の変更があるときだけ実行する形にした（Markhop 5d5070e）。

  完了条件: `scripts/verify-formal.sh` が、`specs/import-concurrency/` に未ステージ・ステージ済み・未追跡の変更があるときだけ `specs/import-concurrency/check.sh` を実行する。変更がなければ、実行しなかったことを出力する。Git で判定できない場合は実行する。Go ファイルの変更でモデルとコードがずれていないかの確認は、`verify-formal-import-concurrency` skill と `docs/verification.md` の表に残す。CI での扱い（`VERIFY_BASE` を使う他の検査との関係を含む）を決め、`docs/verification.md` を合わせる。

- [x] ingest の書き込み禁止の lint が `os.Symlink`・`os.Truncate`・`os.Chmod` などの書き込み関数を見逃さないようにする

  `.golangci.yml` の forbidigo の pattern `^os\.(WriteFile|Create.*|OpenFile|Remove.*|Rename|Mkdir.*|Link)$` は、`os.Symlink`・`os.Truncate`・`os.Chmod` などを含まない。ingest にこれらを書いても lint が通ることを、使い捨ての worktree で再現した（`os.WriteFile` だけが報告された）。今のコードに違反はない。ingest は元のログを書き換えないという保持制約を守る検査なので、書き込み系の関数を漏れなく禁止する。

  完了条件: ingest の本番コードで `os.Symlink`・`os.Truncate`・`os.Chmod` など、ファイルやディレクトリを書き換える `os` の関数を使うと、`.golangci.yml` の forbidigo が報告する。禁止する関数の範囲は `os` パッケージの書き込み系を見直して決める。今のコードで lint が通る。

- [x] 依存の向きの lint と JSON 出力元の登録検査が、別 OS 専用のファイルを読むようにする

  golangci-lint と出力元の検査（`internal/conventions/output.go` の `listPackages(dir, false, ".")`）は、ホストの build 構成のファイルだけを読む。`.golangci.yml` に GOOS や build tag の指定はなく、CI は ubuntu だけで動く。`//go:build windows` のファイルで `database/sql` を import しても lint は報告せず、同じファイルから未登録の関数で `writeJSON` を呼んでも `TestJSONOutputGolden` は通った。build tag を `!windows` にすると、どちらも検出された（使い捨ての worktree で再現）。今の `cmd` と `internal/ingest` には build constraint 付きの本番ファイルがない。

  完了条件: `cmd` か `internal/ingest` の windows 専用ファイルが、禁止された import や未登録の出力関数を使うと、`scripts/verify.sh` が失敗する。規則そのものは変えない。直した後のコードを今のコードと比べ、同じ規則の新しい写しや OS ごとにそろえ続ける一覧など、直すのに要る以上のものが増えるなら取り込まない。

- [x] テストの並列化と状態変更の検査が、共通 helper 経由の状態変更と Windows 専用テストを見逃さないようにする

  `internal/conventions/test_isolation_test.go` の検査は、テストファイルの中で直接呼ばれた状態変更だけを見る。`internal/testutil` に `os.Setenv` を呼ぶ関数を置いてテストから呼び、同じ package の別テストで `t.Parallel()` を使っても `TestTestIsolation` は通った。`os.Setenv` をテストで直接呼ぶと失敗した。`os.Setenv` を Windows 専用のテストファイルに置いても通った（使い捨ての worktree で再現）。今のリポジトリには `t.Parallel()` の呼び出しも、状態を変える非テストの helper もない。

  完了条件: テストから呼ばれる module 内の関数が環境変数や作業ディレクトリを変え、同じ package で `t.Parallel()` を使うと `TestTestIsolation` が失敗する。Windows 専用のテストファイルも検査する。直した後のコードを今のコードと比べ、呼び出しを辿る処理の別の写しや例外の一覧など、直すのに要る以上のものが増えるなら取り込まない。

### v0.16.6 検査の見逃し

- [ ] 依存の向きの lint と JSON 出力元の登録検査が、build tag だけで選ばれるファイルと同じ OS の別 arch 専用ファイルを読むようにする

  `internal/conventions/cross_os.go` の `alternateBuilds` は、ホストと同じ GOOS の構成を捨てる（`onlyOS == "" && context.GOOS == base.GOOS`）。このため、独自の build tag（例 `//go:build probetag`）でだけ選ばれる本番ファイルと、ホストと同じ OS の別 arch 専用の本番ファイル（macOS なら `*_darwin_amd64.go`、Linux の CI なら `*_linux_arm64.go`）は、depguard、`TestCrossOSDependencies`、JSON 出力元の登録検査のどれにも読まれない。使い捨ての worktree（darwin/arm64）で、`database/sql` を import するそれらのファイルを置いても検査が通ることを再現した。今そうしたファイルはない。条件を外すと両方検出され、既存の conventions のテストも通った。

  完了条件: `cmd` か `internal/ingest` の、build tag だけで選ばれるファイルや同じ OS の別 arch 専用ファイルが、禁止された import や未登録の JSON 出力を使うと、`scripts/verify.sh` が失敗する。規則そのものは変えない。直した後のコードを今のコードと比べ、同じ規則の新しい写しや構成をそろえ続ける一覧など、直すのに要る以上のものが増えるなら取り込まない。

- [ ] ingest の書き込み禁止の lint が、将来 Go に足される `os` の書き込み関数を見逃さないようにする

  `.golangci.yml` の forbidigo は、禁止する `os` 関数の名前を並べる方式なので、Go の更新で `os` に新しい書き込み関数が足されると、ingest で使っても lint と `scripts/verify.sh` が通る。Go 1.27.4 の `os` にある、ファイルを変えるパッケージ関数はすべて禁止されている。今のコードに違反はない。直し方は、ingest で許す読み取り関数を並べる方式に変えるか、Go を更新するときに `os` の関数一覧の差を検査するかの 2 通りで、どちらが表しやすいかは試していない。

  完了条件: Go の更新で `os` に新しい書き込み関数が足されたとき、ingest がそれを使う前に、lint か検査が気づける。今のコードで lint が通る。直した後のコードを今のコードと比べ、同じ規則の新しい写し、そろえ続ける状態、回避のための分岐など、直すのに要る以上のものが増えるなら取り込まない。

### いつかやる

- [ ] GitHub Actions で並行 import のモデル変更時に TLC が実行されることを確認する

  モデルの変更を commit した場合も、比較元からモデルが変わっていれば形式検証を実行する。作業中の変更だけを見ると CI では見逃し、毎回実行すると Go だけの変更でも検査の待ち時間がかかるため、比較元と今回の commit の間にモデルの変更があるかで決める。比較できない場合も実行する。

  モデルを変更した push と Go だけを変更した push の各 CI 実行で、`Formal verification` の `Verify import concurrency` ログを開く。モデルを変更した場合に TLC の検査結果が出て、Go だけを変更した場合に `Skipping TLC` と表示されれば完了。結果が異なれば、比較元と変更されたファイルを確認して CI の実行条件を修正する。

  確認のためだけに PR や push は作らない。`specs/import-concurrency/` を変更する push と Go だけを変更する push が `main` に入ったときに、それぞれのログを見て完了にする。
