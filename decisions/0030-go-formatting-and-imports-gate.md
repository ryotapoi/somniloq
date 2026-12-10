---
status: current
---

# ADR 0030　Go の整形と import 整理を gate で確かめる

## 決定

変更した Go ファイルは既定設定の `goimports` で整形し、import を整理する。共通 gate（`scripts/verify.sh`）は既定設定の `goimports -l` を使い、合格は `goimports` の整形と import の並びを保証する。

PostToolUse Hook は Go ファイルの整形と import 整理に使い、linter は追加しない。Hook は `goimports` を実行できない場合も編集を妨げない。非公式の linter は導入せず、静的検査には `go vet` を使い、ロジックはレビューで確認する。

## 理由

Go チームが `golang.org/x/tools` で開発する `goimports` は、`gofmt` と同じ整形に加え、未使用 import の削除や、標準ライブラリとそれ以外の import の組分けをまとめて行える。Go の標準に近いツールを既定設定で使い、構成を最小限にする。

以前の gate は `gofmt -l` だった。`gofmt` は import の組分けを見ないため、標準ライブラリとモジュール内の import を同じ組に並べても gate を通った。Hook は `goimports` を実行できなくても成功終了するので、import の並びは gate で確かめる。

`go test` は `go vet` の検査の一部を実行し、共通 gate では `go vet` も実行する。静的検査を Hook に重ねる必要はない。
