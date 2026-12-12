// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/alecthomas/kong"
	"github.com/sacloud/skr/internal/apprunapi"
	"github.com/sacloud/skr/internal/apprundedicated"
	"github.com/sacloud/skr/internal/apprundedicatedapi"
	"github.com/sacloud/skr/internal/containerregistryapi"
	"github.com/sacloud/skr/internal/core"
	"github.com/sacloud/skr/internal/dnsapi"
	"github.com/sacloud/skr/internal/eventbus"
	"github.com/sacloud/skr/internal/eventbusapi"
	"github.com/sacloud/skr/internal/gslbapi"
	"github.com/sacloud/skr/internal/iaas/nfsapi"
	"github.com/sacloud/skr/internal/iamapi"
	"github.com/sacloud/skr/internal/kmsapi"
	"github.com/sacloud/skr/internal/localrouterapi"
	"github.com/sacloud/skr/internal/monitoringsuiteapi"
	"github.com/sacloud/skr/internal/networkingsuiteapi"
	"github.com/sacloud/skr/internal/nfs"
	"github.com/sacloud/skr/internal/objectstorageapi"
	"github.com/sacloud/skr/internal/proxylbapi"
	"github.com/sacloud/skr/internal/secretmanager"
	"github.com/sacloud/skr/internal/secretmanagerapi"
	"github.com/sacloud/skr/internal/securitycontrolapi"
	"github.com/sacloud/skr/internal/serviceendpointgatewayapi"
	"github.com/sacloud/skr/internal/simplemq"
	"github.com/sacloud/skr/internal/simplemqapi"
	"github.com/sacloud/skr/internal/simplenotificationapi"
	"github.com/sacloud/skr/internal/workflowsapi"
	"github.com/sacloud/skr/version"
)

