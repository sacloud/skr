# SecurityControl API コマンド設計

## 対象範囲

`security-control-api` は SDK `github.com/sacloud/sacloud-sdk-go v0.8.0` のセキュリティコントロール (Security Control) を操作します。公開する操作は次のとおりです。

| グループ | 実装操作 |
| --- | --- |
コマンド名は operationId から機械派生します ([ADR 0074](../adr/0074-api-command-name-structure.md))。公開する操作は次のとおりです。

| リソース | 実装操作 |
| --- | --- |
| `activation` | `create-activation`、`read-activation`、`update-activation` |
| `evaluation-rule` | `list-evaluation-rules`、`read-evaluation-rule`、`update-evaluation-rule` |
| `automated-action` | `list-automated-actions`、`read-automated-action`、`create-automated-action`、`update-automated-action`、`delete-automated-action` |

セキュリティコントロールは、プロジェクトのリソース設定を推奨構成と照合して評価し、評価結果をイベントログに記録するサービスです。`create-activation`、`read-activation`、`update-activation` はプロジェクトでの有効化状態を、`list-evaluation-rules`、`read-evaluation-rule`、`update-evaluation-rule` は個別の評価ルールの有効状態と評価対象を、`list-automated-actions`、`read-automated-action`、`create-automated-action`、`update-automated-action`、`delete-automated-action` は評価結果をきっかけに通知やワークフローを実行する自動アクションを扱います。評価結果の確認は[イベントログのセキュリティコントロール画面](https://manual.sakura.ad.jp/cloud/controlpanel/eventlog/security-control.html)でも行えます。

API エンドポイントは `https://secure.sakura.ad.jp/cloud/zone/tk1b/api/securitycontrol/1.0/` で、ゾーン引数は持たず SDK の既定値を使います。エンドポイントは `SAKURA_ENDPOINTS_SECURITY_CONTROL` 環境変数で変更できます。

## パッケージと生成

操作は `api/commands/` 配下の 3 つの設定ファイルで明示し、`make generate` から `internal/securitycontrolapi/` に生成します。設定ファイルは `security-control-activation.json`、`security-control-evaluation-rule.json`、`security-control-automated-action.json` です。生成するのは `activation` の全操作と、`list-evaluation-rules`、`read-evaluation-rule`、`list-automated-actions`、`read-automated-action`、`delete-automated-action` です。API interface と factory も生成対象です。出力などの共通処理は、共有の `core.Runtime` で受け取ります。`internal/cli/` の配線は `make generate` から生成します。

次の操作は設定で `handwritten_input: true` を指定し、入力の型 (`<操作名>Input`) だけを `internal/securitycontrolapi/commands.go` に手書きします。

- `update-evaluation-rule` (`EvaluationRuleUpdateInput`): `--service-principal-id` と `--targets` は API リクエストのフィールドに直接対応せず、SDK の入力補完 (`SetupEvaluationRuleInput`) が組み立てる補助入力のため。個別フラグ経路では SDK の入力補完を呼びます。`--request` は評価ルールのパラメータに秘密情報を含まないため `core.PlainRequestFlag` で受け付けます。
- `create-automated-action` / `update-automated-action` (`AutomatedActionCreateInput` / `AutomatedActionUpdateInput`): アクションの実行先 (`action.actionType`) を `--notification-group-id` か `--workflow-id` のどちらか一方から一意に組み立てるため。実行先ごとのパラメータと相互排他を CLI で検証します。ワークフローの実行引数に秘密情報を含められるため、`--request` は `core.ProtectedRequestFlag` で JSON の直接指定を拒否し、`--args` は `@path` か `-` だけを受け付けます。

手書き操作でも API interface、factory、`Commands` 型のフィールドは生成コードと共有し、Runtime は共有の型 `core.Runtime` を使います。型名全体の衝突は `internal/apigen` の設定検証で拒否します。

生成コードを直接編集せず、設定を変更して再生成します。入力の型の `Request` と `Call` は `internal/securitycontrolapi/commands_test.go` で、入力の値を設定して直接呼び出して確認します。CLI から起動するテストは置きません。

## 入力

- `create-activation` は `--service-principal-id` (必須) を受け付けます。評価対象リソースへのアクセス権限を付与するサービスプリンシパル ID を指定します。
- `update-activation` は `--service-principal-id` (必須) と `--is-active` (必須) を受け付けます。API の更新リクエストは両方のフィールドを送信するため、両方の指定を必須にします。
- `update-evaluation-rule` は `--request` JSON か個別フラグ (`--is-enabled` 必須、`--service-principal-id` と `--targets` 任意) を受け付けます。両経路は併用できません。
  - ルール ID は SDK が公開する 14 種類の `evaluationRuleId` であることを検証します。SDK の入力補完は未知のルール ID で panic するため、CLI で検証してから API を呼び出します。
  - `--service-principal-id` はパラメータを持たないルール (`addon-threat-detections`、`addon-vulnerability-detections`) では拒否します。SDK の入力補完は対応しない値を黙って無視するため、CLI で明示的なエラーにします。
  - `--targets` はパラメータに `zones` または `sites` を持つ 7 ルールでのみ受け付けます。ゾーン対象のルールではゾーン、`objectstorage-bucket-encryption-enabled` ではオブジェクトストレージのサイトを指定します。反復可能なオプション (`--targets is1b --targets tk1b`) で、省略時は空配列 (全ゾーン・全サイト) を送ります。`--targets=` のような空配列の明示指定も、Kong が非 nil のスライスを設定するため指定とみなし、`--request` との併用は排他エラーにします。
  - `--service-principal-id` を省略した場合、SDK の入力補完は空文字列を設定します。API では `servicePrincipalId` を省略すると、有効化時に設定したサービスプリンシパルが使われるため、CLI は空文字列を省略状態に戻して送信します。
  - `--is-enabled` は必須です。ルールの有効状態は更新リクエストで常に送信されます。
- `create-automated-action` と `update-automated-action` は `--request` JSON か個別フラグを受け付けます。両経路は併用できません。
  - 個別フラグでは `--name`、`--execution-condition`、`--is-enabled`、`--service-principal-id` が必須で、実行先として `--notification-group-id` か `--workflow-id` のどちらか一方が必須です。
  - `--revision-id`、`--revision-alias`、`--workflow-name`、`--args` は `--workflow-id` と併用する場合だけ受け付けます。`--notification-group-id` と組み合わせた場合はエラーにします。
  - `--args` はワークフローの実行時に渡す引数の JSON です。引数に秘密情報を含められるため、`@path` で保護したファイルか `-` (標準入力) のみを受け付け、インラインの値は拒否します。`--request` JSON も同様に `@path.json` か `-` のみを受け付けます。
  - `update-automated-action` は `name`、`action`、`executionCondition`、`isEnabled` を自動アクション全体として置き換えます。維持したい項目は `read-automated-action` の結果から再指定してください。
- `list-evaluation-rules` と `list-automated-actions` は `--page-size`、`--next`、`--prev` を受け付けます。すべて任意で、条件なしの一覧は空のパラメータで先頭ページを取得します。`--next` と `--prev` には前回の出力の `nextPageToken` と `prevPageToken` を指定します。

## 出力

応答フィールドは camelCase (`servicePrincipalId`、`isActive`、`automatedActionLimit`、`evaluationRuleId`、`automatedActionId` など) です。全操作の出力は JSON で、`--query` による加工に対応します。一覧操作は `items` と `nextPageToken`、`prevPageToken`、`totalSize` を返します。

## テスト

手書き処理の単体テストは `internal/securitycontrolapi/commands_test.go` で、SDK interface の差し替えstubを使います。CLI 全体を起動して `httptest.NewServer` でエンドポイントを差し替えるテストは置きません。エンドポイントは `SAKURA_ENDPOINTS_SECURITY_CONTROL` 環境変数で上書きできます。

## ライブ E2E

2026-11-06 にライブ E2E を実施しました。2026-11-09 には [ADR 0074](../adr/0074-api-command-name-structure.md) の移行で operationId 派生名に変更したコマンドで再実行し、既存のシナリオの結果を再確認しました。シナリオは `test/e2e/security-control-api/` の testing.T ベースのテストで、共有 helper がビルド済みの skr を実行し、CLI 呼び出しごとに説明を付けて記録します。

- `scenario_activation_test.go`: 有効化状態の読み取り、読み取った値をそのまま送り返す同一値の往復での update、アクティベート済みプロジェクトでの `create-activation` の 409 拒否と、拒否後に状態が変わらないことを確認します。`create-activation` の正常系は未アクティベートのプロジェクトが必要なため未検証で、追跡 Issue #200 で管理します。
- `scenario_evaluation_rule_test.go`: 一覧で SDK が公開する全評価ルールの包含を確認し、`server-no-public-ip` の読み取りが一覧と一致することを確認します。変更前に対象ルールが無効で parameter を持たないこと、有効な自動アクションが存在しないことを確認します。一覧は `nextPageToken` がなくなるまで `--next` で全ページ取得し、途中で取得に失敗した場合はルールを変更せずに終了します。確認後、ルールを `--is-enabled` と `--targets is1b` で一時的に有効化して update と反映を確認します。後片付けでは現在値を再照合し、元の状態なら何もせず、今回設定した値 (有効状態・parameter のサービスプリンシパル ID・ゾーン) と一致する場合だけ `--request` JSON により元の状態 (無効・parameter なし) に戻します。不一致・不正応答では変更 API を呼ばずにテストを失敗させます。
- `scenario_automated_action_test.go`: 一覧を全ページ取得した後、無効状態の自動アクションを作成して読み取り・一覧を確認し、update でも無効状態を維持して応答を検証します。削除の直前に読み取りで ID・名称・指定内容を再照合してから削除し、不在確認まで行います。実行パラメータの通知先グループは環境変数 `SKR_E2E_SECURITY_CONTROL_NOTIFICATION_GROUP_ID` で指定した既存グループを参照のみで使い、未設定のときはスキップします。後片付けで作成したアクションを ID・名称・指定内容・無効状態の照合後に削除し、有効化されている場合は削除せずに失敗します。削除後、一覧に残っていないことを確認します。

`baseline.txt` では `create-activation` を `deferred #200` とし、他の 10 末端コマンドを `live` に更新しました。評価結果はイベントログへの記録のみで、課金対象リソースは作成しません。実行後、有効化状態・評価ルール・自動アクション一覧は実行前の状態に戻ることを確認しました。PR レビュー指摘を受けて追加した parameter なしの事前確認、有効な自動アクションの不在確認、update での無効維持、削除前再照合つきの復元を含めて 2026-11-06 に再実行し、3 シナリオとも成功しました。

## 参考資料

- [イベントログのセキュリティコントロール画面](https://manual.sakura.ad.jp/cloud/controlpanel/eventlog/security-control.html)
- SDK: `github.com/sacloud/sacloud-sdk-go v0.8.0` `api/security-control` ([README](https://github.com/sacloud/sacloud-sdk-go/tree/v0.8.0/api/security-control))
