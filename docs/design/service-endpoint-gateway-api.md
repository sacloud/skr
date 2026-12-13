# Service Endpoint Gateway API コマンド設計

## 対象範囲

`service-endpoint-gateway-api` は SDK `github.com/sacloud/sacloud-sdk-go v0.8.0` のサービスエンドポイントゲートウェイを操作します。サービスエンドポイントゲートウェイはスイッチの拡張機能で、プライベートネットワーク内からオブジェクトストレージやコンテナレジストリなどのマネージドサービスへ閉域接続します。スイッチ単体が対象で、ルータ＋スイッチでは利用できません。1 つのスイッチに対して複数のサービスエンドポイントゲートウェイは作成できません。

公開する操作は次のとおりです。コマンド名は operationId から機械派生します ([ADR 0074](../adr/0074-api-command-name-structure.md))。

| 操作名 |
| --- |
| `list-service-endpoint-gateways`、`read-service-endpoint-gateway`、`create-service-endpoint-gateway`、`update-service-endpoint-gateway`、`apply-service-endpoint-gateway-config`、`delete-service-endpoint-gateway` |
| `read-service-endpoint-gateway-interface` |
| `read-service-endpoint-gateway-power-status`、`power-on-service-endpoint-gateway`、`power-off-service-endpoint-gateway`、`reset-service-endpoint-gateway` |

作成の入力経路は [ADR 0070](../adr/0070-service-endpoint-gateway-create-input.md) に従います。

API エンドポイントは `https://secure.sakura.ad.jp/cloud/zone/{ゾーン名}/api/cloud/1.1/` 配下です。コマンドはゾーン引数を持たず、SDK 認証設定のゾーン (プロファイルの `Zone` または `SAKURA_ZONE` 環境変数) を使います。未設定の場合の既定値は is1a です。エンドポイントは `SAKURA_ENDPOINTS_SERVICE_ENDPOINT_GATEWAY` 環境変数で変更できます。ゾーンを設定した場合はエンドポイントの上書きが無効になるため、注意してください。SDK プロファイル、または `SAKURA_ACCESS_TOKEN` / `SAKURA_ACCESS_TOKEN_SECRET` 環境変数で認証します。

## パッケージと生成

操作の大半は `api/commands/service-endpoint-gateway.json` で明示します。コマンドコードは `make generate` から `internal/serviceendpointgatewayapi/service_endpoint_gateway_api_generated.go` に生成します。生成するのは `list-service-endpoint-gateways`、`read-service-endpoint-gateway`、`update-service-endpoint-gateway`、`apply-service-endpoint-gateway-config`、`delete-service-endpoint-gateway`、`read-service-endpoint-gateway-interface` と、電源操作の 4 操作です。API interface と factory も生成します。出力などの共通処理は、共有の `core.Runtime` で受け取ります。`internal/cli/` の配線は `make generate` から生成し、設定との一致を `internal/apigen` の `TestRepositoryGeneratedFilesAreUpToDate` で確認します。

次の操作は設定で `handwritten_input: true` を指定し、入力の型 `<操作名>Input` を `internal/serviceendpointgatewayapi/commands.go` に手書きします。

- `create-service-endpoint-gateway`: 個別フラグと `--request` JSON の両経路を設けるため ([ADR 0070](../adr/0070-service-endpoint-gateway-create-input.md))。

手書き操作でも API interface、factory、`Commands` 型のフィールドは生成コードと共有し、Runtime は共有の型 `core.Runtime` を使います。型名全体の衝突は `internal/apigen` の設定検証で拒否します。

生成コードを直接編集せず、設定を変更して再生成します。入力の型の処理 (個別フラグと `--request` の排他、既定値の補完、API リクエストの組み立て) は `internal/serviceendpointgatewayapi/` の単体テストで確認します。CLI の配線とヘルプは生成器の設定検証と `make generate` の一致検査で確認します。

## 入力

