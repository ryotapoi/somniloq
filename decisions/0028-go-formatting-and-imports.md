---
status: superseded
superseded_by: 0030-go-formatting-and-imports-gate.md
---

# ADR 0028　Go の整形と import 整理

## 決定

変更した Go ファイルは既定設定の `goimports` で整形し、import を整理する。[検証手順](../docs/verification.md) の共通 format gate は `gofmt -l` を使い、合格が保証するのは `gofmt` の整形だけとする。

PostToolUse Hook は Go ファイルの整形と import 整理に使い、linter は追加しない。Hook は `goimports` を実行できない場合も編集を妨げない。非公式の linter は導入せず、静的検査には `go vet` を使い、ロジックはレビューで確認する。

## 理由

Go チームが `golang.org/x/tools` で開発する `goimports` は、`gofmt` と同じ整形に加え、未使用 import の削除などの import 整理をまとめて行える。Go の標準に近いツールを既定設定で使い、構成を最小限にする。

`go test` は `go vet` の検査の一部を実行し、共通 gate では `go vet` も実行する。静的検査を Hook に重ねる必要はない。
