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

package objectstorageapi

import (
	"context"
	"fmt"
	"time"

	objectstorage "github.com/sacloud/sacloud-sdk-go/api/object-storage"
	v2 "github.com/sacloud/sacloud-sdk-go/api/object-storage/apis/v2"
	"github.com/sacloud/skr/internal/core"
)

type API struct {
	Site        objectstorage.SiteAPI
	Account     objectstorage.AccountAPI
	Bucket      objectstorage.BucketAPI
	BucketExtra func(bucket string) objectstorage.BucketExtraAPI
	Permission  objectstorage.PermissionsAPI
	SiteStatus  objectstorage.SiteStatusAPI
}

type APIFactory func(siteID string) (API, error)

// Commands はオブジェクトストレージ管理 API の手書きコマンド集合です。
// operationId 派生名への移行 (ADR 0074) に合わせ、site / account / bucket / permission の
// グループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
// サブコマンド名は OpenAPI の operationId から機械派生した名前です。
type Commands struct {
	Site       SiteCommands       `embed:""`
	Account    AccountCommands    `embed:""`
	Bucket     BucketCommands     `embed:""`
	Permission PermissionCommands `embed:""`
}

// NewCommands は各コマンドに CLI の共通処理と API の取得関数を設定します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	bindSite(&commands.Site.GetClusters, runtime, factory)
	bindSite(&commands.Site.GetCluster, runtime, factory)
	bindSite(&commands.Site.GetPlans, runtime, factory)
	bindSite(&commands.Site.GetStatus, runtime, factory)
	bindSite(&commands.Site.GetQuota, runtime, factory)
	bindSite(&commands.Site.GetBucketMetering, runtime, factory)
	bindSite(&commands.Account.CreateAccount, runtime, factory)
	bindSite(&commands.Account.GetAccount, runtime, factory)
	bindSite(&commands.Account.DeleteAccount, runtime, factory)
	bindSite(&commands.Account.GetAccountKeys, runtime, factory)
	bindSite(&commands.Account.CreateAccountKey, runtime, factory)
	bindSite(&commands.Account.GetAccountKey, runtime, factory)
	bindSite(&commands.Account.DeleteAccountKey, runtime, factory)
	bindSite(&commands.Bucket.ListBuckets, runtime, factory)
	bindSite(&commands.Bucket.CreateBucket, runtime, factory)
	bindSite(&commands.Bucket.DeleteBucket, runtime, factory)
	bindSite(&commands.Bucket.GetBucketEncryption, runtime, factory)
	bindSite(&commands.Bucket.PutBucketEncryption, runtime, factory)
	bindSite(&commands.Bucket.DeleteBucketEncryption, runtime, factory)
	bindSite(&commands.Bucket.GetBucketReplication, runtime, factory)
	bindSite(&commands.Bucket.PostBucketReplication, runtime, factory)
	bindSite(&commands.Bucket.DeleteBucketReplication, runtime, factory)
	bindSite(&commands.Bucket.GetBucketPenalty, runtime, factory)
	bindSite(&commands.Bucket.GetBucketUsage, runtime, factory)
	bindSite(&commands.Bucket.GetBucketQuota, runtime, factory)
	bindSite(&commands.Permission.GetPermissions, runtime, factory)
	bindSite(&commands.Permission.CreatePermission, runtime, factory)
	bindSite(&commands.Permission.GetPermission, runtime, factory)
	bindSite(&commands.Permission.UpdatePermission, runtime, factory)
	bindSite(&commands.Permission.DeletePermission, runtime, factory)
	bindSite(&commands.Permission.GetPermissionKeys, runtime, factory)
	bindSite(&commands.Permission.CreatePermissionKey, runtime, factory)
	bindSite(&commands.Permission.GetPermissionKey, runtime, factory)
	bindSite(&commands.Permission.DeletePermissionKey, runtime, factory)
	return commands
}

