# SimpleMQ 高レベルコマンド設計

- Status: Accepted
- SDK: `github.com/sacloud/sacloud-sdk-go v0.7.1`
- ADR: [0100](../adr/0100-simplemq-high-level-send-receive.md)

低レベルの `skr simplemq-api` の設計は [SimpleMQ API コマンド設計](simplemq-api.md) を参照してください。

## コマンド

```text
skr simplemq send    --queue-name NAME --api-key-file FILE|- [--content-file FILE|-] [--each-line | --each-json] [CONTENT]
skr simplemq receive --queue-name NAME --api-key-file FILE|- [--count N] [--wait [--wait-timeout D] [--interval D]] [--delete]
```

## 構成

| ファイル | 役割 |
| --- | --- |
| `internal/simplemq/send.go` | 入力を 1 件ずつ返す分割 (`Contents`) と、Base64 エンコードを伴う逐次送信 (`Send`) |
| `internal/simplemq/receive.go` | 受信の繰り返し、Base64 デコード、削除 (`Receive`) |
| `internal/simplemq/commands.go` | kong のコマンド定義、入力の検証、出力 |
| `internal/cli/simplemq_highlevel.go` | Runtime と API クライアント構築処理の接続 |

service 層の関数は `MessageAPI` interface (`Send`、`Receive`、`Delete`) を受け取ります。CLI では `simplemqapi.NewMessageAPI` が返すクライアントを渡すため、API キーの読み込み (ファイル、標準入力、前後の空白の除去、空の拒否) は低レベルコマンドと同じ処理です。

## 入力

`send` の本文の指定と分割は次のとおりです。

| 指定 | 本文 |
| --- | --- |
| 位置引数 `CONTENT` | 引数の文字列 1 件 |
| `--content-file` | 入力全体を 1 件。前後の空白と改行を保持します |
| `--content-file` と `--each-line` | 1 行を 1 件。行末の改行 (`\n`、`\r\n`) を除き、空行は送信しません |
| `--content-file` と `--each-json` | JSON 値 1 つを 1 件。値の表記は入力のまま保持します |

フラグの組み合わせの検証とファイルを開く処理を終えてから API クライアントを構築するため、指定に誤りがある場合は API キーを読み込みません。

`Contents` は本文を 1 件ずつ返すイテレーターです。`--each-line` と `--each-json` では、入力を最後まで読まず 1 件ごとに返します。`Send` は 1 件を受け取るたびに Base64 へエンコードします。続けて、API 定義から生成された検証 (`message.MessageContent` の `Validate`) で長さを確認し、送信して結果を出力します。上限の値はコードに持たず、SDK の更新に追従します。読み取り、解析、検証、送信、出力のいずれかに失敗した時点でエラーを返し、残りの入力は処理しません。入力を最後まで読んでも本文が 1 件もない場合は、エラーです。エラーメッセージには入力の内容を含めません。`--each-line` の行の読み込みには、メモリ保護のための実装上の上限があります。

`send` は割り込みシグナルを捕捉しません。標準入力の読み取りを待っているあいだは context のキャンセルで中断できないため、シグナルの既定の動作でプロセスを終了させます。

`receive` は `--count` が 1 以上、`--interval` が 0 より大きいこと、`--wait-timeout` が 0 以上で `--wait` と組み合わされていることを検証します。

## 受信の繰り返し

`Receive` は次の順に処理します。

1. 受信済みの件数が `Count` に達していれば終了します。
2. context がキャンセルされていれば、受信済みのメッセージとエラーを返します。
3. API で受信します。失敗した場合は、受信済みのメッセージとエラーを返します。
4. 応答が空の場合、`Wait` が無効なら終了します。有効なら、`WaitTimeout` の期限を過ぎていれば終了します。過ぎていなければ、`Interval` と期限までの残り時間の短いほうだけ待って 1. に戻ります。期限の時点でもう一度受信するためです。
5. 応答のメッセージをすべて結果に加えます。`Delete` が有効なら、加えたメッセージを順に削除します。削除に失敗した場合は、受信済みのメッセージとエラーを返します。削除のあと `WaitTimeout` の期限を過ぎていれば終了します。

`WaitTimeout` の期限は待機と次の受信の開始に適用し、進行中の受信と削除の通信には適用しません。応答を受け取る前に通信を打ち切ると、配信済みのメッセージを出力できないまま可視性タイムアウトに入るためです。通信そのもののタイムアウトは SDK の設定に従います。期限切れは正常終了、外部からのキャンセルはエラーです。