- 作成は、必須の `--switch-id` と `--network-mask-len`、任意で繰り返し指定できる `--server-ip` の個別フラグか、`--request` JSON (`@path.json` 形式に対応) を受け付けます。両経路は併用できません。
- `--network-mask-len` はゲートウェイに割り当てるサブネットマスク長、`--server-ip` はゲートウェイに割り当てる IPv4 アドレス (ゲートウェイアドレス) です。`--server-ip` は指定順に API リクエストの `Servers` 配列を組み立てます。未指定の場合は空配列を送ります。
- `--request` は、利用者が指定する備考情報 (`Appliance.Remark`) のみを受け付けます。`Class` と `Plan` は自動設定されるため JSON に含める必要がありません。スイッチ ID、ネットマスク長、サーバー配列の指定はデコード時に検証します。
- サーバー IP の形式、サブネットへの所属、スイッチの種類は CLI で検証せず、API の応答に委ねます。
- 設定の更新は `--request` JSON のみを受け付けます。`Settings` は有効化するサービスごとに構造が異なり、全体置換であることをヘルプに明記します。既存の設定を維持したい項目は JSON に再指定してください。`EnabledServices` には接続先マネージドサービスを `Type` と `Config` で指定します。設定の反映は `apply-service-endpoint-gateway-config` で行い、変更時はゲートウェイ経由の通信が一時的に中断することがあります。

API キーやトークンを引数に受け付ける操作はありません。CLI の認証情報は SDK プロファイルまたは既存の SDK 認証機構から読み込みます。

## 出力

API の応答フィールドは PascalCase です。ゲートウェイ本体とインターフェースの操作、電源状態の参照・投入の出力は JSON で、`--query` による加工に対応します。`apply-service-endpoint-gateway-config`、`delete-service-endpoint-gateway`、`power-off-service-endpoint-gateway`、`reset-service-endpoint-gateway` は応答本文を出力しません。作成・読み取りの応答は `Appliance` 配下に本体を含みます。

## ライブ E2E と後片付け

`test/e2e/service-endpoint-gateway-api/` はビルド済み CLI を呼び出す testing.T ベースのシナリオテストです（[ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md)）。

```console
$ SKR_E2E=1 go test ./test/e2e/service-endpoint-gateway-api/ -run TestScenarioServiceEndpointGateway
```

実行には `SKR_E2E` の設定と `skr-e2e` プロファイルが必要です。シナリオは接続先スイッチの作成から、ゲートウェイの作成、参照、一覧、電源操作、設定更新と反映、削除と不在確認までを検証します。作成するのはスイッチ 1 件とゲートウェイ 1 件のみで、テスト関数内の `defer` で削除と不在確認まで行います。サービスエンドポイントゲートウェイは作成から削除まで課金される可能性があります。

`is1b` はスイッチのゾーン内上限が 1/1 のため、シナリオは上限が緩い `is1c` を使います。ゲートウェイはゾーン引数を持たず、`SAKURA_ZONE` 環境変数でスイッチと同じゾーンに合わせます。update 直後の反映 (`apply-service-endpoint-gateway-config`) は一時的に失敗することがあるため、シナリオは期限までリトライします。

`read-service-endpoint-gateway-interface` はライブ検証をしていません。openapi の `Appliance.Interfaces` 定義には interface 自身の ID フィールドがなく、パスパラメータの `interfaceID` に指定できる値を応答から取得できないためです (接続先スイッチの ID を指定するとライブ API は 404 を返します)。詳細は [#189](https://github.com/sacloud/skr/issues/189) を参照してください。

コマンド単位の統合の確認は `test/e2e/service-endpoint-gateway-api/` のシナリオで行います。手書き処理の単体テストは `internal/serviceendpointgatewayapi/commands_test.go` で確認します。

## 参考資料

- [サービスエンドポイントゲートウェイ](https://manual.sakura.ad.jp/cloud/network/switch/seg.html)
- [概要](https://manual.sakura.ad.jp/cloud/network/switch/seg/about.html)
- [クイックスタート](https://manual.sakura.ad.jp/cloud/network/switch/seg/getting_started.html)
- [サービスエンドポイントゲートウェイ / sacloud-sdk-go v0.8.0](https://github.com/sacloud/sacloud-sdk-go/tree/v0.8.0/api/service-endpoint-gateway)