// siteInput は、操作対象のサイト ID を持つ入力の型です。
// core.Command は入力の値から API を取得するため、サイトごとに API を取得できます。
type siteInput[Req any] interface {
	core.Operation[API, Req]
	site() string
}

// bindSite は、入力の SiteID に対応するサイトの API を取得する操作を core.Command に接続します。
func bindSite[Req any, Op siteInput[Req]](command *core.Command[API, Req, Op], runtime core.Runtime, factory APIFactory) {
	core.BindWithInput(command, runtime, func(in Op) (API, error) {
		return openAPI(factory, in.site())
	})
}

func openAPI(factory APIFactory, siteID string) (API, error) {
	if factory == nil {
		return API{}, core.ErrAPIFactoryNotSet
	}
	return factory(siteID)
}

type SiteCommands struct {
	GetClusters       core.Command[API, core.NoRequest, SiteGetClustersInput]        `cmd:"" name:"list-clusters" help:"利用可能なサイトを一覧表示します。"`
	GetCluster        core.Command[API, core.NoRequest, SiteGetClusterInput]         `cmd:"" name:"read-cluster" help:"サイトの情報を取得します。"`
	GetPlans          core.Command[API, core.NoRequest, SiteGetPlansInput]           `cmd:"" name:"list-plans" help:"サイトで選択できるバケットプランを一覧表示します。"`
	GetStatus         core.Command[API, core.NoRequest, SiteGetStatusInput]          `cmd:"" name:"read-status" help:"サイトの状態を取得します。"`
	GetQuota          core.Command[API, core.NoRequest, SiteGetQuotaInput]           `cmd:"" name:"read-quota" help:"サイトのクォータを取得します。"`
	GetBucketMetering core.Command[API, meteringRequest, SiteGetBucketMeteringInput] `cmd:"" name:"list-bucket-metering" help:"期間を指定してバケットの利用量を取得します。"`
}

type SiteGetClustersInput struct {
	core.NoRequestJSON
}

func (SiteGetClustersInput) site() string { return "" }

func (SiteGetClustersInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (SiteGetClustersInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Site.List(ctx)
}

type SiteGetClusterInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"情報を取得するサイト ID。サイト ID は list-clusters の結果から確認します。"`
}

func (in SiteGetClusterInput) site() string { return in.SiteID }

func (SiteGetClusterInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in SiteGetClusterInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Site.Read(ctx, in.SiteID)
}

type SiteGetPlansInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"プランを確認するサイト ID。"`
}

func (in SiteGetPlansInput) site() string { return in.SiteID }

func (SiteGetPlansInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (SiteGetPlansInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Site.ListPlans(ctx)
}

type SiteGetStatusInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"状態を取得するサイト ID。"`
}

func (in SiteGetStatusInput) site() string { return in.SiteID }

func (SiteGetStatusInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (SiteGetStatusInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.SiteStatus.Read(ctx)
}

type SiteGetQuotaInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"クォータを取得するサイト ID。"`
}

func (in SiteGetQuotaInput) site() string { return in.SiteID }