コマンドは `SIGINT` と `SIGTERM` で context をキャンセルします。エラーの場合も、受信済みのメッセージが 1 件以上あれば出力してからエラーを返します。`send` は 1 件を送信するたびに出力するため、エラーの時点で送信済みの分は出力済みです。

## 出力

`send` は `ID`、`CreatedAt`、`UpdatedAt`、`ExpiresAt` を持つ JSON オブジェクトを、送信した 1 件ごとに出力します。`receive` は `ID`、`Content`、`Decoded`、`Deleted`、`CreatedAt`、`UpdatedAt`、`ExpiresAt`、`AcquiredAt`、`VisibilityTimeoutAt` を持つ要素の配列を出力します。時刻は API のエポックミリ秒を日時に変換します。`receive` はメッセージがない場合も `null` ではなく空の配列を出力します。

## 検証

- `internal/simplemq` の単体テスト: 分割、Base64、受信の繰り返し (時計と待機を差し替え)、途中の失敗、入力の相互排他と必須項目。
- `internal/cli` の `TestSimpleMQSendReceiveWithSakumock`: strict モードの sakumock と実際の SDK を通します。高レベルと低レベルの相互運用、`--count`、`--delete`、`--wait-timeout`、`--query-raw`、認証エラーを確認します。Base64 の文字以外を含む本文は送信前の検証で拒否されるため、エンコードせずに送信するとテストが失敗します。
- チュートリアル [simplemq-api.md](../manual/tutorials/simplemq-api.md) の harness: 送受信の手順を sakumock に対して実行します。

## ライブ E2E

シナリオは `test/e2e/simplemq/scenario_send_receive_test.go` (`TestScenarioSimpleMQSendReceive`) です。専用のキュー 1 個を作成して API キーを発行し、Base64 の文字以外を含む本文の送受信と削除、`--each-line` による 2 件の送信、`--count 2` での受信と削除、メッセージ数が 0 であることを確認します。後片付けでは、保持した ID のキューを読み直して名前と説明を照合してから、メッセージを消去してキューを削除し、一覧に残っていないことを確認します。作成するリソースはキュー 1 個で、メッセージは 3 件です。

実環境に対する実行は未実施です。網羅表 (`test/e2e/command-coverage/baseline.txt`) では `implemented` としています。2026-12-04 に、次の手順で sakumock を相手にシナリオ全体をドライランし、成功することを確認しました。ドライランは実環境に接続しません。

```console
$ go build -o /tmp/sakumock-simplemq github.com/sacloud/sakumock/simplemq/cmd/sakumock-simplemq
$ /tmp/sakumock-simplemq --strict --addr 127.0.0.1:18089 &
$ mkdir -p /tmp/dryrun-profile/skr-e2e
$ echo '{"AccessToken":"dummy-token","AccessTokenSecret":"dummy-secret"}' > /tmp/dryrun-profile/skr-e2e/config.json
$ make build
$ SKR_E2E=1 SAKURA_PROFILE_DIR=/tmp/dryrun-profile \
    SAKURA_ENDPOINTS_SIMPLE_MQ_QUEUE=http://127.0.0.1:18089 \
    SAKURA_ENDPOINTS_SIMPLE_MQ_MESSAGE=http://127.0.0.1:18089 \
    go test ./test/e2e/simplemq/ -run 'TestScenarioSimpleMQSendReceive$' -count=1
```

ドライランでも helper は `test/e2e/simplemq/e2e-output/simplemq-<実行日時>.md` に実行記録を保存します。網羅表のテスト (`TestReportEvidenceCoverage`) は実行記録をライブの記録として収集し、`implemented` のコマンドが現れると失敗します。ドライランを終えたら、今回生成された記録のファイルだけを削除してください。helper がテストの出力に `report file:` として表示するパスが対象です。sakumock での成功を理由に、網羅表を `live` に変更しないでください。

`SAKURA_PROFILE_DIR` にダミーの `skr-e2e` プロファイルを置くことで、実環境の認証情報を使わずに helper の前提を満たします。既存の `TestScenarioSimpleMQ` は sakumock との差分のためドライランできません ([sakumock の既知の差分と未整備](sakumock-gaps.md))。
