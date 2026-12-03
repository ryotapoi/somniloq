# somniloq

[![CI](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml/badge.svg)](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml)

somniloq は Claude Code / Codex / Cursor Agent の JSONL セッションログを SQLite に取り込み、セッションを横断して会話を検索・閲覧するローカル CLI。TOML 設定で DB と source ごとの複数ログ root を指定する。

[English](README.md) · 日本語

## インストール

somniloq の対応 OS は macOS と Linux のみです。

Go 1.27.4 以降が必要。

```bash
go install github.com/ryotapoi/somniloq/cmd/somniloq@latest
```

## クイックスタート

```bash
somniloq config init                              # default TOML を生成（DB は未作成）
somniloq import --config default                  # 全設定入力を取り込む
somniloq search --config default --since 2026-10-01 # 指定日以降のまとまりを探す
somniloq search --config default "auth bug"        # 本文の語からまとまりを探す
somniloq show --config default REF --messages 12:18 # 発言番号で読む
```

全 DB コマンドで `--config NAME_OR_PATH` 省略時は `default` を使う。コマンド名の前でも後でも指定できる。search のフラグは検索語より前に置く。`search` の完全 `slq1:...` REF は、別入力にある同名セッション ID も区別する。そのまま `show` に渡す。裸 ID・短縮 REF は受理しない。

## コマンド

| コマンド | 用途 |
|----------|------|
| `config init` | DB を開かず TOML 設定を作成する。 |
| `import` | 新しいログを取り込む。`--input PATH` の繰り返しで root を選び、`--source claude-code`、`codex`、`cursor-agent` で source を絞る。 |
| `migrate` | 固定した既知の旧 DB snapshot を別 DB に移し、残存 Codex ログから正常解析した本人と同じ ID の旧履歴を置換する。 |
| `projects` | プロジェクトとセッション件数を一覧する。 |
| `search` | pattern なしで一覧し、語・期間・入力・source・project から作業のまとまりを選ぶ。既知 REF は全一致詳細で探す。 |
| `show` | 複数会話の原文を TSV / JSON で取得し、発言フィルタ・ページ・一行表示を選ぶ。 |

`import` は差分取り込み。複数 input 条件は OR、source 条件とは交差する。差分取り込みは欠落した Codex rollout の履歴と、ログの session ID が変わった Claude の旧会話を保持する。**`--full` は選択入力の会話・差分状態だけを現在のログから再構築し、他入力を保持する。** その旧履歴は除去され得るため、対象入力の元ログが残っていることを確認して使う。確認プロンプトは `--yes` で省略でき、非対話環境では `--yes` が必須。

import と migrate は通常・`--full` や source を問わず、正規化した DB パスに対応する lock で操作全体を排他する。同じ lock を使う後発の操作は DB を開いたりログを読んだりする前に、待機せずに stderr に `another import or migration is running for this database`（別の取込・移行が実行中）を表示して終了 1 となる。別 DB は独立して実行できる。`<db>.lock` sidecar は残るため削除しない。操作の終了・失敗・プロセス終了で lock は解放される。lock 導入前の版と同時に実行する場合や、ハードリンクなどで同じ DB を別のパスから開き、それぞれが異なる lock ファイルを使う場合は、操作は排他されず、同時実行の保証の対象外となる。

走査開始後に取り込みが失敗した場合も、stdout に途中集計を表示し、確定済みのファイルだけを取り込み成功として数える。失敗理由は stderr に表示し、終了コードは 1。

Codex の取り込みは rollout の本人会話と継承文脈を区別する。最初の有効な session metadata で本人を固定し、明示された直接親 ID は親が後着しても保持する。text block、元 path・物理行、元の発言日時（未知を含む）、1 始まりの発言番号を保存する。同じ本人の複数 rollout は相対 path・物理行順に並べ、前方の内容が変われば差分取り込みでも順序を再構築する。子本人の完全 REF を指定すればその会話を読める。show は元の発言番号と原文 blocks を返します。

新 DB は schema revision 1。通常コマンドは旧形式・非対応 DB（以前の root-only revision 1 shape を含む）を変更せず拒否する。既知の旧形式は `somniloq migrate --config archive --from ./archive-snapshot.db` で移せる。設定の `db` を未存在または空の移行先にし、残存 Codex ログの全 root を設定する。元は sidecar のない固定 standalone snapshot にする。同じ snapshot と完了 receipt がある移行先には再実行できる。正常解析できた Codex 本人は本人本文0件でも同じ ID の Codex 旧履歴を置換し、継承文脈は文脈として保存する。別 ID の旧行は物理行が一致しても保持する。現ログに本人 ID がない履歴・他 source は保持し、legacy REF で参照できる。正常0件も置換に数えて終了0、処理失敗があれば終了1。JSON summary と stderr で結果を示す。移行中の正常な追記と新しい子ログは、移行後に同じ設定で通常 import を成功させて取り込む。移行中は既存ログの編集・削除・移動を行わない。詳細は [移行契約](docs/migration.md) を参照。read コマンドは未存在 DB を作成せず拒否する。