func (SiteGetQuotaInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (SiteGetQuotaInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.SiteStatus.ReadQuota(ctx)
}

// meteringRequest は利用量を取得する期間です。
type meteringRequest struct {
	from time.Time
	to   time.Time
}

type SiteGetBucketMeteringInput struct {
	core.NoRequestJSON
	SiteID     string `arg:"" name:"site-id" help:"利用量を確認するサイト ID。"`
	BucketName string `arg:"" name:"bucket-name" help:"利用量を確認するバケット名。"`
	From       string `name:"from" required:"" help:"必須: RFC3339 形式の開始時刻。"`
	To         string `name:"to" required:"" help:"必須: RFC3339 形式の終了時刻。"`
}

func (in SiteGetBucketMeteringInput) site() string { return in.SiteID }

func (in SiteGetBucketMeteringInput) Request() (meteringRequest, error) {
	from, err := time.Parse(time.RFC3339, in.From)
	if err != nil {
		return meteringRequest{}, fmt.Errorf("--from は RFC3339 形式で指定してください: %w", err)
	}
	to, err := time.Parse(time.RFC3339, in.To)
	if err != nil {
		return meteringRequest{}, fmt.Errorf("--to は RFC3339 形式で指定してください: %w", err)
	}
	return meteringRequest{from: from, to: to}, nil
}

func (in SiteGetBucketMeteringInput) Call(ctx context.Context, api API, request meteringRequest) (any, error) {
	return api.SiteStatus.ReadBucketMetering(ctx, in.BucketName, request.from, request.to)
}

type AccountCommands struct {
	CreateAccount    core.Command[API, core.NoRequest, AccountCreateInput]          `cmd:"" name:"create-account" help:"サイトアカウントを作成します。"`
	GetAccount       core.Command[API, core.NoRequest, AccountReadInput]            `cmd:"" name:"read-account" help:"サイトアカウントを取得します。"`
	DeleteAccount    core.Command[API, core.NoRequest, AccountDeleteInput]          `cmd:"" name:"delete-account" help:"サイトアカウントを削除します。サイト内のバケットなどを先に削除してください。"`
	GetAccountKeys   core.Command[API, core.NoRequest, AccountAccessKeyListInput]   `cmd:"" name:"list-account-keys" help:"サイトアカウントのアクセスキーを一覧表示します。"`
	CreateAccountKey core.Command[API, core.NoRequest, AccountAccessKeyCreateInput] `cmd:"" name:"create-account-key" help:"アクセスキーを発行します。シークレットは作成時の応答にのみ含まれます。"`
	GetAccountKey    core.Command[API, core.NoRequest, AccountAccessKeyReadInput]   `cmd:"" name:"read-account-key" help:"アクセスキーの情報を取得します。"`
	DeleteAccountKey core.Command[API, core.NoRequest, AccountAccessKeyDeleteInput] `cmd:"" name:"delete-account-key" help:"アクセスキーを削除します。"`
}

type AccountCreateInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"サイトアカウントを作成するサイト ID。"`
}

func (in AccountCreateInput) site() string { return in.SiteID }

func (AccountCreateInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (AccountCreateInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Account.Create(ctx)
}

type AccountReadInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"サイトアカウントを取得するサイト ID。"`
}

func (in AccountReadInput) site() string { return in.SiteID }

func (AccountReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (AccountReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Account.Read(ctx)
}

type AccountDeleteInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"サイトアカウントを削除するサイト ID。サイト内のバケットなどを先に削除してください。"`
}

func (in AccountDeleteInput) site() string { return in.SiteID }

func (AccountDeleteInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (AccountDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.Account.Delete(ctx)
}

type AccountAccessKeyListInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"アクセスキーを一覧表示するサイト ID。"`
}

func (in AccountAccessKeyListInput) site() string { return in.SiteID }

func (AccountAccessKeyListInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (AccountAccessKeyListInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Account.ListAccessKeys(ctx)
}

type AccountAccessKeyCreateInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"アクセスキーを発行するサイト ID。シークレットは作成時に一度だけ返されます。"`
}

func (in AccountAccessKeyCreateInput) site() string { return in.SiteID }

func (AccountAccessKeyCreateInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (AccountAccessKeyCreateInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Account.CreateAccessKey(ctx)
}

type AccountAccessKeyReadInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"アクセスキーが属するサイト ID。"`
	KeyID  string `arg:"" name:"key-id" help:"情報を取得するアクセスキー ID。"`
}

func (in AccountAccessKeyReadInput) site() string { return in.SiteID }

func (AccountAccessKeyReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in AccountAccessKeyReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Account.ReadAccessKey(ctx, in.KeyID)
}

type AccountAccessKeyDeleteInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"アクセスキーが属するサイト ID。"`
	KeyID  string `arg:"" name:"key-id" help:"削除するアクセスキー ID。"`
}

func (in AccountAccessKeyDeleteInput) site() string { return in.SiteID }

func (AccountAccessKeyDeleteInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in AccountAccessKeyDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.Account.DeleteAccessKey(ctx, in.KeyID)
}

type BucketCommands struct {
	ListBuckets             core.Command[API, core.NoRequest, BucketListInput]                      `cmd:"" name:"list-buckets" help:"サイト内のバケットを一覧表示します。"`
	CreateBucket            core.Command[API, *objectstorage.BucketCreateParams, BucketCreateInput] `cmd:"" name:"create-bucket" help:"バケットを作成します。現在利用できるサイトは isk01、tky01、arc02 です。arc02 では --plan を指定します。作成完了後からバケットの基本料金が発生します。"`
	DeleteBucket            core.Command[API, core.NoRequest, BucketDeleteInput]                    `cmd:"" name:"delete-bucket" help:"指定サイトに所属するバケットを削除します。所属を確認できない場合は拒否します。バケット内のオブジェクトを事前に削除してください。"`
	GetBucketEncryption     core.Command[API, core.NoRequest, BucketEncryptionReadInput]            `cmd:"" name:"read-bucket-encryption" help:"暗号化設定を取得します。"`
	PutBucketEncryption     core.Command[API, core.NoRequest, BucketEncryptionEnableInput]          `cmd:"" name:"update-bucket-encryption" help:"KMS キーを指定して暗号化を有効にします。"`
	DeleteBucketEncryption  core.Command[API, core.NoRequest, BucketEncryptionDisableInput]         `cmd:"" name:"delete-bucket-encryption" help:"バケット暗号化を無効にします。"`
	GetBucketReplication    core.Command[API, core.NoRequest, BucketReplicationReadInput]           `cmd:"" name:"read-bucket-replication" help:"レプリケーション設定を取得します。"`
	PostBucketReplication   core.Command[API, core.NoRequest, BucketReplicationEnableInput]         `cmd:"" name:"create-bucket-replication" help:"別サイトのバケットを宛先にしてレプリケーションを有効にします。"`
	DeleteBucketReplication core.Command[API, core.NoRequest, BucketReplicationDisableInput]        `cmd:"" name:"delete-bucket-replication" help:"レプリケーションを無効にします。"`
	GetBucketPenalty        core.Command[API, core.NoRequest, BucketPenaltyInput]                   `cmd:"" name:"read-bucket-penalty" help:"バケットのペナルティ情報を取得します。"`
	GetBucketUsage          core.Command[API, core.NoRequest, BucketUsageInput]                     `cmd:"" name:"read-bucket-usage" help:"バケットの利用量を取得します。"`
	GetBucketQuota          core.Command[API, core.NoRequest, BucketQuotaInput]                     `cmd:"" name:"read-bucket-quota" help:"バケットのクォータを取得します。"`
}

type BucketListInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"一覧を取得するサイト ID。"`
}

func (in BucketListInput) site() string { return in.SiteID }

