# リリース

版を切る・GitHub Release を公開する共通の手順は `release` skill に従う。本書はこのプロジェクト固有の事項だけを定める。

## 対象

- タグだけの版と、GitHub Release を作成する版を分ける。GitHub Release は明示的に指定された版だけで作成する。
- 途中のタグだけの版も、`CHANGELOG.md` と `CHANGELOG.ja.md` に個別の見出しで記録する。

## 版を切るときに同梱する更新

- 対象差分に基づき、README 両言語、CLI help、その他の文書の更新要否を確認し、必要な更新を行う。
- [ライセンス通知](#ライセンス通知)に従って、通知を実際の依存関係・Go version に合わせる。
- `CHANGELOG.md` と `CHANGELOG.ja.md` に、未記載の各版を個別の見出しで追記する。
- [検証手順](verification.md)の共通 gate と、変更条件に応じた確認を通す。

## 公開

- 通知ファイルが対象タグに含まれ、配布するビルドの依存関係・Go version に合っていることを確認する。バイナリの配布アーカイブには `LICENSE` と `THIRD-PARTY-NOTICES.txt` を同梱する。
- 必要なコミットとタグを push し、指定版のタグで `gh release` を作成する。
- Release 本文には、直前の GitHub Release 以降の主な変更の短い要約と、英語・日本語の CHANGELOG へのリンクを置く。リンクは `main` ではなく今回のリリースタグのファイルに固定する。

## ライセンス通知

依存関係または Go version を変更した版では、Python 3.9 以降で通知を再生成し、差分のライセンス原文・著作権表示・追加通知を確認する。

```bash
go install github.com/google/go-licenses/v2@v2.0.1
python3 scripts/update-third-party-notices.py
```

生成スクリプトは `go-licenses` を名前で起動するので、`go install` のインストール先（`GOBIN`、未設定なら `$(go env GOPATH)/bin`）を `PATH` に含めておく。

`THIRD-PARTY-NOTICES.txt` の生成スクリプトと CI の `--check` は網羅性を保証しない。依存追加・更新時は配布元のライセンスとソース内通知を確認し、収集時の非 Go コードに関する警告も確認する。対象外 platform や追加 build tag を配布するときは、その依存と生成コードの通知を調べ、必要に応じてスクリプトの収集対象を更新する。`go install` 利用者には README から通知を案内する。
