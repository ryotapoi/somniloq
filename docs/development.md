# 開発時の取り決め

コード・検査の失敗文・例外の理由・コミットメッセージは英語、`AGENTS.md`・`.agents/`・`docs/`・`cache/`・`backlog/`・README 等の文書は日本語で書く。既存の英語・日本語 README / CHANGELOG の対は維持する。

`--no-verify` で Git hook を飛ばさない。明示指示なしに force push しない。作業中の一時物は gitignore された `.tmp/` に置き、消えても製品・検証が壊れないようにする。変更の検証は [検証手順](verification.md) に従う。

README は基本的に変えない。記述が実際と食い違ったときは直してよい。それ以外の追記・書き換え（特記事項を含む）は、書く前に利用者に聞く。
