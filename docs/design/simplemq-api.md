# SimpleMQ API コマンド設計

- Status: Accepted
- SDK: `github.com/sacloud/sacloud-sdk-go v0.3.0`
- ADR: [0010](../adr/0010-simplemq-api-command.md)

## コマンド

コマンド名は operationId から機械派生します ([ADR 0074](../adr/0074-api-command-name-structure.md))。

```text
skr simplemq-api list-queues
skr simplemq-api read-queue <id>
skr simplemq-api create-queue [--name ... | --request ...]
skr simplemq-api update-queue <id> (--visibility-timeout-seconds ... --expire-seconds ... | --request ...)
skr simplemq-api delete-queue <id>
skr simplemq-api read-message-count <id>
skr simplemq-api rotate-api-key <id>
skr simplemq-api clear-queue <id>

skr simplemq-api send-message --queue-name ... --api-key-file ... --content ...
skr simplemq-api receive-message --queue-name ... --api-key-file ...
skr simplemq-api extend-message-timeout --queue-name ... --api-key-file ... <message-id>
skr simplemq-api delete-message --queue-name ... --api-key-file ... <message-id>
```

## SDK 操作との対応

| CLI | SDK operationId | SDK |
| --- | --- | --- |
| `list-queues` | `listQueues` | `QueueAPI.List` |
| `read-queue` | `readQueue` | `QueueAPI.Read` |
| `create-queue` | `createQueue` | `QueueAPI.Create` |
| `update-queue` | `updateQueue` | `QueueAPI.Config` |
| `delete-queue` | `deleteQueue` | `QueueAPI.Delete` |
| `read-message-count` | `readMessageCount` | `QueueAPI.CountMessages` |
| `rotate-api-key` | `rotateAPIKey` | `QueueAPI.RotateAPIKey` |
| `clear-queue` | `clearQueue` | `QueueAPI.ClearMessages` |
| `send-message` | `sendMessage` | `MessageAPI.Send` |
| `receive-message` | `receiveMessage` | `MessageAPI.Receive` |
| `extend-message-timeout` | `extendMessageTimeout` | `MessageAPI.ExtendTimeout` |
| `delete-message` | `deleteMessage` | `MessageAPI.Delete` |

`QueueAPI` は queue API クライアントで作成し、メッセージ操作ではキュー名と API キーを使って
message API クライアントを作成します。キュー管理の API 認証とメッセージ API のキー認証は
SDK が行います。認証情報を含む値を CLI のフラグとして受け取らず、API キーは共有の
`core.SecretFile` でファイルまたは標準入力から読み込みます。前後の空白を除去し、空の内容を拒否します。

## 入力と出力

- `create-queue` は `Name`、任意の `Description` をフラグで受け取れます。タグや Icon などの
  複雑な値には SDK の `CreateQueueRequest` JSON を使います。`Provider.Class` はコマンドが設定します。
  JSON と個別フラグは併用できません。
- `update-queue` は `--visibility-timeout-seconds` と `--expire-seconds` をフラットな CLI フラグで受け取り、
  SDK の `ConfigQueueRequest.CommonServiceItem.Settings` に設定します。JSON の `--request` 経路も維持し、
  `Description`、`Tags`、`Icon` など SDK リクエストのその他の項目を指定できます。個別フラグと JSON は
  併用できません。`VisibilityTimeoutSeconds` は5〜900秒、`ExpireSeconds` は60〜1209600秒です。
- `rotate-api-key` は SDK が返した API キーを `APIKey` フィールドとして通常の出力形式で返します。
- `send-message` は SDK のスカラー引数として本文を受け取ります。SDK OpenAPI 定義では最大256000文字で、
  英数字、`+`、`/`、`=` の文字に制約されています。
- 操作結果は JSON で出力し、`--query` で加工できます。`delete-queue`、`delete-message`、`clear-queue`
  は成功時に出力しません。

## 検証

`internal/simplemqapi` のテストは、手書きの入力の型 (`QueueCreateInput`、`QueueConfigInput`、
`QueueCountMessagesInput`、`QueueRotateAPIKeyInput`) の `Request` と `Call` を fake API で直接呼び出して確認します。
queue の作成では、JSON の Provider の設定、個別フラグと JSON の相互排他、未知のフィールドの扱いを確認します。
設定の変更では、個別フラグの 0 を明示的な値として保持することを確認します。API キーファイルの読み込み失敗と
空のファイルは `NewMessageAPI` で確認します。SDK や sakumock の応答内容そのものは検証しません。
コマンド名の一覧は `internal/cli` の `api_command_operation_names_test.go` で確認します。

## ライブ E2E

SimpleMQ API のライブ E2E は `test/e2e/simplemq` の `scenario_simplemq_test.go` で検証します。
`SKR_E2E` を設定して `go test` を実行すると `skr-e2e` プロファイルでライブ実行し、通常の `go test`
では実行環境を変更しません。

シナリオはランダムな名前と説明値を付けたキューを作成し、設定、API キー発行、メッセージの送信・受信・
可視性タイムアウト延長・削除、メッセージ数を確認します。作成したキューの一覧を
`--query 'map({ID,Name})'` で投影した JSON でも確認し、ID と名前を照合します。実行前に同じキュー名が
ないことを確認し、既存リソースの削除や再利用はしません。後始末では ID、キュー名、説明を再読込で
照合してから、メッセージを消去してキューを削除し、一覧から消えたことを確認します。識別情報の不一致、
読み取り失敗、または削除後の残存を検知した場合は推測で削除せず、エラーを返します。CLI 呼び出しのたびに
説明を付けて実行し、実行記録は helper が Git 管理外の `e2e-output/` 配下の Markdown に保存します。
メッセージ操作用のキーはテスト終了時に削除する一時ファイル経由で扱います。2026-10-05 に承認済みプロファイルでライブ E2E を実行し、キュー作成から
メッセージ操作、キュー削除までのシナリオが成功することを確認しました。
