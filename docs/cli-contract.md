# CLI 公開形式

機械利用者が入力を識別し、検索結果から本人原文を再取得するための形式。コマンドの使い方は README と help を参照する。

## 入力と REF

source の CLI・設定値は `claude-code` / `codex` / `cursor-agent`、DB・JSON・REF で使う値は `claude_code` / `codex` / `cursor_agent` とする。入力キーは `sha256(UTF8(DB source) + NUL + UTF8(canonical root))` の64桁小文字hex。同じ source と canonical root の重複設定は一入力とする。同じ source で異なる canonical root が同じディレクトリを指す場合は設定エラー（終了 2）とする。設定ファイルと DB が同じファイルを指す場合も、設定読込と `config init` で設定エラー（終了 2）とする。root 移動は別入力、name変更は同入力。本文の類似による統合はしない。

source 固有 identity は空白なし JSON 配列の UTF8（JSON string escaping を用い HTML escape なし）。Codex/Cursor は `[sessionId]`、Claude root は `[sessionId]`、Claude 子・孫は `[rootSessionId,agentId]`。Claude は一つの root 内の agentId を使うため root と同じ sessionId を持つ子を潰さない。同じ identity を別入力では統合しない。

REF は `slq1:INPUT_KEY:SOURCE:BASE64URL_IDENTITY`。Base64 は padding なし RFC4648 URL alphabet。path・name・DB rowid をREFに露出しない。完全 REF のみ受理し、短縮・裸IDは受理しない（曖昧選択を防ぐ）。同入力の再処理・別DBで同じrootから構築した場合に安定する。root移動・identity変更でREFは変わる。存在しないREFはexit 2。

## 出力

`import` の概要の `imported` は、ファイル単位の処理が正常に完了した件数。DB への書き込みが不要だったファイルも含む。個々の行が解析できなくても、ファイルの処理が正常に完了すれば数える。走査開始後に失敗した場合も stdout に同じ定義で途中集計を表示する。失敗理由は stderr に表示し、終了コードは 1。
Codex の会話を取り込み直すと、追記時も保存する会話全体から、継承境界があり ordinal を欠く発言を既報の行も含めて診断候補にする。Codex 入力内では解析失敗の診断と合わせてパス・行番号順に選び、`import` 全体で行単位の診断の先頭 5 件までを stderr に表示する。

`search` と `show` は既定 TSV、JSON は UTF-8 object で、同じ envelope `{items,total,count,limit,offset,hasMore,nextOffset}` を使う。totalはfilter後page前、countはitems数、limitは無制限null、nextOffsetは続きがあればoffset+count、なければnull。limit=0ではhasMoreはoffset<total、nextOffset=null（進まないpageを自動反復しない）。末尾超過もtotalを返す。件数と items は同じ read transaction で取得する。

一覧既定は全件（limit=null）、明示limitだけが上限。offsetのみでは整列済み結果の残り全件を返す。last既知の降順→未知は最後→まとまりkey辞書順。詳細/showは既定無制限。詳細は会話REF辞書順→番号→箇所。showは指定した REF の順序。blocks は空の配列でも `[]`、booleanとintegerは型を保つ。`search` と `show` の JSON item は以下の全 field を常に持ち、省略しない。

| item | fields |
| --- | --- |
| 一覧 | ref, input（canonical root。保存済み旧履歴の予約入力では null）, source, project（root値またはnull）, title（root値またはnull）, startedAt, lastAt, importedAt（membersの最大）, members（REF配列）, matchedMembers（REF配列）, memberCount |
| 一致箇所 | ref, messageNumber, occurrenceNumber, role, timestamp, startByte, endByte, patternIndexes, matchText, lineText |
| show発言 | ref, messageNumber, role, timestamp, text, blocks（連結前text配列）, parentRef（確定し存在する親またはnull）, rootRef（所属rootが存在する場合のREFまたはnull） |

一覧の `startedAt` と `lastAt` は、まとまり内の発言日時のうち時刻として解釈できるものだけを集約し、それぞれ最も早い時刻と最も遅い時刻の元の文字列を返す。不正な日時文字列しかない場合など、解釈できる時刻が一つもなければ両方 `null` になる。詳細検索と `show` の発言ごとの `timestamp` は、不正な日時文字列も含めて元の文字列を返し、日時が未知の場合は `null` を返す。

`messageNumber` は本人原文の1始まり番号で `show` と詳細検索に共通する。本文全体が空または空白だけの発言は保存せず、番号も持たない。旧 DB から変換した発言は保存済みの番号を保ち、本文全体を一つの block として返す。`occurrenceNumber` は同一発言内の1始まり番号。`startByte` / `endByte` は原文 text 内の UTF-8 byte の半開区間 `[startByte,endByte)` で、`matchText` を切り出せる。`patternIndexes` は pattern 列の1始まり番号の配列。位置引数の pattern があれば先頭に置き、その後に `-e` を指定順で並べる。`-e` だけの場合も最初は1となる。

一覧project/titleは存在するrootの値のみ、子から推測しない。欠落rootではnull。`search` と `show` の TSV は先頭 `# page\t` の後に同envelopeのitemsを除くcompact JSON、一行header、その後itemごと一行。列順は上表field順。nullは `\N`、配列はcompact JSON、文字列はbackslash→`\\`、tab→`\t`、LF→`\n`、CR→`\r` を優先してescapeし、それ以外の C0（U+0000–U+001F）、DEL（U+007F）、C1（U+0080–U+009F）は小文字2桁の `\xhh`（ESC は `\x1b`）で返す。復元は左から右へ一回だけ行い、`\\` / `\t` / `\n` / `\r` を対応文字に、`\xhh` を同値の Unicode code point に戻す（C1 は raw byte ではなく UTF-8 の文字）。復元結果を再度escape解釈しない。元の literal `\x1b` は `\\x1b`、literal `\N` は `\\N` となり、null は列全体が `\N` の場合のみ。配列の JSON は C0 を JSON escape、DEL/C1 を `\u007f` / `\u00hh` にし、TSV escape を重ねず JSON decode で元の値に戻す。JSON一行textもtextだけ短縮、blocksは原文のまま。JSON/TSVは本文抜粋を一覧に載せない。

`search` と `show` は成功時に0（0件含む）、入力・設定・REF・非対応DBの拒否に2、I/O失敗に1を返す。ただし Unix では、読み手が先に閉じたパイプに標準出力を書き込むと、`somniloq` は `SIGPIPE` で終了する。診断はstderr、結果はstdoutに分ける。表示用現在時刻を日時unknownに代入しない。

`projects --format json` は `{project,sessionCount}` の配列を返す。既定 TSV は header と page 行を持たず、`project` と `session_count` の2列を行ごとに返す。project は上記の `search`・`show` の文字列と同じ可逆 TSV escape と一回の復元規則を用いる。JSON の project 文字列には TSV の escape を適用しない。alias と `--short` による表示名の規則は TSV と JSON で共通で、`--short` では alias に一致しない project の basename が重なると同名の行が複数並ぶ。project を一意に識別するには `--short` を付けない。

JSON は2スペース字下げで、HTML 文字を escape しない。