func (BucketListInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (BucketListInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Bucket.List(ctx)
}

type BucketCreateInput struct {
	core.NoRequestJSON
	SiteID string  `arg:"" name:"site-id" help:"バケットを作成するサイト ID。"`
	Bucket string  `arg:"" name:"bucket-name" help:"作成する一意のバケット名。半角小文字英字・数字・ハイフンを使用できます。"`
	Plan   *string `name:"plan" help:"アーカイブプラン用サイト arc02 で必須です。list-plans の service_class_path の末尾にあるプラン値を指定します。"`
}

func (in BucketCreateInput) site() string { return in.SiteID }

// Request は、サイトごとのプラン指定の規則を確認してバケット作成リクエストを組み立てます。
func (in BucketCreateInput) Request() (*objectstorage.BucketCreateParams, error) {
	switch in.SiteID {
	case "isk01", "tky01":
		if in.Plan != nil {
			return nil, fmt.Errorf("--plan はアーカイブプラン用サイト arc02 でのみ指定できます")
		}
	case "arc02":
		if in.Plan == nil {
			return nil, fmt.Errorf("--site-id arc02 では --plan が必要です")
		}
	default:
		return nil, fmt.Errorf("バケット作成に対応するサイト ID は isk01、tky01、arc02 です")
	}
	plan := ""
	if in.Plan != nil {
		plan = *in.Plan
	}
	return &objectstorage.BucketCreateParams{
		Bucket: in.Bucket,
		SiteId: in.SiteID,
		Plan:   plan,
	}, nil
}

func (BucketCreateInput) Call(ctx context.Context, api API, request *objectstorage.BucketCreateParams) (any, error) {
	return api.Bucket.Create(ctx, request)
}

type BucketDeleteInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"削除するバケット名。バケット内のオブジェクトを先に削除してください。"`
}

func (in BucketDeleteInput) site() string { return in.SiteID }

func (BucketDeleteInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	if err := requireBucketInSite(ctx, api, in.SiteID, in.Bucket); err != nil {
		return nil, err
	}
	return nil, api.Bucket.Delete(ctx, in.Bucket)
}

type BucketEncryptionReadInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"設定を取得するバケット名。"`
}

func (in BucketEncryptionReadInput) site() string { return in.SiteID }

func (BucketEncryptionReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketEncryptionReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.BucketExtra(in.Bucket).ReadEncryption(ctx)
}

type BucketEncryptionEnableInput struct {
	core.NoRequestJSON
	SiteID   string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket   string `arg:"" name:"bucket-name" help:"暗号化するバケット名。"`
	KMSKeyID string `name:"kms-key-id" required:"" help:"必須: 暗号化に使用する KMS キー ID。"`
}

func (in BucketEncryptionEnableInput) site() string { return in.SiteID }

func (BucketEncryptionEnableInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketEncryptionEnableInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.BucketExtra(in.Bucket).EnableEncryption(ctx, in.KMSKeyID)
}

type BucketEncryptionDisableInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"暗号化を無効にするバケット名。"`
}

func (in BucketEncryptionDisableInput) site() string { return in.SiteID }

func (BucketEncryptionDisableInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketEncryptionDisableInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.BucketExtra(in.Bucket).DisableEncryption(ctx)
}

type BucketReplicationReadInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"設定を取得するバケット名。"`
}

func (in BucketReplicationReadInput) site() string { return in.SiteID }

func (BucketReplicationReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketReplicationReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	if err := requireBucketInSite(ctx, api, in.SiteID, in.Bucket); err != nil {
		return nil, err
	}
	return api.BucketExtra(in.Bucket).ReadReplication(ctx)
}

type BucketReplicationEnableInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"レプリケーション元バケットのサイト ID。"`
	Bucket       string `arg:"" name:"bucket-name" help:"レプリケーション元バケット名。"`
	TargetBucket string `name:"target-bucket" required:"" help:"必須: レプリケーション先バケット名。"`
}

func (in BucketReplicationEnableInput) site() string { return in.SiteID }

func (BucketReplicationEnableInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketReplicationEnableInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	if err := requireBucketInSite(ctx, api, in.SiteID, in.Bucket); err != nil {
		return nil, err
	}
	return api.BucketExtra(in.Bucket).EnableReplication(ctx, in.TargetBucket)
}

type BucketReplicationDisableInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"レプリケーションを無効にするバケット名。"`
}

func (in BucketReplicationDisableInput) site() string { return in.SiteID }

func (BucketReplicationDisableInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketReplicationDisableInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	if err := requireBucketInSite(ctx, api, in.SiteID, in.Bucket); err != nil {
		return nil, err
	}
	return nil, api.BucketExtra(in.Bucket).DisableReplication(ctx)
}

type BucketPenaltyInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"ペナルティ情報を取得するバケット名。"`
}

func (in BucketPenaltyInput) site() string { return in.SiteID }

func (BucketPenaltyInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketPenaltyInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.BucketExtra(in.Bucket).ReadPenalty(ctx)
}

type BucketUsageInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"利用量を取得するバケット名。"`
}

func (in BucketUsageInput) site() string { return in.SiteID }

func (BucketUsageInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketUsageInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.BucketExtra(in.Bucket).ReadUsage(ctx)
}

type BucketQuotaInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"バケットが属するサイト ID。"`
	Bucket string `arg:"" name:"bucket-name" help:"クォータを取得するバケット名。"`
}

func (in BucketQuotaInput) site() string { return in.SiteID }

func (BucketQuotaInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in BucketQuotaInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.BucketExtra(in.Bucket).ReadQuota(ctx)
}

type PermissionCommands struct {
	GetPermissions      core.Command[API, core.NoRequest, PermissionListInput]                    `cmd:"" name:"list-permissions" help:"サイトのパーミッションを一覧表示します。"`
	CreatePermission    core.Command[API, v2.PermissionBucketControlsBody, PermissionCreateInput] `cmd:"" name:"create-permission" help:"バケット制御を指定してパーミッションを作成します。"`
	GetPermission       core.Command[API, core.NoRequest, PermissionReadInput]                    `cmd:"" name:"read-permission" help:"パーミッションを取得します。"`
	UpdatePermission    core.Command[API, v2.PermissionBucketControlsBody, PermissionUpdateInput] `cmd:"" name:"update-permission" help:"パーミッション名とバケット制御を更新します。"`
	DeletePermission    core.Command[API, core.NoRequest, PermissionDeleteInput]                  `cmd:"" name:"delete-permission" help:"パーミッションを削除します。"`
	GetPermissionKeys   core.Command[API, core.NoRequest, PermissionAccessKeyListInput]           `cmd:"" name:"list-permission-keys" help:"パーミッションのアクセスキーを一覧表示します。"`
	CreatePermissionKey core.Command[API, core.NoRequest, PermissionAccessKeyCreateInput]         `cmd:"" name:"create-permission-key" help:"パーミッションのアクセスキーを発行します。シークレットは作成時の応答にのみ含まれます。"`
	GetPermissionKey    core.Command[API, core.NoRequest, PermissionAccessKeyReadInput]           `cmd:"" name:"read-permission-key" help:"パーミッションのアクセスキーの情報を取得します。"`
	DeletePermissionKey core.Command[API, core.NoRequest, PermissionAccessKeyDeleteInput]         `cmd:"" name:"delete-permission-key" help:"パーミッションのアクセスキーを削除します。"`
}

type PermissionListInput struct {
	core.NoRequestJSON
	SiteID string `arg:"" name:"site-id" help:"一覧を取得するサイト ID。"`
}

func (in PermissionListInput) site() string { return in.SiteID }

func (PermissionListInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (PermissionListInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Permission.List(ctx)
}

type PermissionCreateInput struct {
	core.PlainRequestFlag `set:"request_help=必須です。PermissionBucketControlsBody JSON で、display_name と bucket_controls を指定してください。例: --request @permission.json"`
	SiteID                string `arg:"" name:"site-id" help:"パーミッションを作成するサイト ID。"`
}

func (in PermissionCreateInput) site() string { return in.SiteID }

// Request は --request の JSON を読み込みます。API リクエストに秘密情報は含まれません。
func (in PermissionCreateInput) Request() (v2.PermissionBucketControlsBody, error) {
	var body v2.PermissionBucketControlsBody
	decoded, err := in.DecodeRequest(&body, false)
	if err != nil {
		return body, err
	}
	if !decoded {
		return body, fmt.Errorf("--request が必要です")
	}
	return body, nil
}

func (PermissionCreateInput) Call(ctx context.Context, api API, request v2.PermissionBucketControlsBody) (any, error) {
	return api.Permission.Create(ctx, string(request.DisplayName), request.BucketControls)
}

type PermissionReadInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"参照するパーミッション ID。"`
}

