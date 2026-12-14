# Container Registry API コマンド設計

## 範囲と配置

`container-registry-api` は `service/iaas/containerregistry` の high-level service と `api/iaas.ContainerRegistryAPI` を組み合わせます。Container Registry は CommonServiceItem を使うグローバルリソースのため、`iaas-api` のゾーン指定型リソースとは別のルートコマンドにします。パッケージは `internal/containerregistryapi`、CLI の SDK client factory と Runtime 接続は `internal/cli/containerregistry.go` に置きます。設計判断は [ADR 0034](../adr/0034-container-registry-api-commands.md) に記録しています。

## コマンド構成

以下のコマンドは `skr container-registry-api` に続けて指定します。`<id>`、`<registry-id>`、`<user-name>` は位置引数であり、`--registry-id` などのフラグではありません。角括弧は任意の入力を示します。

| コマンド | SDK 操作 | 入力・出力 |
| --- | --- | --- |
| `registry list [--request JSON]` | `FindWithContext` | 任意の検索条件 JSON。結果はレジストリ配列です |
| `registry create --name NAME` または `registry create --request JSON` | `CreateWithContext` | 個別フラグまたは限定した作成 JSON。結果はレジストリです |
| `registry read <id>` | `ReadWithContext` | レジストリ ID。結果はレジストリです |
| `registry update <id> --request JSON` | `ContainerRegistryAPI.Read` / `Update` | 現在値と SettingsHash を保持する部分更新です。ユーザー同期は行いません |
| `registry delete <id>` | `DeleteWithContext` | レジストリ ID。成功時の出力はありません |
| `registry user list <registry-id>` | `ContainerRegistryAPI.ListUsers` | ユーザー名と権限の配列。パスワードは出力しません |
| `registry user add <registry-id> --user-name NAME --permission PERMISSION --password-file PATH` | `ContainerRegistryAPI.AddUser` | レジストリ ID は位置引数です。ユーザー名、権限、パスワードファイルは必須フラグです |
| `registry user update <registry-id> <user-name> [--permission PERMISSION] [--password-file PATH]` | `ContainerRegistryAPI.UpdateUser` | `--permission` および／または `--password-file` が必要です |
| `registry user delete <registry-id> <user-name>` | `ContainerRegistryAPI.DeleteUser` | 識別子。成功時の出力はありません |

## リクエストと秘密情報

作成は `--name` と任意の `--description`、`--icon-id`、`--virtual-domain` でも指定できます。個別フラグと `--request` は相互排他です。タグは JSON 入力だけで指定します。パスワード単独の更新では対象ユーザーの現在の権限を読み取り、更新要求に保持します。

レジストリ作成では、SDK `CreateRequest` のうち `Name`、`Description`、`Tags`、`IconID`、`VirtualDomain` のみを受け付けます。`Name` は共通リソース名とレジストリ接続名の両方に設定します。更新では `Description`、`Tags`、`IconID`、`VirtualDomain` のポインター項目のみを受け付けます。どちらも `--request` にインライン JSON または `@path.json` で指定します。未知フィールドを拒否し、ユーザーやパスワードをリクエスト JSON から受け付けません。`AccessLevel` は SDK で deprecated とされ、現行マニュアルの公開設定の変更時期も踏まえて公開しません。

ユーザー追加・更新は独立したスカラー値と秘密情報ファイルで構成します。パスワード値は CLI 引数に含めず、ファイルまたは `-` による標準入力から読みます。ユーザー一覧の出力型はユーザー名・権限だけを含み、パスワードの値を含みません。

## 検証

`internal/containerregistryapi` のテストは、入力の型の `Request` (入力の検証と API リクエストの組み立て) と `Call` (API 呼び出し) を fake API で直接確認します。パスワードファイルの読み込みと、秘密情報を含まないエラーもこの package で確認します。SDK の caller test は公開 `iaas.APICaller` を通じて SDK の Container Registry API 操作とレスポンス変換を検証します。JSON の厳密なデコードは `internal/core` のテストで確認し、`internal/cli` には container-registry-api 専用のテストを置きません。`test/e2e/container-registry-api` は testing.T ベースのライブシナリオ ([ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md)) で、ユニークなレジストリ・ユーザーを作成して照合し、今回作成した対象だけを削除します。

ビルド済み CLI とプロファイルディレクトリの `skr-e2e` プロファイルを確認し、ライブ API に接続する操作を承認した場合のみ、次のコマンドを実行します。

```console
$ go build -o skr ./cmd/skr
$ SKR_E2E=1 go test ./test/e2e/container-registry-api/
```

テストは helper が `SAKURA_PROFILE` に `skr-e2e` を設定するため、プロファイルディレクトリの `skr-e2e` プロファイルで認証します。`SKR_E2E` を設定しない場合や `skr-e2e` プロファイルが存在しない場合はテストがスキップされ、通常の `go test` では実環境を変更しません。

シナリオはランダム名のレジストリとユーザーを作成し、レジストリの説明とユーザー権限を更新してから両方を削除します。既存名との衝突を検出した場合や識別情報が一致しない場合は変更せず停止します。途中で失敗した場合は、作成されたレジストリとユーザーだけを削除します。後片付けは各リソースの作成直後に、削除と不在確認を含む `defer` としてその場で登録します。コマンドの入出力証跡は Git 管理外の `e2e-output/` 配下に Markdown で保存します。パスワードは保護されたファイルから読み込み、引数や証跡に含めません。
