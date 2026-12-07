# ライブ E2E のコマンド網羅状況

- 調査日: 2026-10-23
- 根拠: [ADR 0058](../adr/0058-live-e2e-command-coverage.md)

この文書は 2026-10-23 時点の調査記録です。ライブ E2E を全末端コマンドで必須とする [ADR 0058](../adr/0058-live-e2e-command-coverage.md) の方針は、[ADR 0101](../adr/0101-reduce-duplicated-records.md) が置き換えました。現行の規約は [`AGENTS.md`](../../AGENTS.md) を、末端コマンドごとの現在の状況は [`test/e2e/command-coverage/baseline.txt`](../../test/e2e/command-coverage/baseline.txt) を参照してください。

## 調査方法

[ADR 0058](../adr/0058-live-e2e-command-coverage.md) で公開するすべての末端サブコマンドにライブ E2E が必須とされたため、`skr --help` から抽出した末端コマンド一覧と `test/e2e/` 配下の runner 実装を突合しました。runner が実行する CLI 引数を精査し、末端コマンドごとに runner の対象範囲を判定しています。ライブ実行の成否は `PLAN.md` と各設計文書の記録に従い、この文書では runner が対象とするコマンドの範囲を基準にします。全末端コマンドは311個で、タスク1の完了後は未検証が118個です。

末端コマンドごとの状況は、[ADR 0065](../adr/0065-e2e-command-coverage-baseline.md) に従い [`test/e2e/command-coverage/baseline.txt`](../../test/e2e/command-coverage/baseline.txt) に記録しています。`make e2e-coverage` が末端コマンドが baseline に登録されていることを検証し、実行記録から抽出したコマンドと baseline の状況を報告します。この文書の対応表は runner 単位の概況であり、コマンド単位の状況は baseline を基準にします。

## 網羅済みの runner