type cli struct {
	Trace                     bool                                                 `name:"trace" help:"SDK の HTTP リクエストとレスポンスをトレースします。リクエストやレスポンスの本文がそのまま出力され、PlainKey、シークレット値、OriginGuard.Token などの秘密情報も含まれます。ログを共有・保存する場合は値が含まれていないか確認してください。"`
	Version                   kong.VersionFlag                                     `name:"version" help:"バージョンを表示して終了します。"`
	Query                     *string                                              `name:"query" xor:"query" help:"jq 式で API の JSON 出力を加工します。例: --query 'map({ID,Name})'"`
	QueryRaw                  *string                                              `name:"query-raw" xor:"query" help:"jq 式で API の JSON 出力を加工し、文字列の結果を引用符なしで出力します。--query と同時に指定できません。例: --query-raw '.ID'"`
	VersionCmd                core.Command[struct{}, core.NoRequest, versionInput] `cmd:"" name:"version" help:"バージョンを表示します。"`
	Config                    configCommand                                        `cmd:"" help:"認証情報のプロファイルを管理します。"`
	IaaSAPI                   iaasAPICommand                                       `cmd:"" name:"iaas-api" help:"さくらのクラウド IaaS API を操作します。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。"`
	NFSAPI                    nfsapi.Commands                                      `cmd:"" name:"nfs-api" help:"さくらのクラウド NFS を操作します。スイッチ配下のローカルネットワークに設置する NFS ファイルサーバアプライアンスを管理します。接続先スイッチ、プラン ID、IPv4 アドレス、ネットマスク長は作成後の変更ができません。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/nfs/index.html"`
	NFS                       nfs.Commands                                         `cmd:"" name:"nfs" help:"NFS の高レベル操作です。ゾーンで利用できる NFS プランの一覧を表示し、skr nfs-api create の --plan-id に指定するプラン ID を確認できます。完全な JSON 入力が必要なときは nfs-api を使ってください。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/nfs/index.html"`
	GSLBAPI                   gslbapi.Commands                                     `cmd:"" name:"gslb-api" help:"さくらのクラウド GSLB を操作します。実サーバーへのヘルスチェックを行い、DNS 応答先を制御します。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。詳細: https://manual.sakura.ad.jp/cloud/appliance/gslb/index.html"`
	LocalRouterAPI            localrouterapi.Commands                              `cmd:"" name:"local-router-api" help:"さくらのクラウドのローカルルータを操作します。拠点間やゾーン間をまたぐ閉域網 (L3) ネットワークを構成し、スイッチ接続、インターフェース、スタティックルート、ピア接続を設定できます。ローカルルータはグローバルリソースで、ゾーンの指定は不要です。ピア設定の SecretKey など秘密情報を含むリクエストは保護したファイルまたは標準入力から読み込みます。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/network/localrouter.html"`
	DNSAPI                    dnsapi.Commands                                      `cmd:"" name:"dns-api" help:"さくらのクラウド DNS を操作します。DNS ゾーンとレコード (A、AAAA、ALIAS、CNAME、NS、MX、TXT、SRV、CAA、HTTPS、SVCB、PTR) を管理します。DNS ゾーンはグローバルリソースで、ゾーンの指定は不要です。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/dns/"`
	ProxyLBAPI                proxylbapi.Commands                                  `cmd:"" name:"proxylb-api" help:"さくらのクラウド エンハンスドロードバランサ (ProxyLB) を操作します。複数の配下サーバーへのロードバランス、HTTPS 対応、ソーリーサーバーなどを設定できます。エンハンスドロードバランサはグローバルリソースで、ゾーンの指定は不要です。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/enhanced-lb/index.html"`
	EventbusAPI               eventbusapi.Commands                                 `cmd:"" name:"eventbus-api" help:"スケジュールまたはイベント検知をきっかけにジョブを実行する EventBus を操作します。CommonServiceItem 操作は --provider-class で種別 (eventbusprocessconfiguration、eventbusschedule、eventbustrigger) を指定します。実行先を eventbusprocessconfiguration で定義し、スケジュールまたはトリガーから参照します。認証には SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数を使用します。結果は JSON で出力します。--query で必要な項目を抽出できます。ジョブ実行はベストエフォート型で、厳密なリアルタイム性は保証されません。詳細: https://manual.sakura.ad.jp/cloud/appliance/eventbus/about.html"`
	Eventbus                  eventbus.Commands                                    `cmd:"" name:"eventbus" help:"EventBus の実行設定、スケジュール、トリガーを操作します。実行設定でジョブの宛先を定義し、スケジュール (開始日時からの繰り返し) またはトリガー (イベント検知) から実行します。宛先別の個別フラグで入力し、完全な JSON 入力が必要なときは eventbus-api を使ってください。実行設定の secret は --secret-file で指定した保護したファイルまたは標準入力から読み込みます。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。ジョブ実行はベストエフォート型で、厳密なリアルタイム性は保証されません。詳細: https://manual.sakura.ad.jp/cloud/appliance/eventbus/about.html"`
	SimpleMQAPI               simplemqapi.Commands                                 `cmd:"" name:"simplemq-api" help:"SimpleMQ のキュー管理 API とメッセージ API を操作します。キュー管理 API は SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。メッセージ API はキューの API キーを --api-key-file から読み込みます。結果は JSON で出力します。--query で必要な項目を抽出できます。"`
	SimpleMQ                  simplemq.Commands                                    `cmd:"" name:"simplemq" help:"SimpleMQ の高レベル操作です。メッセージ本文の Base64 エンコードとデコードを自動で行う送信 (send) と受信 (receive) を提供します。ファイルや標準入力からの複数メッセージの送信、メッセージが届くまで待つ受信、受信後の削除ができます。キューの管理と、メッセージの削除・可視性タイムアウトの延長は simplemq-api を使ってください。メッセージの送受信はキューの API キーで認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/simplemq/index.html"`
	SimpleNotificationAPI     simplenotificationapi.Commands                       `cmd:"" name:"simple-notification-api" help:"さくらのクラウド シンプル通知の通知先、通知先グループ、ルーティング設定、通知履歴を操作します。グループへの通知送信は実際の通知を発生させます。通知の到達は保証されず、結果は通知履歴でも確認してください。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/simplenotification/about.html"`
	NetworkingSuiteAPI        networkingsuiteapi.Commands                          `cmd:"" name:"networking-suite-api" help:"ネットワークスイートのサブネットグループ、サブネット、サーバ NIC 接続、IP アドレスを操作します。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。API エンドポイントは SDK の既定値を使います。対象ゾーンに合わせる場合は SAKURA_ENDPOINTS_NETWORKING_SUITE を設定してください。Create/Update はフラグまたは --request JSON で入力します。SRN はリソース一覧や参照結果から取得します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/network/networking-suite/index.html"`
	AppRunDedicatedAPI        apprundedicatedapi.Commands                          `cmd:"" name:"apprun-dedicated-api" help:"専用ワーカノード上でコンテナを実行する AppRun 専有型のクラスタ、アプリケーションなどを操作します。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/apprun-dedicated/about.html"`
	AppRunDedicated           apprundedicated.Commands                             `cmd:"" name:"apprun-dedicated" help:"AppRun 専有型のアプリケーションを定義ファイルでデプロイ・運用し、オートスケーリンググループとクラスタのライフサイクル骨格を操作します。定義ファイル (--app) は init で生成するか、手元の JSON で用意します。デプロイやロールバックの反映待ち、オートスケーリンググループ作成後の healthy 待ち、削除後の不在確認を行います。registryPassword と secret=true の環境変数の値は定義ファイルまたは標準入力からのみ入力し、トレースが有効な場合は deploy のリクエスト本文に含まれる秘密情報がログへ出力されます。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。deploy、render、status、versions、containers、rollback、deactivate、create-auto-scaling-group は結果を JSON で出力し、--query で必要な項目を抽出できます。init は定義ファイルを書き出し、diff、delete、delete-auto-scaling-group、delete-cluster は --query と --query-raw には対応しません。クラスタ作成、ロードバランサ、証明書、ワーカノードの draining、サービスクラスは skr apprun-dedicated-api を使ってください。詳細: https://manual.sakura.ad.jp/cloud/apprun-dedicated/about.html"`
	AppRunAPI                 apprunapi.Commands                                   `cmd:"" name:"apprun-api" help:"AppRun 共用型のアプリケーション、バージョン、トラフィック分散などを操作します。アプリケーションはコンテナイメージからデプロイされ、負荷に応じてスケーリングします。料金は実行リソース、スケール数、時間に応じて発生します。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。認証情報を含む作成・更新リクエストは保護したファイルまたは標準入力から読み込みます。結果は JSON で出力します。詳細: https://manual.sakura.ad.jp/cloud/apprun/about.html"`
	ContainerRegistryAPI      containerregistryapi.Commands                        `cmd:"" name:"container-registry-api" help:"さくらのクラウドのコンテナレジストリと認証ユーザーを管理します。2026年6月25日以降の新規レジストリは非公開です。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。ユーザーのパスワードは保護されたファイルまたは標準入力から読み込みます。結果は JSON で出力します。詳細: https://manual.sakura.ad.jp/cloud/appliance/container-registry/index.html"`
	ObjectStorageAPI          objectstorageapi.Commands                            `cmd:"" name:"object-storage-api" help:"さくらのオブジェクトストレージ管理 API でサイト、バケット、サイトアカウント、パーミッションを操作します。S3 互換 API のオブジェクト本体の転送ではなく、管理操作を行います。認証には SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数を使用します。バケット作成は課金対象です。アクセスキーのシークレットは発行時の応答にのみ含まれます。結果は JSON で出力します。詳細: https://manual.sakura.ad.jp/cloud/objectstorage/api.html"`
	IAMAPI                    iamapi.Commands                                      `cmd:"" name:"iam-api" help:"さくらのクラウド IAM のユーザー、グループ、組織、プロジェクト、フォルダ、ポリシーなどを操作します。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。各機能を利用するには、対象機能の権限を付与したサービスプリンシパルが必要です。詳細: https://manual.sakura.ad.jp/cloud/controlpanel/iam-policy.html"`
	KmsAPI                    kmsapi.Commands                                      `cmd:"" name:"kms-api" help:"さくらのクラウド KMS (Key Management Service) で暗号鍵を操作します。FIPS 140-3 level 3 認証の HSM と連携し、対称鍵 AES-256 bit の暗号化・復号を提供します。キーの削除は猶予期間 7〜90 日の削除予約制です。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。API エンドポイントのゾーンは SDK の既定値 (tk1a) を使い、SAKURA_ENDPOINTS_KMS で変更できます。平文や暗号文、BYOK の秘密鍵はファイルまたは標準入力から読み込みます。結果は JSON で出力しますが、decrypt-data-with-key の平文はバイト列のまま出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/kms/index.html"`
	SecretManagerAPI          secretmanagerapi.Commands                            `cmd:"" name:"secretmanager-api" help:"さくらのクラウド シークレットマネージャーでシークレット保管庫 (Vault) とシークレットを操作します。シークレットは Vault 単位で暗号化され、最新を含む 50 世代まで保管されます。Vault 作成には既存の KMS キー ID が必要です。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。シークレットの値は --value-file で指定したファイルまたは標準入力から読み込み、unveil は値をそのまま標準出力へ出力します。結果は JSON で出力しますが、unveil は値のみを出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html"`
	SecretManager             secretmanager.Commands                               `cmd:"" name:"secretmanager" help:"シークレットマネージャーの高レベル操作です。Vault のシークレットを環境変数に設定してコマンドを実行する exec と、シェルの export 文として出力する export を提供します。Vault とシークレットの作成・参照・更新・削除は secretmanager-api を使ってください。SDK のプロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。詳細: https://manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html"`
	ServiceEndpointGatewayAPI serviceendpointgatewayapi.Commands                   `cmd:"" name:"service-endpoint-gateway-api" help:"さくらのクラウドのサービスエンドポイントゲートウェイを操作します。サービスエンドポイントゲートウェイはスイッチの拡張機能で、プライベートネットワーク内からオブジェクトストレージやコンテナレジストリなどのマネージドサービスへ閉域接続します。スイッチ単体が対象で、ルータ＋スイッチでは利用できません。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。Create はフラグまたは --request JSON で入力します。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/network/switch/seg.html"`
	SecurityControlAPI        securitycontrolapi.Commands                          `cmd:"" name:"security-control-api" help:"さくらのクラウドのセキュリティコントロールを操作します。有効化状態 (activation)、評価ルールの設定 (evaluation-rule)、自動アクション (automated-action) を管理します。評価ルールはプロジェクトのリソース設定を検査し、自動アクションは評価結果をきっかけに通知やワークフローを実行します。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。API エンドポイントは SDK の既定値を使い、SAKURA_ENDPOINTS_SECURITY_CONTROL で変更できます。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/controlpanel/eventlog/security-control.html"`
	WorkflowsAPI              workflowsapi.Commands                                `cmd:"" name:"workflows-api" help:"さくらのクラウド Workflows のワークフロー、Runbook リビジョン、実行、サブスクリプションを操作します。ワークフローは YAML の Runbook で自動化手順を定義します。Runbook の内容は --runbook-file で指定したファイルまたは標準入力から読み込みます。サービスプリンシパルを利用するワークフローは API 経由では作成できないことが公式マニュアルで案内されています。ServicePrincipalId は --request JSON でのみ指定できます。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。API エンドポイントは SDK の既定値を使い、SAKURA_ENDPOINTS_WORKFLOWS で変更できます。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/workflows/about.html"`
	MonitoringSuiteAPI        monitoringsuiteapi.Commands                          `cmd:"" name:"monitoring-suite-api" help:"さくらのクラウド モニタリングスイートで、ログ、メトリクス、トレースの収集基盤とアラートを操作します。ログ・メトリクス・トレースのストレージとそのルーティング、Publisher、アラートプロジェクトとそのルール・通知設定、ダッシュボードを管理します。作成・変更したリソースは課金対象です。SDK プロファイル、または SAKURA_ACCESS_TOKEN / SAKURA_ACCESS_TOKEN_SECRET 環境変数で認証します。API エンドポイントは SDK の既定値を使い、SAKURA_ENDPOINTS_MONITORING_SUITE で変更できます。結果は JSON で出力します。--query で必要な項目を抽出できます。詳細: https://manual.sakura.ad.jp/cloud/appliance/monitoring-suite/about.html"`
	HTTP                      httpCommand                                          `cmd:"" name:"http" help:"SDK の認証情報を使って HTTPS URL に直接リクエストを送ります。指定したホストへアカウントの認証情報が送信されるため、信頼できる API エンドポイントだけを指定してください。レスポンス本文は形式を変えずに出力し、--query と --query-raw による加工は行いません。実行中に SIGINT (Ctrl+C) または SIGTERM を受けるとリクエストを中断します。リクエストの期限は SAKURA_API_REQUEST_TIMEOUT (未設定の項目は SAKURACLOUD_API_REQUEST_TIMEOUT)、プロファイルの api_request_timeout、SDK の既定値の順で決まります。例: skr http 'https://api.example.test/path' --method GET"`
}