通常 import が同じ本人 ID の新しい Codex 会話を保存すると、一覧・詳細の `search` は旧会話を候補から外す。移行が確定するまでは、保存しておいた旧 REF を直接 `show` に渡して旧本文を読める。

フラグ・出力形式は `somniloq <command> --help` を参照。`projects`、`search`、`show` は `--format tsv|json` に対応する。show と search の JSON は envelope、projects は配列。session なし search は本文抜粋を含まないまとまり一覧。Claude Code の子・孫は root と sessionId を共有しても独立した本人 REF で取り込み・検索・閲覧でき、本人 sidechain の原文も保持する。直接親は同一物理ファイルの Agent/Task call と構造化結果を厳密に照合し、path の root 所属とは区別する。Claude Code・Codex では、走査・初期読み取りが不完全な入力は前回保存の本文・関係・cursor を保持する。Cursor Agent は読めた transcript を 1 ファイルずつ確定するので、走査の一部に失敗しても読めた transcript は更新される。その後の Codex の失敗では対象会話を保持し、他入力の取り込みを続ける。`--full` の失敗時は対象入力を変更しない。`search --session REF PATTERN` は共通 resolver で指定本人と確定子孫だけを検索し、祖先・兄弟・root 所属だけの子を含めない。Go regexp の全一致箇所を返す。複数 -e、全 pattern を固定文字列にする -F、本文集合全体の --all AND を指定できる。

`projects` の TSV は header なしの2列で、`search`・`show` と同じ可逆な文字列 escape を用います。backslash/tab/LF/CR は `\\` / `\t` / `\n` / `\r`、その他の C0/DEL/C1 は `\xhh`（ESC は `\x1b`）です。左から右へ一回だけ復元し、`\xhh` は Unicode code point に戻します。保存値と JSON 文字列は維持します。

複数の完全 REF を一回の呼び出しで渡し、指定日の実発言だけを Daily Note の材料として取得できます。REF の指定順・各会話の元の発言番号順を保ち、`--descendants` は確定子孫だけを展開して重複会話を除きます。role・発言番号・日時で絞った後に、発言単位で limit / offset / tail を適用します。`--one-line` は text だけを最初の一行へ短縮し、blocks は原文を保ちます。既定 TSV の文字列は端末制御文字を `\xhh`（ESC は `\x1b`）へ可逆に変換し、配列列は JSON escape 付き compact JSON を保ちます。JSON は `{items,total,count,limit,offset,hasMore,nextOffset}` envelope です。show の日時は日付または zone 付き RFC3339 で指定し、相対時刻と時00〜23・分00〜59の範囲外の offset は受理しません。旧 outline・summary・turn・表示除外・Markdown・REF なし期間入口は廃止しました。一覧は REF と metadata を返し、本文抜粋・turn を含みません。詳細 search の messageNumber は show と同じ原文番号です。詳細は [現行仕様](docs/cli-contract.md) を参照してください。

```sh
# REF1 / REF2 は search からコピーした完全 REF
somniloq show --config default REF1 REF2 --since 2026-10-01 --until 2026-10-01 --format json
somniloq show --config default REF --role user --one-line
somniloq show --config default REF --messages 12:18 --limit 50 --format json
```

一覧の JSON は `{items,total,count,limit,offset,hasMore,nextOffset}`、既定全件（limit=null）です。明示 `--limit N` だけが上限となり、`--offset` のみでは整列済み結果の残り全件を返します。pattern 省略で一覧、複数 -e は OR、--all は候補本文集合で AND、-F は固定文字列。input/source は繰り返しの OR、条件種間は AND。project は末尾名の大小文字区別 substring と完全一致 alias 展開です。展開した alias group 内の full path は保存 repository path 全体と文字どおり完全一致し、canonical 名と旧 full path は同じ group を選びます。members は全まとまり、matchedMembers は候補本人。root metadata を子で補完せず、全 members の本人原文日時で last 降順・未知最後・group key 順に整列します。limit=0 と末尾超過も total を返します。

