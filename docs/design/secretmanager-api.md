# SecretManager API コマンド設計

## 対象範囲

`secretmanager-api` は SDK `github.com/sacloud/sacloud-sdk-go v0.3.1` のシークレットマネージャー (Secret Manager) を操作します。コマンド名は operationId から機械派生します ([ADR 0074](../adr/0074-api-command-name-structure.md))。公開する操作は次のとおりです。

| リソース | 実装操作 |
| --- | --- |
| `vault` | `list-vaults`、`read-vault`、`create-vault`、`update-vault`、`delete-vault` |
| `secret` | `list-vault-secrets`、`create-vault-secret`、`delete-vault-secret`、`unveil-secret` |

シークレットマネージャーは KMS キーで暗号化したシークレットを契約単位で保管し、シークレットは最新を含む複数世代を保持します。シークレットの作成は upsert で、同名シークレットへの作成は新しいバージョンの登録として扱われます。Vault 単位で課金が行われ、Vault が作成されてから削除されるまでの間課金されます。保管できるシークレット数、保持できる世代数、API のレート制限などの上限は[シークレットマネージャー基本情報](https://manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html)を参照してください。

シークレットの値の取得は `unveil-secret` で行います。SDK のシークレット取得 API は `unveil` のみを提供し、値を返す read 操作はありません。バージョンを指定しない場合は最新バージョンを取得します。

API エンドポイントは `https://secure.sakura.ad.jp/cloud/zone/{ゾーン名}/api/cloud/1.1/secretmanager` で、全ゾーンで利用できます。コマンドはゾーン引数を持たず、SDK の既定値を使います。エンドポイントは `SAKURA_ENDPOINTS_SECRETMANAGER` 環境変数で変更できます（[SecretManager API](https://manual.sakura.ad.jp/api/cloud/security-encryption/#tag/secretmanager-vault)）。

## パッケージと生成

操作は `api/commands/secretmanager-vault.json` と `api/commands/secretmanager-secret.json` で明示し、`make generate` から `internal/secretmanagerapi/` に生成します。生成するのは `vault` の全操作と `list-vault-secrets`、`delete-vault-secret` のコマンドと、API interface、factory、Runtime です。`internal/cli/` の配線は `make generate` から生成し、設定との一致を `internal/apigen` の `TestRepositoryGeneratedFilesAreUpToDate` で確認します。

次の操作は設定で `handwritten_input: true` を指定し、入力の型 `<操作名>Input` を `internal/secretmanagerapi/commands.go` に手書きします。

- `secret create`: シークレットの値を引数やインライン JSON で受け取らないため。値は `--value-file` (パスまたは `-` で標準入力) から読み込みます。
- `secret unveil`: 取得した値を JSON にせずそのまま標準出力へ出力するため。`--query` は適用しません。

SDK のシークレット操作は Vault スコープのクライアント (`NewSecretOp(client, vaultId)`) で提供されます。CLI では Vault ID を位置引数で受け付けるため、`secretOp` アダプタがメソッド引数の Vault ID から SDK の Vault スコープクライアントを生成して委譲します。

手書き操作でも API interface、factory、`Commands` 型のフィールドは生成コードと共有し、Runtime は共有の型 `core.Runtime` を使います。型名全体の衝突は `internal/apigen` の設定検証で拒否します。

生成コードを直接編集せず、設定を変更して再生成します。入力の型の処理 (値の読み込み、正規化、API 呼び出し) は `internal/secretmanagerapi/` の単体テストで確認します。`--request` の JSON から SDK が送信する wire body までの round-trip は同じ package の `TestVaultCreateInputJSONRequestRoundTrip` で確認します。CLI の配線とヘルプは生成器の設定検証と `make generate` の一致検査で確認します。

## 入力と秘密情報

- Vault の作成は `--name` (必須)、`--description`、`--kms-key-id` (必須) の個別フラグか、`--request` JSON (`@path.json` または `-`) を受け付けます。両経路は併用できません。`--kms-key-id` にはシークレットの暗号化に使う既存の KMS キー ID を指定します。Tags は `--request` JSON でのみ指定できます。
- Vault の更新は `--name` (必須) と `--description` の個別フラグか、`--request` JSON (`@path.json` または `-`) を受け付けます。API の更新リクエストは `Name` が必須で、`Description` は指定した場合だけ本文に含まれ、`Tags` は常に本文に含まれます。個別フラグのみでの更新ではタグをクリアしないよう、`Tags` を指定しない個別フラグ経路は SDK の入力モデルで null (タグのクリア) として送信します。タグを設定・維持する場合は `--request` JSON で `Tags` を指定します。
- `secret create` はシークレット名を `--name` (必須) で、値を `--value-file` (パスまたは `-` で標準入力) から受け取ります。値をコマンド引数に含めることはできません。値の前後の空白は正規化してから API へ送ります。同名シークレットが存在する場合は新しいバージョンとして登録されます (upsert)。
- `secret unveil` は Vault ID とシークレット名を位置引数で受け取り、`--secret-version` でバージョンを指定できます。省略時は最新バージョンを取得します。取得した値はそのまま標準出力へ出力し、`--query` は適用しません。出力に秘密情報が含まれるため、リダイレクト先とシェル履歴の取り扱いに注意してください。

シークレットの値の入力解析で発生したエラーは、入力値を含まないメッセージで表示します。

## 出力

SecretManager API の応答フィールドは PascalCase (`ID`、`Name`、`KmsKeyID`、`LatestVersion` など) です。`vault` の全操作と `list-vault-secrets`、`create-vault-secret` の出力は JSON で、`--query` による加工に対応します。`list-vault-secrets` はシークレットの値を含まないメタデータ (`Name`、`LatestVersion`) を返します。`unveil-secret` のみ値をそのまま標準出力へ出力します。

## ライブ E2E と後片付け

`test/e2e/secretmanager-api/` はビルド済み CLI を呼び出す testing.T ベースのシナリオテストです（[ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md)）。シナリオはテスト専用の KMS キー作成から、Vault 作成、参照、一覧、更新、シークレットの作成 (2 回で upsert とバージョン増加を確認)、unveil、シークレット削除、Vault 削除までを検証します。`secret unveil` の出力にはシークレットの値が含まれるため、実行記録からは非表示にします。

```console
$ SKR_E2E=1 go test ./test/e2e/secretmanager-api/ -run TestScenarioSecretManager
```

実行には `SKR_E2E` の設定と `skr-e2e` プロファイルが必要です。シナリオは作成前に同名 Vault が存在しないことを確認します。Vault 作成に必要な KMS キーはテスト専用の生成モードで作成します。後片付けでは Vault とシークレットを削除します。その後、KMS キーの ID・名前・状態を再確認して削除を予約し、`pending_destruction` を確認します。既存の KMS キーは変更しません。2026-10-30 のライブ記録は変更前の実装に対する結果です。当時の実装は KMS キー即時削除コマンドを含みます。この設計変更後のシナリオもライブ実行し、KMS キーの削除予約と `pending_destruction` の確認まで成功しています。ライブ実行では、実 API が存在しないシークレットの削除に 422 を返すことを確認しました。そのため後片付けでは、削除前に不在を確認し、不在なら変更せず終了します。

sakumock を使った CLI と SDK の統合テストは `internal/cli/secretmanager_test.go` で、手書き処理の単体テストは `internal/secretmanagerapi/commands_test.go` で確認します。

## 高レベルコマンド (`skr secretmanager`)

シークレットを環境変数としてコマンドへ渡す操作は、高レベルコマンド `skr secretmanager` の `exec` と `export` が担います ([ADR 0098](../adr/0098-secretmanager-high-level-exec-export.md))。利用者向けの説明は[ユーザーズマニュアル](../manual/secretmanager.md)にあります。

- 実装は `internal/secretmanager/` に手書きで置きます。`spec.go` が `--secret` の解析、`env.go` がシークレットの取得と環境変数への変換・`export` 文の出力・環境変数の合成、`commands.go` が入力の型 (`ExecInput`、`ExportInput`) とコマンドの定義、`exec_unix.go` と `exec_other.go` が OS ごとのコマンド実行です。
- `--secret` は `internal/textjson` の簡易表記 ([ADR 0078](../adr/0078-shared-text-to-json-notation.md)) で解析します。キーは `name` (必須)、`version`、`json`、`prefix` です。`version` は 1 以上の整数、`json` は `true` または `false` だけを受け付けます。
- 値の取得は `Unveiler` interface (`Unveil(ctx, vaultID, name, version)`) で受け、CLI の配線 (`internal/cli/secretmanager.go`) が `secretmanagerapi.NewSecretAPI` を注入します。`--secret` の指定順に 1 件ずつ取得し、割り込みシグナルで取得を中断します。タイムアウトは SDK の既定値に従います。
- 環境変数名は `prefix` とシークレット名 (または JSON のキー) を連結し、`[^A-Za-z0-9_]` を `_` に置き換えて大文字にします。結果が `^[A-Z_][A-Z0-9_]*$` に一致しない場合と、名前が重複する場合はエラーにします。値に NUL 文字を含む場合もエラーにします。
- `json=true` の値は `encoding/json` で `UseNumber` を有効にして解析します。トップレベルはオブジェクトに限り、キーの値は文字列・数値・真偽値を受け付けます。オブジェクトの後ろの余分なデータは拒否します。同じキーが複数ある JSON は、標準ライブラリの挙動どおり後ろの値を使います。
- `exec` は `--secret` の解析、コマンドの探索 (`exec.LookPath`)、シークレットの取得の順に処理し、取得前のエラーでは API を呼びません。Unix 系 OS では `syscall.Exec` でプロセスを置き換えます。それ以外の OS では子プロセスとして実行し、終了コードを `secretmanager.ExitError` で返します。CLI の実行関数 (`internal/cli/cli.go`) は `ExitError` をメッセージなしの終了コードとして扱います。
- `export` の値は単一引用符で囲み、単一引用符を `'\''` に置き換えます。出力は環境変数名の昇順で、全件の取得と変換に成功してから一度に書き出します。
- エラーメッセージにはシークレットの値と `--secret` の入力値を含めません。
- コマンドは入力の型と共通の実行処理 `core.Command` で構成します。`Request` が `--secret` の解析と、`exec` ではコマンドの探索までを行い、`Call` がシークレットの取得と、コマンドの実行または `export` 文の組み立てを行います。`export` は `export` 文を `core.RawOutput` で返します。`--query` と `--query-raw` は適用されません。`exec` は出力する値を持たず、プロセスの置き換えと終了コードの返却を `Call` の中で行います。
- 単体テストは `internal/secretmanager/` にあり、kong を使わずに入力の型へ値を設定して `Request` と `Call` を直接呼び出します。`--secret` の解析、環境変数名の変換、JSON の展開、重複と不正な値の拒否、エラーメッセージに値が含まれないこと、`export` 文をシェルで評価した結果、プロセスの置き換え (テストバイナリの再実行) を確認します。コマンドの確認では、`exec` のプロセスの置き換えを記録に差し替え、取得前のエラーでコマンドを実行しないこと、実行するコマンドに渡る引数と環境変数、終了コードの伝搬、`export` が取得に失敗したときに値を返さないことを確認します。CLI から起動するテストは置かず、sakumock と実際の SDK を通す確認は E2E のシナリオで行います。Unix 系以外の OS の実行経路はビルドのみ確認しています。
- ライブ E2E は `test/e2e/secretmanager-api` のシナリオに含めます。シナリオが作成したシークレットに対し、`export` の出力が最新バージョンの値の `export` 文と一致すること、`exec` で実行した `sh` に最新バージョンとバージョン 1 の値が環境変数として渡ること、コマンドの終了コードがそのまま返りエラーメッセージを出力しないことを確認します。`export` の標準出力は実行記録から非表示にします。`exec` の照合では期待値を引数に含めず、テストプロセスの環境変数経由で `sh` に渡して比較するため、値は実行記録に残りません。

## 参考資料

- [シークレットマネージャー基本情報](https://manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html)
- [SecretManager API](https://manual.sakura.ad.jp/api/cloud/security-encryption/#tag/secretmanager-vault)
- [SecretManager / sacloud-sdk-go v0.3.1](https://github.com/sacloud/sacloud-sdk-go/tree/v0.3.1/api/secretmanager)