type configCommand struct {
	Current core.Command[profileStore, core.NoRequest, currentInput] `cmd:"" help:"現在のプロファイル名を表示します。"`
	List    core.Command[profileStore, core.NoRequest, listInput]    `cmd:"" help:"プロファイルの一覧を表示します。"`
	Show    core.Command[profileStore, core.NoRequest, showInput]    `cmd:"" help:"プロファイルの内容を表示します。"`
	Create  core.Command[profileStore, core.NoRequest, createInput]  `cmd:"" help:"コントロールパネルで作成したサービスプリンシパルキーを含む profile を新規作成します。"`
	Edit    core.Command[profileStore, core.NoRequest, editInput]    `cmd:"" help:"既存 profile のサービスプリンシパルキー認証情報を編集します。"`
	Use     core.Command[profileStore, core.NoRequest, useInput]     `cmd:"" help:"現在のプロファイルを切り替えます。"`
}

// versionInput は version の入力です。
type versionInput struct {
	core.NoRequestJSON
}

// Request は、検証する入力がないため何もしません。
func (versionInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

// Call は、バージョンの文字列を返します。API には接続しません。
func (versionInput) Call(context.Context, struct{}, core.NoRequest) (any, error) {
	return core.RawOutput(version.FullVersion() + "\n"), nil
}

// cliDescription は、最上位のヘルプに表示する説明です。
const cliDescription = "さくらのクラウドを操作する CLI です。"

func Run(args []string, stdout, stderr io.Writer) int {
	return runCLI(args, stdout, stderr, newCLI())
}

func run(args []string, stdout, stderr io.Writer) int {
	return Run(args, stdout, stderr)
}

func newCLI() *cli {
	result := &cli{}
	result.initIaaSAPI()
	result.initNFSAPI()
	result.initNFS()
	result.initGSLBAPI()
	result.initLocalRouterAPI()
	result.initDNSAPI()
	result.initProxyLBAPI()
	result.initEventbusAPI()
	result.initEventbus()
	result.initSimpleMQAPI()
	result.initSimpleNotificationAPI()
	result.initNetworkingSuiteAPI()
	result.initAppRunDedicatedAPI()
	result.initAppRunDedicated()
	result.initAppRunAPI()
	result.initContainerRegistryAPI()
	result.initObjectStorageAPI()
	result.initIAMAPI()
	result.initKmsAPI()
	result.initSecretManagerAPI()
	result.initSecretManager()
	result.initSecurityControlAPI()
	result.initWorkflowsAPI()
	result.initMonitoringSuiteAPI()
	result.initServiceEndpointGatewayAPI()
	result.initSimpleMQMessage()
	result.initSimpleMQ()
	core.Bind(&result.VersionCmd, apiRuntime(), func() (struct{}, error) { return struct{}{}, nil })
	result.initHTTP()
	result.initConfig()
	return result
}

func runCLI(args []string, stdout, stderr io.Writer, commandLine *cli) int {
	exitCode := -1
	parser, err := kong.New(
		commandLine,
		kong.Name("skr"),
		kong.Description(cliDescription),
		kong.Writers(stdout, stderr),
		kong.Exit(func(code int) { exitCode = code }),
		kong.Vars{"version": version.FullVersion()},
		helpOptions(),
		helpPrinter(),
	)
	if err != nil {
		if _, writeErr := fmt.Fprintln(stderr, err); writeErr != nil {
			return 1
		}
		return 1
	}
	prepareHelp(parser.Model)

	if len(args) == 0 {
		args = []string{"--help"}
	}

	ctx, err := parser.Parse(args)
	if shouldShowCommandHelp(args, err) {
		ctx, err = parser.Parse(append(args, "--help"))
	}
	if exitCode >= 0 {
		return exitCode
	}
	if err == nil {
		err = ctx.Run()
	}
	if err != nil {
		// exec で実行したコマンドの終了コードは、メッセージを出力せずそのまま返します。
		if exitErr, ok := errors.AsType[*secretmanager.ExitError](err); ok {
			return exitErr.Code
		}
		if _, writeErr := fmt.Fprintln(stderr, err); writeErr != nil {
			return 1
		}
		return 1
	}
	return 0
}

func shouldShowCommandHelp(args []string, err error) bool {
	if len(args) == 0 || err == nil || args[len(args)-1] == "" {
		return false
	}

	var parseErr *kong.ParseError
	if !errors.As(err, &parseErr) || parseErr.Context == nil {
		return false
	}

	selected := parseErr.Context.Selected()
	return selected != nil && len(selected.Children) > 0 && args[len(args)-1] == selected.Name
}

// ParseOnly はコマンドライン引数を kong でパースし、妥当性だけを検証します。
// コマンドは実行せず、API への接続も行いません。
// チュートリアル検証 harness (test/tutorials) が stub 化したコマンドの
// 構文検証に使うためのものです。
func ParseOnly(args []string) error {
	parser, err := kong.New(
		newCLI(),
		kong.Name("skr"),
		kong.Description(cliDescription),
		kong.Writers(io.Discard, io.Discard),
		kong.Exit(func(int) {}),
		kong.Vars{"version": version.FullVersion()},
	)
	if err != nil {
		return fmt.Errorf("build kong grammar: %w", err)
	}
	if _, err := parser.Parse(args); err != nil {
		return err
	}
	return nil
}