search の日時は日付または zone 付き RFC3339。日付は dayBoundary（CLI で上書き可）が起点で、until 日付は指定日全体を含み、日時の上限は排他です。--time-mode は active（既定）/started/last/overlap、明示時は期間必須。active は期間内候補本文で照合し、pattern なしでも実発言が必要です。他 mode は全 members の開始/最後・重なる期間でまとまりを選び、候補全文を照合します。--imported-since RFC3339 は候補本人の取り込み下限で、除外された親本文を AND に使いません。詳細は active のみです。相対時刻・zone なし日時・空値・時00〜23または分00〜59の範囲外の offset は拒否します。

次は条件に合う全まとまりから REF を選ぶ例です（既定は全件取得）。明示 limit で件数を制限する場合は、hasMore/nextOffset を見て続きのページを取得します。ページごとに別の読み取りになるので、ページの間に import があると結果がずれて、会話が重複したり抜けたりします。total が変わったら offset 0 から取り直してください。

```sh
sh <<'SH'
json=$(somniloq search --config default --since 2026-10-01 --until 2026-10-01 --format json) || exit
set -- $(printf '%s\n' "$json" | jq -r '.items[].members[]' | sort -u)
if [ "$#" -gt 0 ]; then
  somniloq show --config default "$@" --since 2026-10-01 --until 2026-10-01 --format json
fi
SH
```

POSIX sh で実行する例です（対話 zsh でも `sh` が実行します）。members は root 所属だけの子を含むまとまり全体、matchedMembers は検索条件で選んだ候補本人です。完全 REF は空白や glob 文字を含まず、この sort 順が show の会話順になります。空の選択では show を呼びません。search が失敗したときは、空の選択として扱わず、その終了値で止まります。

既知 REF の詳細検索は既定全件で、明示 limit/offset は一致箇所単位です。原文 UTF-8 byte 位置、matchText、行全体の lineText と番号を返し、同じ REF/番号で show に戻れます。フラグは位置 PATTERN より前に置き、patternIndexes は位置 PATTERN が先頭、次に -e の指定順です。一覧でも同じ -e/-F/--all を使えます。

```sh
somniloq search --config default --session REF -e "Inherited question" -e "Child answer" --all --format json
somniloq search --config default --session REF -F --limit 20 --offset 20 "auth bug"
somniloq show --config default REF --messages 1:1 --format json
```

## 設定

`somniloq config init [NAME] [--output PATH] [--db PATH]` の既定名は `default`、出力は `~/.somniloq/config/NAME.toml`、DB は `~/.somniloq/NAME.db`。設定宛先と参照 DB の両方が未存在の場合だけ設定を生成する。いずれかに通常ファイル・directory・symlink（dangling を含む）があれば拒否し、既存内容を保持する。解決後の DB パスが設定自身またはその親ディレクトリ（祖先を含む）になる指定も拒否する。名前の既定 DB と明示 `--db` に同じ存在判定を適用し、相対 DB は設定の実体親を基準に解決する。設定の parent directory を作成し、DB は作成しない。stdout は設定の絶対 path 一行。`--db` は init だけで利用できる。

生成する設定には次の3入力がある。

```toml
db = "~/.somniloq/default.db"
dayBoundary = "00:00"

[[inputs]]
name = "Claude"
source = "claude-code"
root = "~/.claude/projects"

[[inputs]]
name = "Codex"
source = "codex"
root = "~/.codex/sessions"

[[inputs]]
name = "Cursor"
source = "cursor-agent"
root = "~/.cursor/projects"
```

追加 root は `[[inputs]]` を増やす。source と解決後の root パスが一致する入力は一回だけ走査する。同じ source で解決後のパスが異なり、同じディレクトリを指す入力は設定エラーになる。name は任意の表示名で identity を変えない。未存在 root は0件。相対 db/root は設定の実体親 directory 基準で、設定 symlink も実体解決する。DB が設定ファイル自身を指す指定は、設定の読込時と作成時に拒否する。先頭 `~` または `~/` だけを home へ展開し、環境変数は展開しない。

任意の `projectAliases` は改名したプロジェクトをまとめる（`[projectAliases]` の下に `new-name = ["old-name"]`）。グループの重複は拒否する。任意の `dayBoundary` はローカル時刻で論理日の開始を指定する。未知キー・不正値はエラー。旧 JSON は探索・変換せず、`excludeUserMessagePatterns` は設定キーとして受理しない。show の表示除外フラグも提供しない。

`--config default` は設定名、`--config ./archive.toml` は path 指定。`--config` 省略時は `default` を選ぶ。設定欠落は import を含め exit 2 と作成案内を返し、DB・設定を自動生成しない。

## 詳細

- [CLI の参照・出力形式](docs/cli-contract.md)
- [目的と非目標](docs/requirements.md)
- [変更履歴](CHANGELOG.ja.md)

## ライセンス

[MIT License](LICENSE)

外部ライブラリと Go 本体のライセンス・著作権通知は
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) を参照してください。
