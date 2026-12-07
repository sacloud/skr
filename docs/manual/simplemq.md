# SimpleMQ の高レベルコマンド (`skr simplemq`)

`skr simplemq` は、SimpleMQ のキューへメッセージを送信し、キューからメッセージを受信する高レベルコマンドです。メッセージ本文の Base64 エンコードとデコードをコマンドが行うため、任意の文字列をそのまま送受信できます。

このページはコマンドの対象、構造、各サブコマンドの挙動と制約を説明するリファレンスです。キューの作成から削除までを順に進める手順は [SimpleMQ API: キューを作成してメッセージを送受信する](tutorials/simplemq-api.md) を参照してください。フラグと使用例の一覧は `--help` で確認できます。

## 対象と対象外

対象はメッセージの送信と受信です。受信に続けてメッセージを削除する操作も含みます。

対象外は次の操作です。低レベルコマンド `skr simplemq-api` で操作します。

- キューの作成・参照・設定変更・削除、API キーの発行、メッセージ数の取得、メッセージの全消去
- メッセージ ID を指定した削除と、可視性タイムアウトの延長
- Base64 にエンコードしない本文の送受信

## 概念

SimpleMQ のメッセージ API が受け付ける本文は、英数字と `+`、`/`、`=` で構成する文字列です。空白、記号、日本語などを含む本文や JSON は、Base64 にエンコードして送信します ([SimpleMQ API: メッセージ操作](https://manual.sakura.ad.jp/api/cloud/portal/simplemq-api/index.html))。`skr simplemq send` は本文を Base64 にエンコードして送信し、`skr simplemq receive` は受信した本文をデコードして出力します。

受信したメッセージは、キューに設定した可視性タイムアウトのあいだ、ほかの受信リクエストには配信されません。処理を終えたメッセージは削除します。削除しなかったメッセージは、可視性タイムアウトの経過後に再び配信されます。配信保証は At least once で、同じメッセージを複数回受信する場合があります ([シンプルMQの基本情報](https://manual.sakura.ad.jp/cloud/appliance/simplemq/about.html))。

メッセージの送受信は、キューごとに発行する API キーで認証します。API キーは `skr simplemq-api rotate-api-key` で発行し、アクセス権を制限したファイルに保存して `--api-key-file` で指定します。API キーの値は引数に直接指定できません。

## コマンド一覧

| コマンド | 役割 |
| --- | --- |
| `send` | 本文を Base64 にエンコードして、1 件または複数件のメッセージを送信する |
| `receive` | メッセージを受信して本文をデコードし、必要に応じて削除する |

高レベルコマンドと低レベル `skr simplemq-api` の対応は次のとおりです。

| `skr simplemq` の操作 | 低レベル `skr simplemq-api` の操作 |
| --- | --- |
| `send` | 本文 1 件につき `send-message` を 1 回 |
| `receive` | `--count` に達するかメッセージがなくなるまで `receive-message` を繰り返す |
| `receive --delete` | 受信したメッセージごとに `delete-message` を 1 回 |

どちらのコマンドも、次のフラグが必須です。

- `--queue-name` — 対象のキュー名です。キュー管理の操作で使うリソース ID とは異なる値です。
- `--api-key-file` — キューの API キーのファイルです。`-` を指定すると標準入力から読み込みます。

## `send`

```
skr simplemq send --queue-name NAME --api-key-file FILE|- [--content-file FILE|-] [--each-line | --each-json] [CONTENT]
```

メッセージ本文は、次のどちらか一方で指定します。

- 位置引数 `CONTENT` — 引数の文字列をそのまま本文にします。`-` で始まる本文は `--` の後に指定します。
- `--content-file` — ファイルの内容を本文にします。`-` を指定すると標準入力から読み込みます。内容は前後の空白や改行を含めてそのまま送信します。

`--content-file` には、入力を複数のメッセージに分割するフラグを組み合わせられます。

- `--each-line` — 1 行を 1 件のメッセージとして送信します。行末の改行は本文に含めず、空行は送信しません。
- `--each-json` — 並んだ JSON 値を、1 値ごとに 1 件のメッセージとして送信します。値の区切りは空白または改行です。複数行にまたがる値は、入力の表記のまま 1 件の本文になります。

`--each-line` と `--each-json` は、入力を最後まで読むのを待たず、1 件を読み取るたびに送信します。パイプから流れてくる入力を逐次送信できます。分割しない場合は、入力を最後まで読んでから 1 件を送信します。

1 件を送信するたびに、そのメッセージを JSON オブジェクトとして出力します。複数件を送信した場合は、入力の順に JSON オブジェクトが並びます。`--query` と `--query-raw` は、それぞれのオブジェクトに適用されます。

```json
{
  "ID": "019ae8c4-1f8e-7d3b-9d5f-2f3b6f6b3a10",
  "CreatedAt": "2026-12-04T12:00:00.501+09:00",
  "UpdatedAt": "2026-12-04T12:00:00.501+09:00",
  "ExpiresAt": "2026-12-08T12:00:00.501+09:00"
}
```

- `ID` — メッセージ ID です。
- `CreatedAt`、`UpdatedAt` — メッセージの作成日時と更新日時です。
- `ExpiresAt` — メッセージの保存期限です。期限を過ぎた未処理のメッセージはキューから削除されます。

本文は出力に含めません。

制約は次のとおりです。

- 位置引数と `--content-file` は併用できません。どちらも指定しない場合はエラーです。
- `--each-line` と `--each-json` は併用できません。どちらも `--content-file` と組み合わせて指定します。
- `--api-key-file -` と `--content-file -` は同時に指定できません。標準入力から読み込めるのは一方だけです。
- 空の本文は送信できません。入力を最後まで読んでも本文が 1 件もない場合は、エラーです。
- 本文の長さには上限があります。Base64 にエンコードした後の長さが対象です ([SimpleMQ API: メッセージ操作](https://manual.sakura.ad.jp/api/cloud/portal/simplemq-api/index.html))。長さは 1 件ごとに送信の直前に検証します。

送信できない本文 (長すぎる本文、解析できない JSON 値) に当たった場合と、送信に失敗した場合は、その時点で何件目かをエラーとして表示し、終了コード 1 で終了します。残りの入力は送信しません。それまでに送信したメッセージは送信済みで、結果も出力済みです。再実行するときは、エラーに表示された件数より前の分を除いて送信してください。

## `receive`

```
skr simplemq receive --queue-name NAME --api-key-file FILE|- [--count N] [--wait [--wait-timeout DURATION] [--interval DURATION]] [--delete]
```

メッセージを受信し、JSON 配列で出力します。受信できるメッセージがない場合は空の配列 `[]` を出力し、正常終了します。

```json
[
  {
    "ID": "019ae8c4-1f8e-7d3b-9d5f-2f3b6f6b3a10",
    "Content": "Hello, SimpleMQ",
    "Decoded": true,
    "Deleted": false,
    "CreatedAt": "2026-12-04T12:00:00.501+09:00",
    "UpdatedAt": "2026-12-04T12:00:07.018+09:00",
    "ExpiresAt": "2026-12-08T12:00:00.501+09:00",
    "AcquiredAt": "2026-12-04T12:00:07.018+09:00",
    "VisibilityTimeoutAt": "2026-12-04T12:00:37.018+09:00"
  }
]
```

- `ID` — メッセージ ID です。`skr simplemq-api delete-message` と `extend-message-timeout` に指定できます。
- `Content` — メッセージ本文です。
- `Decoded` — `Content` が Base64 をデコードした本文かどうかです。
- `Deleted` — このコマンドがメッセージを削除したかどうかです。
- `CreatedAt`、`UpdatedAt`、`ExpiresAt` — メッセージの作成日時、更新日時、保存期限です。
- `AcquiredAt` — メッセージを受信した日時です。
- `VisibilityTimeoutAt` — 可視性タイムアウトの日時です。この日時を過ぎると、削除していないメッセージは再び配信されます。

### 受信する件数と待機

`--count` は受信する件数です。省略時は 1 件です。受信したメッセージがこの件数に達すると終了します。1 回の API 応答に含まれるメッセージはすべて出力するため、`--count` より多いメッセージを出力する場合があります。

`--wait` を指定しない場合は、受信できるメッセージがなくなった時点でも終了します。キューにあるメッセージが `--count` より少なければ、ある分だけを出力します。

`--wait` を指定すると、受信できるメッセージがないときに `--interval` (省略時は 1 秒) の間隔を空けて、`--count` の件数に達するまで受信を繰り返します。`--wait-timeout` で待つ時間の上限を指定できます。上限が間隔より短い場合も上限まで待ち、上限の時点でもう一度受信します。上限を過ぎた場合は、それまでに受信したメッセージを出力して正常終了します。進行中の受信と削除は上限で打ち切らないため、通信に時間がかかると終了は上限より遅くなります。`--wait-timeout` を省略すると上限なしで待ちます。

`--wait` の結果も、受信を終えてから 1 つの JSON 配列として出力します。受信したメッセージを 1 件ずつ逐次処理したい場合は、`--count 1 --wait` をシェルのループから繰り返し実行してください。

### 削除

`--delete` を指定すると、受信したメッセージをキューから削除し、出力の `Deleted` を `true` にします。受信と同時に処理を完了できる場合に使います。

`--delete` を指定しない場合、メッセージはキューに残ります。処理を終えたら出力の `ID` を `skr simplemq-api delete-message` に指定して削除します。処理に時間がかかる場合は `skr simplemq-api extend-message-timeout` で可視性タイムアウトを延長します。

### Base64 ではない本文

`skr simplemq send` 以外で送信されたメッセージは、本文が Base64 とは限りません。次の本文はデコードせず、API が返した本文をそのまま `Content` に出力して、`Decoded` を `false` にします。エラーにはなりません。

- Base64 として解釈できない本文
- Base64 をデコードした結果が UTF-8 の文字列にならない本文 (バイナリデータなど)

`HelloSimpleMQ` のように Base64 の文字だけで構成された本文を Base64 にエンコードせず送信した場合、長さによっては Base64 として解釈できてしまいます。送信側と受信側で、Base64 にエンコードするかどうかを揃えてください。

### 途中で失敗した場合

受信や削除の途中で失敗した場合、および `Ctrl-C` などで中断した場合は、それまでに受信したメッセージを出力したうえでエラーを表示し、終了コード 1 で終了します。受信済みのメッセージは、可視性タイムアウトまでほかの受信リクエストへ配信されません。出力を捨てずに処理できるよう、この動作にしています。削除に失敗したメッセージは `Deleted` が `false` です。

## 使用例

位置引数の本文を送信し、受信して削除します。

```console
$ skr simplemq send --queue-name my-queue --api-key-file simplemq.key 'Hello, SimpleMQ'
$ skr simplemq receive --queue-name my-queue --api-key-file simplemq.key --delete --query-raw '.[0].Content'
Hello, SimpleMQ
```

ファイルの各行を 1 件ずつ送信し、3 件届くまで最大 30 秒待って受信します。

```console
$ skr simplemq send --queue-name my-queue --api-key-file simplemq.key --content-file messages.txt --each-line
$ skr simplemq receive --queue-name my-queue --api-key-file simplemq.key --count 3 --wait --wait-timeout 30s --delete
```

ほかのコマンドが出力し続ける行を、標準入力から読み取るたびに送信します。

```console
$ tail -F app.log | skr simplemq send --queue-name my-queue --api-key-file simplemq.key --content-file - --each-line
```

ほかのコマンドが出力した JSON 値を、標準入力から 1 値ずつ送信します。

```console
$ jq -c '.[]' events.json | skr simplemq send --queue-name my-queue --api-key-file simplemq.key --content-file - --each-json
```

## エラーと対処

| 状況 | 対処 |
| --- | --- |
| API キーのファイルを読み込めない、または内容が空 | `--api-key-file` のパスと内容を確認します。キーは `skr simplemq-api rotate-api-key` で発行します。 |
| 認証エラーで送受信に失敗する | キュー名と API キーの組み合わせを確認します。API キーを再発行すると、以前のキーは無効になります。 |
| `--each-json` で JSON 値を解析できない | エラーに表示された件数の位置にある値を確認します。それより前の値は送信済みです。 |
| メッセージ本文が長すぎる | エラーに表示された件数の位置にある本文を短くします。それより前の本文は送信済みです。 |
| 受信結果が空の配列になる | 受信できるメッセージがありません。ほかの受信者が受信済みで可視性タイムアウト中の場合もあります。`--wait` で届くまで待てます。 |
| `Decoded` が `false` になる | 本文が Base64 ではありません。「Base64 ではない本文」を参照してください。 |