| runner | 対象末端コマンド | 状況 |
| --- | --- | --- |
| `test/e2e/c0nfig` | config の current / list / show / create / edit / use(6) | 全コマンド実装済み |
| `test/e2e/http` | http(1) | 全コマンド実装済み。2026-10-28 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/simplemq` | queue 8操作、message 4操作(12) | 全コマンド実装済み。2026-10-27 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/simplemq` (高レベル) | send、receive(2) | シナリオ実装済み、ライブ未実施。2026-12-04 に sakumock を相手にしたドライランで成功を確認済み ([SimpleMQ 高レベルコマンド設計](simplemq.md)) |
| `test/e2e/simple-notification` | CommonServiceItem 5、専用操作 4、履歴 2(11) | 全コマンド実装済み。2026-10-27 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の operationId 由来のフラット名へ移行し、ライブで再確認済み |
| `test/e2e/container-registry-api` | registry 5操作、user 4操作(9) | 全コマンド実装済み |
| `test/e2e/networking-suite` | subnet-group 5、subnet 5、interface-connection 2、address 2(14) | 全コマンド実装済み。2026-10-28 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/gslb` | find / read / create / update / delete(5) | 全コマンド実装済み。2026-10-28 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答と ping 監視による切り替え・復帰を確認済み |
| `test/e2e/internet` | find / read / create / update / delete、list-subnet、add-subnet / update-subnet / delete-subnet、read-ipv6 / enable-ipv6 / disable-ipv6、monitor-router(13) | 全コマンド実装済み。2026-10-29 に testing.T ベースのシナリオテストへ移行済み。ルータ＋スイッチとスイッチ接続 Server の作成、追加サブネットと IPv6 の操作、SSH ログイン、削除後の不在確認を確認する。ライブは移行前の runner で全コマンドの正常実行を確認済み |
| `test/e2e/icon`、`test/e2e/packetfilter` | 各 CRUD(5) | 全コマンド実装済み。2026-10-28 に packetfilter と icon を testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/disk`、`test/e2e/switch` | 各 CRUD(5) | 全コマンド実装済み。2026-10-27 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/region` | find / read(2) | 全コマンド実装済み。2026-10-28 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/serverplan` | find / read(2) | 全コマンド実装済み。2026-10-27 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/serviceclass` | find(1) | 全コマンド実装済み。2026-10-27 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/zone` | find / find --query / read(3) | 全コマンド実装済み。ライブで正常応答を確認済み |
| `test/e2e/version` | version(1) | 全コマンド実装済み。ライブで正常応答を確認済み |
| `test/e2e/archive` | archive find / read(2) | 全コマンド実装済み。2026-10-29 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/diskplan` | product disk find / read(2) | 全コマンド実装済み。2026-10-29 に testing.T ベースのシナリオテストへ移行し、ライブで正常応答を確認済み |
| `test/e2e/iaas-product-plans` | product internet find / read、product license find、product privatehost find / read(5) | testing.T ベースのシナリオに移行済み。ライブは5コマンドの正常実行を確認済み |
| `test/e2e/object-storage-api` | 6シナリオで34コマンド | 全コマンド実装済み。testing.T ベースのシナリオに移行済み。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の operationId 由来のフラット名へ移行済み。ライブは32コマンドの正常応答を確認済みで、`get-bucket-penalty` と `get-bucket-metering` は API エラー。2026-10-30 にテスト専用の KMS キーで暗号化3操作をライブ検証済み。暗号化シナリオの KMS 後片付けを削除予約へ変更し、この変更後のライブ E2E は未実施です。状況は `PLAN.md` を参照 |
| `test/e2e/kms-api` | key 9操作(9) | 即時削除以外のコマンドを実装済み。2026-10-30 のライブ記録は即時削除コマンドを含む変更前の実装に対する結果です。現在の後片付けは所有を確認して削除を予約し、`pending_destruction` を検証しますが、この変更後のライブ E2E は未実施です |
| `test/e2e/secretmanager-api` | vault 5操作、secret 4操作(9) | 全コマンド実装済み。2026-10-30 のライブ記録は KMS キーの即時削除コマンドを含む変更前の実装に対する結果です。現在の後片付けは所有を確認して KMS キーの削除を予約する実装で、2026-12-04 にこの変更後のシナリオをライブ実行し、全コマンドの正常応答と後片付け (KMS キーの `pending_destruction` を含む) を確認済みです。`secret unveil` の出力は秘密情報のため実行記録から非表示にする |
| `test/e2e/secretmanager-api` (同じシナリオ) | 高レベル `secretmanager` の exec / export(2) | 全コマンド実装済み。2026-12-04 にライブ実行し、`export` の出力、`exec` で渡る環境変数 (最新バージョンとバージョン 1)、終了コードの伝搬を確認済み。`export` の出力は秘密情報を含むため実行記録から非表示にします |
| `test/e2e/service-endpoint-gateway-api` | appliance 10操作(10) | 全コマンド実装済み。2026-10-31 に testing.T ベースのシナリオでライブ実行し、スイッチ接続ゲートウェイの作成から削除後の不在までを確認済み。`seg-interface-get-interface` はライブ検証外で [#189](https://github.com/sacloud/skr/issues/189) で管理 |
| `test/e2e/database` | database 13操作(13) | 全コマンド実装済み。testing.T ベースのシナリオ (`test/e2e/database/scenario_database_test.go`) でライブ実行し、作成 (起動待ち合わせ) → read → list-parameter → find → Monitor 4種 → update → shutdown → boot → reset → delete → 削除後の不在まで確認済み (2026-11-02)。create / update は api 層の操作に移行済み |
| `test/e2e/iam-api` | 9シナリオで59コマンド(読み取り15、リソーススコープ29、アカウント系15) | testing.T ベースのシナリオに移行済み。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の operationId 由来のフラット名へ移行済み。ライブは57コマンドの正常実行を確認済みで、sso の link/unlink (`assign-sso-profile` / `unassign-sso-profile`) の2操作は [#144](https://github.com/sacloud/skr/issues/144) で管理 |

`config` は CLI のメタコマンドとして上表に含めます。`version` は `test/e2e/version` の testing.T ベースのシナリオテストで検証します。

## 未検証コマンド

タスク3の完了後、未検証は 22 コマンドです (database 13操作をライブ検証済み)。網羅表の状況を参照してください。

| サービス | 未検証コマンド | 件数 |
| --- | --- | --- |
| apprun-dedicated-api | 次節の35コマンド | 35 |

### apprun-dedicated-api の未検証35コマンド

cluster 5操作、application 6操作、version 4操作、auto-scaling-group 4操作、worker-node 3操作です。load-balancer 6操作(load-balancer node 2操作を含む)、certificate 5操作、service-class 2操作です。

## タスク

未検証コマンドを次の段階で整備します。各タスクの実装前に、シナリオ、成功条件、作成・変更・削除するリソースと費用の範囲を提示して承認を得ます。

### タスク1: 追加リソースなし・費用なしの拡張(完了)

- `server update`(1コマンド): 完了。`test/e2e/server/` の E2E に作成済みサーバーの名前と説明を更新して応答で反映を確認し、元に戻すフローとして組み込みました。restore に失敗した場合、削除フローは名前の不一致を検出して削除を拒否します。2026-10-23 にライブで正常実行を確認し、2026-10-27 に [ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md) に従う testing.T ベースのシナリオテストへ移行しました。
- `internet update` と `internet monitor-router`(2コマンド): 完了。作成済みルータ＋スイッチの名前・説明の更新と復元を Read で確認し、直近 10 分間の `monitor-router` を `--zone`、`--id`、`--start`、`--end` で実行します。トラフィックのない新規ルータに対する空配列は整形式の応答として扱います。2026-10-23 にライブで正常実行を確認しました。2026-10-29 に `monitor-router` の入力を `--request` から個別フラグへ変更しました。
- `version`(1コマンド): 完了。`skr version` が `v<semver> <os>/<arch>, build <revision>` 形式で出力して正常終了することを確認します。2026-10-23 にライブで正常実行を確認しました。2026-10-27 に [ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md) に従う testing.T ベースのシナリオテスト (`test/e2e/version/scenario_version_test.go`) へ移行し、同日に移行後のシナリオをライブ再実行しました。

### タスク2: 同一実行リソース上の拡張(完了)

- `internet` の add-subnet / update-subnet / delete-subnet(3コマンド): 完了。作成済みルータ＋スイッチに追加スイッチを作成してサブネットを追加・NextHop 更新・削除を Read で確認します。2026-10-23 にライブで正常実行を確認しました。
- `internet` の enable-ipv6 / read-ipv6 / disable-ipv6(3コマンド): 完了。同一ルータ＋スイッチで IPv6 の有効化・参照・無効化を Read で確認します。2026-10-23 にライブで正常実行を確認しました。
- `eventbus-api` の schedule 5コマンドと process-configuration update、trigger update(7コマンド): 完了。2026-10-23 にライブで正常実行を確認しました。2026-10-27 に `test/e2e/eventbus-api/` を [ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md) に従い testing.T ベースのシナリオテストへ移行し、同じシナリオ内で再実行しました。schedule は現在時刻の1年後に1日周期で発火する設定を作成し、テスト時間内に発火しません。process-configuration の update はメッセージ内容を更新し、その内容を SimpleMQ 待ち受けが受信することでライブ更新を証明します。trigger の update は説明のみを更新して復元します。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) に従い、派生名への移行後のコマンドで全工程をライブ再実行しました。実行記録は `test/e2e/eventbus-api/e2e-output/eventbus-api-20261109151050.md` です。
- `apprun` の application update と version の list / read / status / delete(5コマンド): 完了。`test/e2e/apprun/` に application update で 1 vCPU / 2Gi の新バージョンを作成して Healthy 待ち、traffic を最新バージョンに100%割り当ててから前バージョンを削除するシナリオを追加します。2026-10-23 にライブで正常実行を確認しました。
- application update は新しいバージョンを作るため、version 操作と組み合わせて作成・参照・削除まで確認します。
- `apprun` の traffic と packet-filter、user の create / read(6コマンド): 完了。application のライフサイクルと同じシナリオに追加します。packet-filter は有効化＋設定を確認してから無効化に戻します。2026-10-23 にライブで正常実行を確認しました。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) に従い、派生名への移行後のコマンドで全工程をライブ再実行しました。実行記録は `test/e2e/apprun/e2e-output/apprun-api-20261109152619.md` です。
- `apprun user create`(1コマンド): 完了。サインアップはアカウント単位で取り消せないため、create の失敗を「サインアップ済み」として許容し、Read で `limit.application_count` を確認します。2026-10-23 にライブで正常実行を確認しました。
- vCPU とメモリの組み合わせは API 側で検証されます(0.5/1Gi、1/2Gi、2/4Gi)。update では 1 vCPU / 2Gi を使用します。

### タスク3: iam-api の段階的整備(完了)

- 読み取り系(15): 完了。2026-10-26 にライブで正常応答を確認しました。
- リソーススコープの書き込み(29): 完了。6つのシナリオで、シナリオが作成する一時リソースの作成・変更・削除と後片付けを1シナリオで確認し、2026-10-26 にライブで正常実行を確認しました。sso link/unlink は全組織ユーザーのログイン方法に影響するため、[#144](https://github.com/sacloud/skr/issues/144) で対応します。
- アカウント全体やログインユーザーへ影響する書き込み(15): 完了。2026-10-26 にライブで正常実行を確認しました。
    - パスワードポリシー・認証条件・ID ポリシー・組織ポリシーの各更新は、読み取った値をそのまま送り返す同一値の往復で、組織設定を変更しません。
    - service-policy は無効状態での update が 409 で拒否されるため、有効化してから同一ルールで更新し、無効化に戻します。
    - user-2fa は使い捨ての一時ユーザーに対して、空ページの参照と `deactivate-otp`・`clear-trusted-devices` の正常終了、存在しない ID の操作が 404 で分類されることを確認します。
- `group update` は 2026-10-29 に testing.T ベースのシナリオへの移行時に整備しました。group update は未指定項目を空で上書きするため、名前と説明を毎回指定して更新し、応答と元の名前に戻した後の読み込みで反映を確認します。
- 期待どおりの失敗を確認するステップは、testing.T ベースのシナリオでは `require.Error` と stderr の分類で確認します。
- 2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の移行で operationId 派生名に変更したコマンド (例: `list-users`、`update-organization-iam-policy`、`assign-sso-profile` など) で 9 シナリオをすべて再実行しました。57 コマンドの正常応答を新しいコマンド名で再確認しています。sso の link/unlink (`assign-sso-profile` / `unassign-sso-profile`) は引き続き [#144](https://github.com/sacloud/skr/issues/144) で管理します。
- ライブ実行では一時的なネットワークエラーが頻発したため、`SAKURACLOUD_RETRY_MAX=3` と `SAKURACLOUD_RETRY_WAIT_MIN=1`、`SAKURACLOUD_RETRY_WAIT_MAX=30` を実行時に指定しました。プロファイルの `RetryMax = 0` は変更していません。

### タスク4: apprun-dedicated-api

35コマンドがクラスタ作成を前提とし、実行コストが大きいため、[#59](https://github.com/sacloud/skr/issues/59) の範囲で管理します。2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の operationId 由来のフラット名へ移行済みです。移行に伴う sakumock による CLI 操作検証と命名検証は更新済みで、ライブ実行は未実施です。

### タスク5: security-control-api

2026-11-06 に `security-control-api` の 11 末端コマンドを追加し、同日にライブ E2E を実施しました。シナリオは `test/e2e/security-control-api/` の testing.T ベースのテストです。`activation`、`evaluation-rule`、`automated-action` の 3 シナリオを実行し、baseline の 10 末端コマンドを live に更新しました。`activation create` の正常系は未アクティベートのプロジェクトが必要なため未検証で、baseline は `deferred #200` です (追跡 Issue #200)。