func (in PermissionReadInput) site() string { return in.SiteID }

func (PermissionReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Permission.Read(ctx, in.PermissionID)
}

type PermissionUpdateInput struct {
	core.PlainRequestFlag `set:"request_help=必須です。PermissionBucketControlsBody JSON で、display_name と bucket_controls を指定してください。省略したバケット制御を維持するかは指定した全項目で確認してください。例: --request @permission-update.json"`
	SiteID                string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID          string `arg:"" name:"permission-id" help:"更新するパーミッション ID。"`
}

func (in PermissionUpdateInput) site() string { return in.SiteID }

// Request は --request の JSON を読み込みます。API リクエストに秘密情報は含まれません。
func (in PermissionUpdateInput) Request() (v2.PermissionBucketControlsBody, error) {
	var body v2.PermissionBucketControlsBody
	decoded, err := in.DecodeRequest(&body, false)
	if err != nil {
		return body, err
	}
	if !decoded {
		return body, fmt.Errorf("--request が必要です")
	}
	return body, nil
}

func (in PermissionUpdateInput) Call(ctx context.Context, api API, request v2.PermissionBucketControlsBody) (any, error) {
	return api.Permission.Update(ctx, in.PermissionID, string(request.DisplayName), request.BucketControls)
}

type PermissionDeleteInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"削除するパーミッション ID。"`
}

func (in PermissionDeleteInput) site() string { return in.SiteID }

func (PermissionDeleteInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.Permission.Delete(ctx, in.PermissionID)
}

type PermissionAccessKeyListInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"アクセスキーを一覧表示するパーミッション ID。"`
}

func (in PermissionAccessKeyListInput) site() string { return in.SiteID }

func (PermissionAccessKeyListInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionAccessKeyListInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Permission.ListAccessKeys(ctx, in.PermissionID)
}

type PermissionAccessKeyCreateInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"アクセスキーを発行するパーミッション ID。"`
}

func (in PermissionAccessKeyCreateInput) site() string { return in.SiteID }

func (PermissionAccessKeyCreateInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionAccessKeyCreateInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Permission.CreateAccessKey(ctx, in.PermissionID)
}

type PermissionAccessKeyReadInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"アクセスキーが属するパーミッション ID。"`
	KeyID        string `arg:"" name:"key-id" help:"情報を取得するアクセスキー ID。"`
}

func (in PermissionAccessKeyReadInput) site() string { return in.SiteID }

func (PermissionAccessKeyReadInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionAccessKeyReadInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.Permission.ReadAccessKey(ctx, in.PermissionID, in.KeyID)
}

type PermissionAccessKeyDeleteInput struct {
	core.NoRequestJSON
	SiteID       string `arg:"" name:"site-id" help:"パーミッションが属するサイト ID。"`
	PermissionID string `arg:"" name:"permission-id" help:"アクセスキーが属するパーミッション ID。"`
	KeyID        string `arg:"" name:"key-id" help:"削除するアクセスキー ID。"`
}

func (in PermissionAccessKeyDeleteInput) site() string { return in.SiteID }

func (PermissionAccessKeyDeleteInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

func (in PermissionAccessKeyDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.Permission.DeleteAccessKey(ctx, in.PermissionID, in.KeyID)
}

// requireBucketInSite は、バケットが指定サイトに一意に所属することを確認します。
// 所属を確認できない場合は、削除や設定変更の API を呼び出す前にエラーにします。
func requireBucketInSite(ctx context.Context, api API, siteID, name string) error {
	buckets, err := api.Bucket.List(ctx)
	if err != nil {
		return fmt.Errorf("サイト %q のバケット所属確認に失敗しました: %w", siteID, err)
	}
	matches := 0
	for _, bucket := range buckets {
		if string(bucket.Name) == name {
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf("サイト %q でバケット %q を一意に確認できないため、操作を拒否しました", siteID, name)
	}
	return nil
}
