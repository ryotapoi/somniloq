# 専用 migrate の利用

旧履歴を残すときは、元の SQLite DB の固定 standalone snapshot と、未存在または空の移行先 DB を用意する。通常 import の `--full` は旧履歴移行の代わりにならない。

## 起動と固定 snapshot

起動形は `somniloq migrate [--config NAME_OR_PATH] --from PATH` とする。`--from` は必須、`--config` 省略時は default、位置引数なし、source 選択や `--full` は設けない。移行先は設定の `db`、再取り込み元は設定の全 Codex 入力。`--from` は呼び出し時 cwd を基準とする相対 path または絶対 path、先頭 `~/` は home 展開し、symlink 解決後の実体を使う。設定の作成・path 解決は [README の設定節](../README.ja.md#設定) を参照する。元と先が同じ canonical path または同じ file identity の hardlink なら開始前に拒否する。

`--from` には、利用者が事前に SQLite backup 等で作成して以後変更しない standalone snapshot を渡す。稼働中の DB の更新追従は対象外。既存 `-wal` / `-journal` を伴う移行元は拒否する（空でも拒否）。`-shm` の有無だけでは内容の完全性を示さないため、存在時も拒否する。snapshot を read-only で開き、SQLite の整合性確認と形状確認を行う。schema を自動修正する通常 `OpenDB` 経路を使わない。

digest は snapshot ファイル全 bytes の SHA-256、小文字 64 桁 hex。path、mtime、DB の schema revision、論理行の hash は digest の代用にしない。読み取り前後で同じ bytes digest を確認し、変化したらコピーを確定しない。元 DB への書き込み、checkpoint、schema 更新を行わない。digest が同じなら snapshot を別 path へコピーしたものでも同じ移行元。移行先の sidecar は移行先の SQLite transaction に従う。

## 受理する旧形式

旧形状名は `legacy-v013`。`PRAGMA user_version=0` であり、ユーザー定義の table は次の3個だけ、view と trigger はなし。以下に示す旧最終形状だけを受理する。v0.2 の `project_dir`、`repo_path` 欠落、source 欠落、未知追加列、未知 source、将来 revision、既に新 schema の DB は拒否する。古い整数版なら何でも受理する方式にはしない。

列の順序・宣言 type・NOT NULL・default・PK position は以下のとおり（`-` は default なし）。PK を持つ TEXT 列でも明示 NOT NULL のない列は NOT NULL=0 である。

| table | 列順（name:type:NOT NULL:default:PK position） |
| --- | --- |
| sessions | `source:TEXT:1:-:1`, `session_id:TEXT:1:-:2`, `cwd:TEXT:0:-:0`, `repo_path:TEXT:0:-:0`, `git_branch:TEXT:0:-:0`, `custom_title:TEXT:0:-:0`, `agent_name:TEXT:0:-:0`, `version:TEXT:0:-:0`, `started_at:TEXT:0:-:0`, `ended_at:TEXT:0:-:0`, `imported_at:TEXT:1:-:0` |
| messages | `uuid:TEXT:0:-:1`, `source:TEXT:1:-:0`, `session_id:TEXT:1:-:0`, `parent_uuid:TEXT:0:-:0`, `role:TEXT:1:-:0`, `content:TEXT:1:-:0`, `timestamp:TEXT:1:-:0`, `is_sidechain:BOOLEAN:0:FALSE:0` |
| import_state | `jsonl_path:TEXT:0:-:1`, `source:TEXT:1:-:0`, `file_size:INTEGER:0:-:0`, `last_offset:INTEGER:0:-:0`, `imported_at:TEXT:1:-:0` |

全 table は通常 rowid table（WITHOUT ROWID / STRICT でない）。各 source 列は `CHECK(source <> '')`。messages は `(source,session_id)` から sessions の同列への複合 FK（更新・削除 NO ACTION）。index は各 PK の SQLite 自動 index と `messages_session_idx(source,session_id)`（非 unique、全行、昇順）だけ。他の unique 制約・CHECK・FK・index はない。空白や SQL keyword 大文字小文字の差は許すが制約の意味は同じでなければならない。`sqlite_*` 内部 object はユーザー object 数に含めない。

形状が一致しても整合性確認、FK 確認、非空 source/session ID/uuid と source=`codex|claude_code|cursor_agent` のデータ確認に失敗した snapshot は拒否する。空本文や欠落日時の空文字列は拒否しない。旧正規化値を失わず限定コピーすることが目的で、任意の壊れた DB の修復は行わない。行の text は SQL プレースホルダを使う。

## 旧履歴の参照

初回の全旧会話は入力未知の legacy 会話として保持する。REF は `slq1:legacy:<snapshot_sha256>:<source>:<base64url_legacy_session_id>`。末尾は旧 session ID の UTF-8 bytes を URL-safe base64、padding なしで encode する。正常 REF の JSON array encode と混同しない。この namespace は入力不明の旧値を通常入力の同名会話と衝突させない。ログに本人 ID がない旧会話は、近い時刻、cwd、path 包含だけで正常会話へ吸収しない。

通常 import が同じ本人 ID の新しい Codex 会話を保存すると、一覧・詳細の `search` はその本人の旧会話を候補から外す。新会話の本文が空の場合や、検索条件で新会話が除外される場合にも同じ扱いとなる。置換が確定するまでは、保持された旧 REF を直接 `show` に渡して旧本文を読める。

再実行時に以前保存した本人 group の rollout の一部が欠けていれば、その group の置換は失敗として既存の正常本文・旧行・cursor を保持する。他の独立した group は処理を続ける。別入力の同名本人 group が成功した場合は、その成功により同名 legacy を削除する。

残存ログを正常に解析できた Codex 本人 group は、本人本文0件も含めて置換する。同じ本人 ID の Codex 旧本文と旧会話を削除し、旧 UUID の一致は要求しない。削除対象は今回の snapshot と同じ本人 ID の Codex 履歴だけであり、別 ID の旧行は物理行が一致しても保持する。ログに本人 ID がない旧履歴・他 source は legacy として残す。同じ snapshot と完了 receipt がある移行先には再実行できる。移行元と元ログは変更しない。

## 移行中のログ更新

ログへの正常な追記を止める必要はない。最初の有効な `session_meta.payload.id` で所属を決めた後、同じ ID のファイルをまとめて読む。その読み取り時点の全文を検証して置換し、本文を解放する。hash と cursor は実際に解析した bytes だけを記録する。

migrate の後には同じ設定で `somniloq import --config archive` を正常終了させる。本文の読み取り後に増えた追記、先に保存した会話への追記、開始時に存在しなかった新しい子ログはこの import で回収する。migrate が終了0でも終了時点の全ログを保存したとは限らない。

移行中は既存 prefix の編集、削除、移動を行わない。全文解析の破損・不完全入力と、commit 前の stat で検出できる削除・移動・置換・縮小・同サイズ変更では、その group の旧履歴・保存済み本文・cursor を保持して失敗する。全内容の再ハッシュは行わないため、prefix を書き換えながらサイズを増やす変更や mtime を戻す変更は検出を保証しない。そのような変更を含む入力ではログを静止させて migrate を再実行する。後続 import を破損や欠落の修復の代用にはしない。

## 成功・失敗と出力

同じ移行先 DB への import・migrate が実行中なら、DB open と移行元・入力の読取より前に待機せず拒否する。排他は DB パスから作る `<db>.lock` で行うため、ハードリンクなどで同じ DB を別のパスから開き、それぞれが異なる lock ファイルを使う場合は排他されない（README の同時実行の説明と同じ）。stderr に別の取込・移行が実行中である旨を表示し、stdout は空、終了1となる。

正常な初回コピー後は独立した本人 group を最後まで処理し、一つの group の失敗で成功済み group を巻き戻さない。ただし、Codex root の一部を列挙できなかった入力は、その入力で見つかった group をすべて本文の検証前に見送り、旧履歴を保持する。このとき `groups_failed` には、見送った group の数（最低 1）を加える。列挙できるようにして同じ snapshot で再実行すれば、コピーを繰り返さずに置換する。stdout は一つの JSON object、stderr は `migrate: error:` の診断（本文を含めない）。summary field は `snapshot_sha256`, `copy_performed`, `groups_replaced`, `groups_skipped`, `groups_failed`, `legacy_messages_removed`, `legacy_messages_retained`, `legacy_conversations_retained`, `legacy_retention_warnings`, `legacy_replacement_failures`。正常な本人本文0件 group も `groups_replaced` に数える。互換性のため残す `groups_skipped`, `legacy_retention_warnings`, `legacy_replacement_failures` は0。removed はその実行で実際に消した旧本文行数、retained は移行先に残る旧本文・旧会話数である。

本人本文0件の正常結果でも、会話・文脈・関係・移行 cursor を保存し、保存済み本人本文を空結果へ置換する。継承文脈は通常の新規 import と同じく本人本文へ昇格させない。同じ snapshot の再実行ではコピーを繰り返さず、その解析結果を再確定する。

処理失敗がなければ終了0。初回コピー/再実行先拒否、対象 group の解析・保存・不完全入力、対象 rollout の削除・移動・置換・縮小・同サイズ編集、所属証拠競合は終了1。root の列挙は開始時に一度行い、最初の有効な session metadata で所属を確認する。各 group の全文検証は1回で、正常な解析結果を保存し、commit 前に対象 rollout の file identity・size・mtime を確認する。無関係なログの追加・削除や、ログが全くない履歴の単純保持は失敗ではない。引数・設定エラー、非対応の移行元/先 schema は終了2。I/O、snapshot/receipt 不一致、既存移行先の拒否は終了1。copy 前の拒否では stdout は空。

```text
somniloq migrate --config archive --from ./archive-snapshot.db
{"snapshot_sha256":"<64 hex>","copy_performed":true,"groups_replaced":2,"groups_skipped":0,"groups_failed":0,"legacy_messages_removed":5,"legacy_messages_retained":3,"legacy_conversations_retained":4,"legacy_retention_warnings":0,"legacy_replacement_failures":0}
```

上例は説明用 digest placeholder。旧 parent の未照合残行は、本人 parent の残存 rollout がない限りログ欠落履歴の保持であり失敗にしない。再実行で snapshot 不一致なら `migrate: snapshot digest mismatch` を stderr に出し終了1。通常新 DB なら `migrate: destination has no completed copy receipt`。本文や snapshot 全内容を出力しない。