2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の移行で operationId 派生名に変更したコマンド (`project-activation-*`、`evaluation-rules-*`、`automated-actions-*`) で 3 シナリオを再実行しました。`project-activation-create` はアクティベート済みプロジェクトでの 409 拒否のみ確認し、他の 10 末端コマンドの正常応答を再確認して baseline を新名のまま `live` に維持しました。

### タスク6: service-endpoint-gateway-api

2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の移行で operationId 派生名に変更したコマンド (`seg-*`) でシナリオを再実行しました。既存のライブ検証結果を再確認し、baseline を新名のまま `live` に維持しました。`seg-interface-get-interface` は引き続き [#189](https://github.com/sacloud/skr/issues/189) で管理します。

### タスク7: networking-suite-api

2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の移行で operationId 派生名に変更したコマンドでシナリオを再実行しました。14 末端コマンドすべての正常応答と後片付けを再確認し、baseline を新名のまま `live` に維持しました。再実行時に `iaas-api server create` 応答の `Disks` が空で返るケースを確認したため、server create が CLI が実行したディスク作成の応答を応答の `Disks` に統合するように変更しました (詳細は [networking-suite-api](networking-suite-api.md))。

### 横断タスク

- コマンドツリーとシナリオの対応を検査する網羅テストは完了です。[ADR 0065](../adr/0065-e2e-command-coverage-baseline.md) に従い、`internal/cli` の `LeafCommandPaths` が末端コマンドを列挙し、`test/e2e/command-coverage/baseline.txt` への登録を網羅テストが強制します。実行記録から抽出したコマンドが baseline の状況と一致しない場合も網羅テストが失敗します。要求は [ADR 0058](../adr/0058-live-e2e-command-coverage.md) に記載しています。
- baseline の `iam-api group update` は 2026-10-29 に移行時の整備で live に更新しました。
- 各タスク完了後に、この文書の網羅表と未検証コマンド、`PLAN.md` の対応状況、baseline を更新します。

## 命名ルールの適用状況

- 既存 runner のディレクトリ名と証跡識別名は kebab-case で規則に適合しています。既存 runner の一括改名は行いません。
- タスク1で追加した更新とモニタリングのシナリオと対応する `_test.go` は命名規則に従います。証跡ステップは `test-update`、`test-monitor-router` のような kebab-case でした。version の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/version/scenario_version_test.go`) へ移行しました。internet の E2E は 2026-10-29 に testing.T ベースのシナリオテスト (`test/e2e/internet/scenario_internet_test.go` ほか) へ移行しました。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- タスク2で追加したサブネットと IPv6 のシナリオは `test/e2e/internet/` の testing.T ベースのシナリオテストに統合しました。2026-10-29 に [ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md) に従い、internet の旧 runner (`main.go`、`main_test.go`、`scenario_*.go`) を testing.T ベースのシナリオテストへ移行しました。eventbus-api のシナリオは `test/e2e/eventbus-api/` にあり、2026-10-27 に [ADR 0062](../adr/0062-e2e-testing-t-based-scenario.md) に従い testing.T ベースのシナリオテストへ移行しました。apprun のシナリオは `test/e2e/apprun/` にあり、同日に移行しました。
- internet の旧 runner の証跡ステップは `test-add-subnet`、`test-update-subnet`、`test-delete-subnet`、`test-enable-ipv6`、`test-read-ipv6` などの kebab-case でした。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- タスク2の eventbus runner の証跡ステップは `update-configuration`、`update-trigger`、`schedule-create`、`schedule-read`、`schedule-update` などの kebab-case です。2026-10-27 に testing.T ベースのシナリオテストへ移行しました。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- タスク2の apprun は 2026-10-27 に testing.T ベースのシナリオテストへ移行しました。旧 runner の証跡ステップは `update-application`、`list-versions`、`read-version`、`list-traffic`、`update-traffic`、`read-packet-filter` などの kebab-case です。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- server の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/server/scenario_server_test.go` ほか) へ移行しました。旧 runner (`main.go`、`scenario_update.go`) は削除し、SSH 鍵の生成と SSH 接続の確認は `test/e2e/internal/helper` に移しました ([ADR 0063](../adr/0063-reusable-ssh-and-local-command-recording.md))。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。同日に作成前の同名確認、後片付けの再照合と不在確認、起動待ちのポーリングを SDK で直接実行するよう変更しました ([ADR 0064](../adr/0064-e2e-safety-checks-via-sdk.md))。実行記録にはテスト対象の CLI 操作だけが残ります。同日に偽の操作 (`fakeServerCommands`) によるシナリオ経路の単体テストを廃止し、実ロジックの単体テストだけを残しました。テストファイルはシナリオ・SDK の確認操作・共有ロジックの3つに整理し、CLI の引数はシナリオの呼び出し箇所に直接書きました。引数を組み立てるだけの関数、インターフェース、操作を束ねる構造体も削除しました。
- iam-api の E2E は 2026-10-29 に testing.T ベースのシナリオテスト (`test/e2e/iam-api/scenario_iam_test.go` ほか) へ移行しました。旧 runner (`main.go`、`main_test.go`、`managed.go`、`scenario_*.go`) は削除しました。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- 移行後のシナリオは、各 `scenario_*_test.go` が1つのテスト関数と1つの `helper.New` を持ち、それぞれが独立したシナリオとして実行できる9ファイルに整理しました。コアリソース (`scenario_iam_test.go`)、読み取り専用、ポリシー、階層、サービスプリンシパル、project API key、SCIM、SSO、アカウント (organization スコープと user-2fa) です。共有ヘルパーは `resource_test.go` と `managed_test.go` に配置し、各シナリオは自分が必要なリソースを作成して後片付けします。
- 秘密情報はコマンド引数に含めず、パスワードと公開鍵、assertion、SSO 証明書は `@path` または専用ファイルから読み込み、access token を含む応答は `--query` で投影します。
- 任意の改善候補として、`test/e2e/simple-notification/crud.go` を `scenario_crud_only.go` に改名できます。対応する `crud_test.go` も合わせます。2026-10-27 の simple-notification の移行で `crud.go` は削除済みです。2026-10-28 の gslb の移行で `test/e2e/gslb/server.go` は削除済みで、Server 共通処理は `test/e2e/internal/helper` にあります。
- switch の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/switch/scenario_switch_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の固定名での事前後片付けはランダムな接尾辞付きの名前に置き換え、作成前の同名確認は [ADR 0064](../adr/0064-e2e-safety-checks-via-sdk.md) に従い実行記録を残さない SDK で直接実行し、後片付けの削除前再参照と削除後の不在確認はシナリオ内で行います。検証ゾーンは旧 runner の is1b モードに合わせて is1b の単一シナリオに絞り、旧 runner の Sandbox (tk1v) モードは削除しました。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- simplemq の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/simplemq/scenario_simplemq_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わり、API キーの発行は stdout を実行記録に残さない `CallHidingStdout` で行います。移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- simple-notification の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`scenario_notification_test.go`、`scenario_crud_only_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`、`crud.go`、`crud_test.go`) は `test/e2e/simple-notification/` から削除しました。既存通知先の ID は `SKR_E2E_SIMPLE_NOTIFICATION_DESTINATION_ID` 環境変数で渡し、未設定の場合はテストをスキップします。一時リソースの作成・更新・並べ替えの反映待ちは `helper.Sleep` で実行記録に残します。後片付けの削除と不在確認は `helper.Call` / `CallAllowingFailure` で行い、移行後はシナリオの CLI 呼び出しの説明が実行記録の見出しになります。
- serviceclass の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/serviceclass/scenario_serviceclass_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-read-only-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。シナリオは読み取り専用で、選択中のプロファイルの確認と `is1b` のサービスクラス検索を検証します。
- serverplan の E2E は 2026-10-27 に testing.T ベースのシナリオテスト (`test/e2e/serverplan/scenario_serverplan_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-read-only-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。シナリオは読み取り専用で、選択中のプロファイルの確認と `is1b` のサーバープランの検索・参照、Find の結果と Read の一致を検証します。
- packetfilter の E2E は 2026-10-28 に testing.T ベースのシナリオテスト (`test/e2e/packetfilter/scenario_packetfilter_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-is1b-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。作成前の同名確認は [ADR 0064](../adr/0064-e2e-safety-checks-via-sdk.md) に従い SDK で実行します。シナリオは is1b でパケットフィルタの作成、名前検索、`--query` での射影、参照、ルールと名前の更新、削除と不在確認を検証します。同日に移行後のシナリオをライブ再実行しました。
- region の E2E は 2026-10-28 に testing.T ベースのシナリオテスト (`test/e2e/region/scenario_region_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-read-only-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。シナリオは読み取り専用で、選択中のプロファイルの確認とリージョンの検索・参照、Find の結果と Read の一致を検証します。同日に移行後のシナリオをライブ再実行しました。
- iaas-product-plans の E2E は 2026-10-28 に testing.T ベースのシナリオテスト (`test/e2e/iaas-product-plans/scenario_iaas_product_plans_test.go`) へ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-read-only-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。シナリオは読み取り専用で、選択中のプロファイルの確認と、`is1b` のインターネットプランとプライベートホストプランの検索・参照、Find の結果と Read の一致、ライセンス情報の検索を検証します。検索結果の jq 式は定数にせず検索の呼び出し箇所に直接書き、ページング情報は Find 応答で `--count 1 --from 0` が効いていることを確認します。同日に移行後のシナリオをライブ再実行しました。
- iaas-lookup の E2E は 2026-10-29 に testing.T ベースのシナリオテストへ移行しました。旧 runner (`main.go`、`main_test.go`) は削除しました。旧 runner の `--confirm-read-only-live` フラグによる実行確認は共有 helper の `SKR_E2E` ゲートに置き換わり、旧 runner の `evidence` 機構による実行記録は共有 helper の実行記録に置き換わります。移行当初は `test/e2e/iaas-lookup/` として 2 リソースを1シナリオで確認しましたが、カテゴライズが意味を持たないため、コマンド名に合わせてディレクトリを分割しました。アーカイブは [test/e2e/archive/scenario_archive_test.go](test/e2e/archive/scenario_archive_test.go) で、`is1b` の検索・参照と Find の結果と Read の一致 (Tags は要素の一致) を検証します。ディスク製品プランは [test/e2e/diskplan/scenario_diskplan_test.go](test/e2e/diskplan/scenario_diskplan_test.go) で、`is1b` の検索・参照、Find の結果と Read の一致、`--count 1 --from 0` が効いているページング情報の確認を検証します。Read は単一オブジェクトのため、Find の `map(...)` ではなくオブジェクト射影の jq 式を使います。同日に移行後のシナリオをライブ実行しました。

## 参照

- [ADR 0058: 全サブコマンドをライブ E2E の検証対象にする](../adr/0058-live-e2e-command-coverage.md)
- [`PLAN.md`](../../PLAN.md)
- 各 runner の設計文書(`docs/design/` 配下)
