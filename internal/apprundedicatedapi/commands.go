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

// Package apprundedicatedapi は AppRun 専有型 API の低レベルコマンドです。
// 各サブコマンドは入力の型と core.Command の構成で、SDK の公開オペレーションを直接呼び出します。
//
// operationId 派生名への移行 (ADR 0074) に合わせ、cluster / application / version などの
// グループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
// サブコマンド名は OpenAPI の operationId から機械派生した名前です。
package apprundedicatedapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	apprun_dedicated "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated"
	"github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/autoscalinggroup"
	"github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/certificate"
	"github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/cluster"
	"github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/loadbalancer"

	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/version"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

// APIFactory は SDK の API クライアントを構築します。
type APIFactory func() (*v1.Client, error)

// Commands は AppRun 専有型 API の手書きコマンド集合です。
// グループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
type Commands struct {
	Cluster          ClusterCommands          `embed:""`
	Application      ApplicationCommands      `embed:""`
	Version          VersionCommands          `embed:""`
	AutoScalingGroup AutoScalingGroupCommands `embed:""`
	WorkerNode       WorkerNodeCommands       `embed:""`
	LoadBalancer     LoadBalancerCommands     `embed:""`
	Certificate      CertificateCommands      `embed:""`
	ServiceClass     ServiceClassCommands     `embed:""`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	core.Bind(&commands.Cluster.List, runtime, factory)
	core.Bind(&commands.Cluster.Read, runtime, factory)
	core.Bind(&commands.Cluster.Create, runtime, factory)
	core.Bind(&commands.Cluster.Update, runtime, factory)
	core.Bind(&commands.Cluster.Delete, runtime, factory)
	core.Bind(&commands.Application.List, runtime, factory)
	core.Bind(&commands.Application.Create, runtime, factory)
	core.Bind(&commands.Application.Read, runtime, factory)
	core.Bind(&commands.Application.Update, runtime, factory)
	core.Bind(&commands.Application.Delete, runtime, factory)
	core.Bind(&commands.Application.Containers, runtime, factory)
	core.Bind(&commands.Version.List, runtime, factory)
	core.Bind(&commands.Version.Create, runtime, factory)
	core.Bind(&commands.Version.Read, runtime, factory)
	core.Bind(&commands.Version.Delete, runtime, factory)
	core.Bind(&commands.AutoScalingGroup.List, runtime, factory)
	core.Bind(&commands.AutoScalingGroup.Create, runtime, factory)
	core.Bind(&commands.AutoScalingGroup.Read, runtime, factory)
	core.Bind(&commands.AutoScalingGroup.Delete, runtime, factory)
	core.Bind(&commands.WorkerNode.List, runtime, factory)
	core.Bind(&commands.WorkerNode.Read, runtime, factory)
	core.Bind(&commands.WorkerNode.Update, runtime, factory)
	core.Bind(&commands.LoadBalancer.List, runtime, factory)
	core.Bind(&commands.LoadBalancer.Create, runtime, factory)
	core.Bind(&commands.LoadBalancer.Read, runtime, factory)
	core.Bind(&commands.LoadBalancer.Delete, runtime, factory)
	core.Bind(&commands.LoadBalancer.Node.List, runtime, factory)
	core.Bind(&commands.LoadBalancer.Node.Read, runtime, factory)
	core.Bind(&commands.Certificate.List, runtime, factory)
	core.Bind(&commands.Certificate.Create, runtime, factory)
	core.Bind(&commands.Certificate.Read, runtime, factory)
	core.Bind(&commands.Certificate.Update, runtime, factory)
	core.Bind(&commands.Certificate.Delete, runtime, factory)
	core.Bind(&commands.ServiceClass.ListLB, runtime, factory)
	core.Bind(&commands.ServiceClass.ListWorker, runtime, factory)
	return commands
}

// NewClient は SDK の API クライアントを構築します。
func NewClient(trace bool) (*v1.Client, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	return apprun_dedicated.NewClient(client)
}

// noParent は親を持たない操作の親の値です。
type noParent struct{}

// groupScope は AutoScalingGroup の操作対象を示す親です。
type groupScope struct {
	ClusterID v1.ClusterID
	GroupID   v1.AutoScalingGroupID
}

// lbScope はロードバランサの操作対象を示す親です。
type lbScope struct {
	Group          groupScope
	LoadBalancerID v1.LoadBalancerID
}

// pageRequest は一覧操作のリクエストです。Parent は一覧の対象を示します。
type pageRequest[P, C any] struct {
	Parent   P
	MaxItems int64
	Cursor   *C
}

// idRequest は ID を指定する操作のリクエストです。
type idRequest[P, T any] struct {
	Parent P
	ID     T
}

// bodyRequest は本文を送る作成操作のリクエストです。
type bodyRequest[P, B any] struct {
	Parent P
	Body   B
}

// idBodyRequest は ID と本文を送る更新操作のリクエストです。
type idBodyRequest[P, T, B any] struct {
	Parent P
	ID     T
	Body   B
}

// page は一覧の出力形式です。
type page[T any] struct {
	Items      []T `json:"items"`
	NextCursor any `json:"nextCursor,omitempty"`
}

// newPage は SDK の一覧結果を出力用の page に包みます。
func newPage[T any](items []T, next any, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return page[T]{Items: items, NextCursor: next}, nil
}

// requestDecoder は --request の扱いの宣言が提供するデコード処理です。
type requestDecoder interface {
	DecodeRequest(destination any, flagsSet bool) (bool, error)
}

// decodeBody は --request の JSON を本文の型へデコードします。
// 個別フラグを持たない操作のため、--request が無い場合はエラーにします。
func decodeBody[B any](decoder requestDecoder) (B, error) {
	var body B
	decoded, err := decoder.DecodeRequest(&body, false)
	if err != nil {
		return body, err
	}
	if !decoded {
		return body, fmt.Errorf("--request で API リクエストを指定してください")
	}
	return body, nil
}

// parseID は文字列の ID を SDK の ID 型へ変換します。
func parseID[T any](value string) (T, error) {
	var id T
	data, err := json.Marshal(value)
	if err != nil {
		return id, fmt.Errorf("ID を読み込めません: %w", err)
	}
	if err := json.Unmarshal(data, &id); err != nil {
		return id, fmt.Errorf("ID %q の形式が正しくありません: %w", value, err)
	}
	return id, nil
}

func parseCursor[T any](value *string) (*T, error) {
	if value == nil {
		return nil, nil
	}
	cursor, err := parseID[T](*value)
	if err != nil {
		return nil, fmt.Errorf("カーソル: %w", err)
	}
	return &cursor, nil
}

func parseVersionNumber(value string) (v1.ApplicationVersionNumber, error) {
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("バージョン %q は32ビット整数で指定してください: %w", value, err)
	}
	return v1.ApplicationVersionNumber(parsed), nil
}

// ClusterCommands はクラスタのコマンド群です。
type ClusterCommands struct {
	List   core.Command[*v1.Client, pageRequest[noParent, v1.ClusterID], ClusterListInput]                           `cmd:"" name:"list-clusters" help:"クラスタを一覧表示します。JSON 出力には items と nextCursor が含まれます。"`
	Read   core.Command[*v1.Client, idRequest[noParent, v1.ClusterID], ClusterReadInput]                             `cmd:"" name:"read-cluster" help:"クラスタ ID を指定して詳細を取得します。"`
	Create core.Command[*v1.Client, bodyRequest[noParent, cluster.CreateParams], ClusterCreateInput]                 `cmd:"" name:"create-cluster" help:"クラスタを作成します。サービスプリンシパル ID とポート設定を含む JSON を指定します。"`
	Update core.Command[*v1.Client, idBodyRequest[noParent, v1.ClusterID, cluster.UpdateParams], ClusterUpdateInput] `cmd:"" name:"update-cluster" help:"クラスタの設定を更新します。更新対象の JSON を指定します。"`
	Delete core.Command[*v1.Client, idRequest[noParent, v1.ClusterID], ClusterDeleteInput]                           `cmd:"" name:"delete-cluster" help:"クラスタを削除します。関連リソースがないことを確認してください。"`
}

// ClusterListInput はクラスタの一覧を取得します。
type ClusterListInput struct {
	core.NoRequestJSON
	MaxItems int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor   *string `help:"前ページの nextCursor。"`
}

// Request はカーソルを検証して一覧のリクエストを組み立てます。
func (in ClusterListInput) Request() (pageRequest[noParent, v1.ClusterID], error) {
	cursor, err := parseCursor[v1.ClusterID](in.Cursor)
	if err != nil {
		return pageRequest[noParent, v1.ClusterID]{}, err
	}
	return pageRequest[noParent, v1.ClusterID]{MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call は一覧を取得します。一覧 API はサマリーを返すため、ReadClusterSummary のまま出力します。
func (ClusterListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[noParent, v1.ClusterID]) (any, error) {
	return newPage(apprun_dedicated.NewClusterOp(api).List(ctx, request.MaxItems, request.Cursor))
}

// ClusterReadInput はクラスタの詳細を取得します。
type ClusterReadInput struct {
	core.NoRequestJSON
	ID string `arg:"" help:"参照するクラスタ ID。"`
}

// Request は ID を検証します。
func (in ClusterReadInput) Request() (idRequest[noParent, v1.ClusterID], error) {
	id, err := parseID[v1.ClusterID](in.ID)
	return idRequest[noParent, v1.ClusterID]{ID: id}, err
}

// Call はクラスタの詳細を取得します。
func (ClusterReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[noParent, v1.ClusterID]) (any, error) {
	return apprun_dedicated.NewClusterOp(api).Read(ctx, request.ID)
}

// ClusterCreateInput はクラスタを作成します。
type ClusterCreateInput struct {
	core.PlainRequestFlag "set:\"request_help=必須: name、ports、servicePrincipalID です。ロードバランサの待受ポートを使わない場合も ports は必須のため [] を指定します。letsEncryptEmail は Let's Encrypt の証明書発行に使うメールアドレスです。\""
}

// Request は --request の JSON を作成リクエストとして読み込みます。
func (in ClusterCreateInput) Request() (bodyRequest[noParent, cluster.CreateParams], error) {
	body, err := decodeBody[cluster.CreateParams](in.PlainRequestFlag)
	return bodyRequest[noParent, cluster.CreateParams]{Body: body}, err
}

// Call はクラスタを作成します。
func (ClusterCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[noParent, cluster.CreateParams]) (any, error) {
	return apprun_dedicated.NewClusterOp(api).Create(ctx, request.Body)
}

// ClusterUpdateInput はクラスタの設定を更新します。
type ClusterUpdateInput struct {
	core.PlainRequestFlag "set:\"request_help=必須: servicePrincipalID です。Let's Encrypt のメールアドレスは letsEncryptEmail に指定します。\""
	ID                    string `arg:"" help:"更新するクラスタ ID。"`
}

// Request は ID と更新内容を検証します。
func (in ClusterUpdateInput) Request() (idBodyRequest[noParent, v1.ClusterID, cluster.UpdateParams], error) {
	id, err := parseID[v1.ClusterID](in.ID)
	if err != nil {
		return idBodyRequest[noParent, v1.ClusterID, cluster.UpdateParams]{}, err
	}
	body, err := decodeBody[cluster.UpdateParams](in.PlainRequestFlag)
	return idBodyRequest[noParent, v1.ClusterID, cluster.UpdateParams]{ID: id, Body: body}, err
}

// Call はクラスタを更新します。結果は出力しません。
func (ClusterUpdateInput) Call(ctx context.Context, api *v1.Client, request idBodyRequest[noParent, v1.ClusterID, cluster.UpdateParams]) (any, error) {
	return nil, apprun_dedicated.NewClusterOp(api).Update(ctx, request.ID, request.Body)
}

// ClusterDeleteInput はクラスタを削除します。
type ClusterDeleteInput struct {
	core.NoRequestJSON
	ID string `arg:"" help:"削除するクラスタ ID。"`
}

// Request は ID を検証します。
func (in ClusterDeleteInput) Request() (idRequest[noParent, v1.ClusterID], error) {
	id, err := parseID[v1.ClusterID](in.ID)
	return idRequest[noParent, v1.ClusterID]{ID: id}, err
}

// Call はクラスタを削除します。結果は出力しません。
func (ClusterDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[noParent, v1.ClusterID]) (any, error) {
	return nil, apprun_dedicated.NewClusterOp(api).Delete(ctx, request.ID)
}

// ApplicationCommands はアプリケーションのコマンド群です。
type ApplicationCommands struct {
	List       core.Command[*v1.Client, pageRequest[noParent, v1.ApplicationID], ApplicationListInput]             `cmd:"" name:"list-applications" help:"アプリケーションを一覧表示します。"`
	Create     core.Command[*v1.Client, bodyRequest[v1.ClusterID, string], ApplicationCreateInput]                 `cmd:"" name:"create-application" help:"アプリケーションをクラスタに登録します。"`
	Read       core.Command[*v1.Client, idRequest[noParent, v1.ApplicationID], ApplicationReadInput]               `cmd:"" name:"read-application" help:"アプリケーション ID を指定して詳細を取得します。"`
	Update     core.Command[*v1.Client, idBodyRequest[noParent, v1.ApplicationID, *int32], ApplicationUpdateInput] `cmd:"" name:"update-application" help:"アクティブバージョンを切り替えるか、--deactivate で停止します。"`
	Delete     core.Command[*v1.Client, idRequest[noParent, v1.ApplicationID], ApplicationDeleteInput]             `cmd:"" name:"delete-application" help:"アプリケーションを削除します。削除前に対象 ID を確認してください。"`
	Containers core.Command[*v1.Client, idRequest[noParent, v1.ApplicationID], ApplicationContainersInput]         `cmd:"" name:"list-application-containers" help:"アプリケーションのコンテナ配置と状態を取得します。"`
}

// ApplicationListInput はアプリケーションの一覧を取得します。
type ApplicationListInput struct {
	core.NoRequestJSON
	MaxItems int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor   *string `help:"前ページの nextCursor。"`
}

// Request はカーソルを検証して一覧のリクエストを組み立てます。
func (in ApplicationListInput) Request() (pageRequest[noParent, v1.ApplicationID], error) {
	cursor, err := parseCursor[v1.ApplicationID](in.Cursor)
	if err != nil {
		return pageRequest[noParent, v1.ApplicationID]{}, err
	}
	return pageRequest[noParent, v1.ApplicationID]{MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はアプリケーションの一覧を取得します。
func (ApplicationListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[noParent, v1.ApplicationID]) (any, error) {
	return newPage(apprun_dedicated.NewApplicationOp(api).List(ctx, request.MaxItems, request.Cursor))
}

// ApplicationCreateInput はアプリケーションをクラスタに登録します。
type ApplicationCreateInput struct {
	core.NoRequestJSON
	Name      string `required:"" help:"アプリケーション名。"`
	ClusterID string `name:"cluster-id" required:"" help:"作成先クラスタの ID。"`
}

// Request は ID を検証して作成リクエストを組み立てます。
func (in ApplicationCreateInput) Request() (bodyRequest[v1.ClusterID, string], error) {
	clusterID, err := parseID[v1.ClusterID](in.ClusterID)
	return bodyRequest[v1.ClusterID, string]{Parent: clusterID, Body: in.Name}, err
}

// Call はアプリケーションを登録します。
func (ApplicationCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[v1.ClusterID, string]) (any, error) {
	return apprun_dedicated.NewApplicationOp(api).Create(ctx, request.Body, request.Parent)
}

// ApplicationReadInput はアプリケーションの詳細を取得します。
type ApplicationReadInput struct {
	core.NoRequestJSON
	ID string `arg:"" help:"参照するアプリケーション ID。"`
}

// Request は ID を検証します。
func (in ApplicationReadInput) Request() (idRequest[noParent, v1.ApplicationID], error) {
	id, err := parseID[v1.ApplicationID](in.ID)
	return idRequest[noParent, v1.ApplicationID]{ID: id}, err
}

// Call はアプリケーションの詳細を取得します。
func (ApplicationReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[noParent, v1.ApplicationID]) (any, error) {
	return apprun_dedicated.NewApplicationOp(api).Read(ctx, request.ID)
}

// ApplicationUpdateInput はアクティブバージョンを切り替えるか解除します。
type ApplicationUpdateInput struct {
	core.NoRequestJSON
	ID            string `arg:"" help:"更新するアプリケーション ID。"`
	ActiveVersion *int32 `name:"active-version" help:"アクティブにするバージョン番号。"`
	Deactivate    bool   `help:"アクティブバージョンを解除します。--active-version とは併用できません。"`
}

// Request は --active-version と --deactivate の指定を検証します。
// Deactivate を指定した場合、本文は nil になり、アクティブバージョンの解除を表します。
func (in ApplicationUpdateInput) Request() (idBodyRequest[noParent, v1.ApplicationID, *int32], error) {
	if (in.ActiveVersion == nil) == !in.Deactivate {
		return idBodyRequest[noParent, v1.ApplicationID, *int32]{}, fmt.Errorf("--active-version または --deactivate のいずれか一方を指定してください")
	}
	id, err := parseID[v1.ApplicationID](in.ID)
	return idBodyRequest[noParent, v1.ApplicationID, *int32]{ID: id, Body: in.ActiveVersion}, err
}

// Call はアクティブバージョンを更新します。結果は出力しません。
func (ApplicationUpdateInput) Call(ctx context.Context, api *v1.Client, request idBodyRequest[noParent, v1.ApplicationID, *int32]) (any, error) {
	return nil, apprun_dedicated.NewApplicationOp(api).Update(ctx, request.ID, request.Body)
}

// ApplicationDeleteInput はアプリケーションを削除します。
type ApplicationDeleteInput struct {
	core.NoRequestJSON
	ID string `arg:"" help:"削除するアプリケーション ID。"`
}

// Request は ID を検証します。
func (in ApplicationDeleteInput) Request() (idRequest[noParent, v1.ApplicationID], error) {
	id, err := parseID[v1.ApplicationID](in.ID)
	return idRequest[noParent, v1.ApplicationID]{ID: id}, err
}

// Call はアプリケーションを削除します。結果は出力しません。
func (ApplicationDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[noParent, v1.ApplicationID]) (any, error) {
	return nil, apprun_dedicated.NewApplicationOp(api).Delete(ctx, request.ID)
}

// ApplicationContainersInput はアプリケーションのコンテナ配置を取得します。
type ApplicationContainersInput struct {
	core.NoRequestJSON
	ID string `arg:"" help:"状態を取得するアプリケーション ID。"`
}

// Request は ID を検証します。
func (in ApplicationContainersInput) Request() (idRequest[noParent, v1.ApplicationID], error) {
	id, err := parseID[v1.ApplicationID](in.ID)
	return idRequest[noParent, v1.ApplicationID]{ID: id}, err
}

// Call はコンテナ配置と状態を取得します。
func (ApplicationContainersInput) Call(ctx context.Context, api *v1.Client, request idRequest[noParent, v1.ApplicationID]) (any, error) {
	return apprun_dedicated.NewApplicationOp(api).Containers(ctx, request.ID)
}

// VersionCommands はアプリケーションバージョンのコマンド群です。
type VersionCommands struct {
	List   core.Command[*v1.Client, pageRequest[v1.ApplicationID, v1.ApplicationVersionNumber], VersionListInput] `cmd:"" name:"list-application-versions" help:"アプリケーションのバージョンを一覧表示します。"`
	Create core.Command[*v1.Client, bodyRequest[v1.ApplicationID, version.CreateParams], VersionCreateInput]      `cmd:"" name:"create-application-version" help:"アプリケーションバージョンを作成します。"`
	Read   core.Command[*v1.Client, idRequest[v1.ApplicationID, v1.ApplicationVersionNumber], VersionReadInput]   `cmd:"" name:"read-application-version" help:"バージョンの詳細を取得します。"`
	Delete core.Command[*v1.Client, idRequest[v1.ApplicationID, v1.ApplicationVersionNumber], VersionDeleteInput] `cmd:"" name:"delete-application-version" help:"バージョンを削除します。"`
}

// VersionListInput はバージョンの一覧を取得します。
type VersionListInput struct {
	core.NoRequestJSON
	ApplicationID string `name:"application-id" required:"" help:"対象アプリケーション ID。"`
	MaxItems      int64  `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor        *int32 `help:"前ページの nextCursor。"`
}

// Request はアプリケーション ID を検証して一覧のリクエストを組み立てます。
func (in VersionListInput) Request() (pageRequest[v1.ApplicationID, v1.ApplicationVersionNumber], error) {
	applicationID, err := parseID[v1.ApplicationID](in.ApplicationID)
	if err != nil {
		return pageRequest[v1.ApplicationID, v1.ApplicationVersionNumber]{}, err
	}
	var cursor *v1.ApplicationVersionNumber
	if in.Cursor != nil {
		value := v1.ApplicationVersionNumber(*in.Cursor)
		cursor = &value
	}
	return pageRequest[v1.ApplicationID, v1.ApplicationVersionNumber]{Parent: applicationID, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はバージョンの一覧を取得します。
func (VersionListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[v1.ApplicationID, v1.ApplicationVersionNumber]) (any, error) {
	return newPage(apprun_dedicated.NewVersionOp(api, request.Parent).List(ctx, request.MaxItems, request.Cursor))
}

// VersionCreateInput はアプリケーションバージョンを作成します。
// 環境変数の値や registryPassword など秘密情報を含むため、--request はファイルまたは標準入力に限ります。
type VersionCreateInput struct {
	core.ProtectedRequestFlag "set:\"request_help=必須: image、cpu、memory、scalingMode、registryPasswordAction、exposedPorts、envVars です。envVars は環境変数で、API のリクエストでは env という名前のフィールドに対応します。registryUsername と registryPassword は省略でき、省略時は API のリクエストに null として送信されます。scalingMode が manual のときは fixedScale を、cpu のときは minScale と maxScale も指定します。\""
	ApplicationID             string `name:"application-id" required:"" help:"対象アプリケーション ID。"`
}

// Request は --request の JSON を作成リクエストとして読み込みます。
func (in VersionCreateInput) Request() (bodyRequest[v1.ApplicationID, version.CreateParams], error) {
	applicationID, err := parseID[v1.ApplicationID](in.ApplicationID)
	if err != nil {
		return bodyRequest[v1.ApplicationID, version.CreateParams]{}, err
	}
	body, err := decodeBody[version.CreateParams](in.ProtectedRequestFlag)
	return bodyRequest[v1.ApplicationID, version.CreateParams]{Parent: applicationID, Body: body}, err
}

// Call はバージョンを作成します。
func (VersionCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[v1.ApplicationID, version.CreateParams]) (any, error) {
	return apprun_dedicated.NewVersionOp(api, request.Parent).Create(ctx, request.Body)
}

// VersionReadInput はバージョンの詳細を取得します。
type VersionReadInput struct {
	core.NoRequestJSON
	ApplicationID string `name:"application-id" required:"" help:"対象アプリケーション ID。"`
	Version       string `arg:"" help:"参照するバージョン番号。"`
}

// Request はアプリケーション ID とバージョン番号を検証します。
func (in VersionReadInput) Request() (idRequest[v1.ApplicationID, v1.ApplicationVersionNumber], error) {
	return versionIDRequest(in.ApplicationID, in.Version)
}

// Call はバージョンの詳細を取得します。
func (VersionReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ApplicationID, v1.ApplicationVersionNumber]) (any, error) {
	return apprun_dedicated.NewVersionOp(api, request.Parent).Read(ctx, request.ID)
}

// VersionDeleteInput はバージョンを削除します。
type VersionDeleteInput struct {
	core.NoRequestJSON
	ApplicationID string `name:"application-id" required:"" help:"対象アプリケーション ID。"`
	Version       string `arg:"" help:"削除するバージョン番号。"`
}

// Request はアプリケーション ID とバージョン番号を検証します。
func (in VersionDeleteInput) Request() (idRequest[v1.ApplicationID, v1.ApplicationVersionNumber], error) {
	return versionIDRequest(in.ApplicationID, in.Version)
}

// Call はバージョンを削除します。結果は出力しません。
func (VersionDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ApplicationID, v1.ApplicationVersionNumber]) (any, error) {
	return nil, apprun_dedicated.NewVersionOp(api, request.Parent).Delete(ctx, request.ID)
}

// versionIDRequest はアプリケーション ID とバージョン番号を検証して ID のリクエストを組み立てます。
func versionIDRequest(applicationID, version string) (idRequest[v1.ApplicationID, v1.ApplicationVersionNumber], error) {
	parentID, err := parseID[v1.ApplicationID](applicationID)
	if err != nil {
		return idRequest[v1.ApplicationID, v1.ApplicationVersionNumber]{}, err
	}
	number, err := parseVersionNumber(version)
	if err != nil {
		return idRequest[v1.ApplicationID, v1.ApplicationVersionNumber]{}, err
	}
	return idRequest[v1.ApplicationID, v1.ApplicationVersionNumber]{Parent: parentID, ID: number}, nil
}

// AutoScalingGroupCommands はオートスケーリンググループのコマンド群です。
type AutoScalingGroupCommands struct {
	List   core.Command[*v1.Client, pageRequest[v1.ClusterID, v1.AutoScalingGroupID], AutoScalingGroupListInput]           `cmd:"" name:"list-auto-scaling-groups" help:"クラスタ内のグループを一覧表示します。"`
	Create core.Command[*v1.Client, bodyRequest[v1.ClusterID, autoscalinggroup.CreateParams], AutoScalingGroupCreateInput] `cmd:"" name:"create-auto-scaling-group" help:"クラスタにオートスケーリンググループを作成します。"`
	Read   core.Command[*v1.Client, idRequest[v1.ClusterID, v1.AutoScalingGroupID], AutoScalingGroupReadInput]             `cmd:"" name:"read-auto-scaling-group" help:"グループの詳細を取得します。"`
	Delete core.Command[*v1.Client, idRequest[v1.ClusterID, v1.AutoScalingGroupID], AutoScalingGroupDeleteInput]           `cmd:"" name:"delete-auto-scaling-group" help:"グループを削除します。"`
}

// AutoScalingGroupListInput はクラスタ内のグループを一覧表示します。
type AutoScalingGroupListInput struct {
	core.NoRequestJSON
	ClusterID string  `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	MaxItems  int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor    *string `help:"前ページの nextCursor。"`
}

// Request はクラスタ ID とカーソルを検証します。
func (in AutoScalingGroupListInput) Request() (pageRequest[v1.ClusterID, v1.AutoScalingGroupID], error) {
	clusterID, err := parseID[v1.ClusterID](in.ClusterID)
	if err != nil {
		return pageRequest[v1.ClusterID, v1.AutoScalingGroupID]{}, err
	}
	cursor, err := parseCursor[v1.AutoScalingGroupID](in.Cursor)
	if err != nil {
		return pageRequest[v1.ClusterID, v1.AutoScalingGroupID]{}, err
	}
	return pageRequest[v1.ClusterID, v1.AutoScalingGroupID]{Parent: clusterID, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はグループの一覧を取得します。
func (AutoScalingGroupListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[v1.ClusterID, v1.AutoScalingGroupID]) (any, error) {
	return newPage(apprun_dedicated.NewAutoScalingGroupOp(api, request.Parent).List(ctx, request.MaxItems, request.Cursor))
}

// AutoScalingGroupCreateInput はクラスタにオートスケーリンググループを作成します。
type AutoScalingGroupCreateInput struct {
	core.PlainRequestFlag "set:\"request_help=必須: name、zone、workerServiceClassPath、minNodes、maxNodes、interfaces です。nameServers は省略できます。\""
	ClusterID             string `name:"cluster-id" required:"" help:"作成先クラスタ ID。"`
}

// Request はクラスタ ID と --request の JSON を検証します。
func (in AutoScalingGroupCreateInput) Request() (bodyRequest[v1.ClusterID, autoscalinggroup.CreateParams], error) {
	clusterID, err := parseID[v1.ClusterID](in.ClusterID)
	if err != nil {
		return bodyRequest[v1.ClusterID, autoscalinggroup.CreateParams]{}, err
	}
	body, err := decodeBody[autoscalinggroup.CreateParams](in.PlainRequestFlag)
	return bodyRequest[v1.ClusterID, autoscalinggroup.CreateParams]{Parent: clusterID, Body: body}, err
}

// Call はグループを作成します。
func (AutoScalingGroupCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[v1.ClusterID, autoscalinggroup.CreateParams]) (any, error) {
	return apprun_dedicated.NewAutoScalingGroupOp(api, request.Parent).Create(ctx, request.Body)
}

// AutoScalingGroupReadInput はグループの詳細を取得します。
type AutoScalingGroupReadInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"参照するグループ ID。"`
}

// Request はクラスタ ID とグループ ID を検証します。
func (in AutoScalingGroupReadInput) Request() (idRequest[v1.ClusterID, v1.AutoScalingGroupID], error) {
	return autoScalingGroupIDRequest(in.ClusterID, in.AutoScalingGroupID)
}

// Call はグループの詳細を取得します。
func (AutoScalingGroupReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ClusterID, v1.AutoScalingGroupID]) (any, error) {
	return apprun_dedicated.NewAutoScalingGroupOp(api, request.Parent).Read(ctx, request.ID)
}

// AutoScalingGroupDeleteInput はグループを削除します。
type AutoScalingGroupDeleteInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"削除するグループ ID。"`
}

// Request はクラスタ ID とグループ ID を検証します。
func (in AutoScalingGroupDeleteInput) Request() (idRequest[v1.ClusterID, v1.AutoScalingGroupID], error) {
	return autoScalingGroupIDRequest(in.ClusterID, in.AutoScalingGroupID)
}

// Call はグループを削除します。結果は出力しません。
func (AutoScalingGroupDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ClusterID, v1.AutoScalingGroupID]) (any, error) {
	return nil, apprun_dedicated.NewAutoScalingGroupOp(api, request.Parent).Delete(ctx, request.ID)
}

// autoScalingGroupIDRequest はクラスタ ID とグループ ID を検証して ID のリクエストを組み立てます。
func autoScalingGroupIDRequest(clusterID, groupID string) (idRequest[v1.ClusterID, v1.AutoScalingGroupID], error) {
	parentID, err := parseID[v1.ClusterID](clusterID)
	if err != nil {
		return idRequest[v1.ClusterID, v1.AutoScalingGroupID]{}, err
	}
	id, err := parseID[v1.AutoScalingGroupID](groupID)
	if err != nil {
		return idRequest[v1.ClusterID, v1.AutoScalingGroupID]{}, err
	}
	return idRequest[v1.ClusterID, v1.AutoScalingGroupID]{Parent: parentID, ID: id}, nil
}

// WorkerNodeCommands はワーカノードのコマンド群です。
type WorkerNodeCommands struct {
	List   core.Command[*v1.Client, pageRequest[groupScope, v1.WorkerNodeID], WorkerNodeListInput]           `cmd:"" name:"list-worker-nodes" help:"グループ内のワーカノードを一覧表示します。"`
	Read   core.Command[*v1.Client, idRequest[groupScope, v1.WorkerNodeID], WorkerNodeReadInput]             `cmd:"" name:"read-worker-node" help:"ワーカノードの詳細を取得します。"`
	Update core.Command[*v1.Client, idBodyRequest[groupScope, v1.WorkerNodeID, bool], WorkerNodeUpdateInput] `cmd:"" name:"update-worker-node-draining" help:"ワーカノードの draining 状態を変更します。"`
}

// WorkerNodeListInput はグループ内のワーカノードを一覧表示します。
type WorkerNodeListInput struct {
	core.NoRequestJSON
	ClusterID          string  `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string  `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	MaxItems           int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor             *string `help:"前ページの nextCursor。"`
}

// Request はグループの指定とカーソルを検証します。
func (in WorkerNodeListInput) Request() (pageRequest[groupScope, v1.WorkerNodeID], error) {
	scope, err := parseGroupScope(in.ClusterID, in.AutoScalingGroupID)
	if err != nil {
		return pageRequest[groupScope, v1.WorkerNodeID]{}, err
	}
	cursor, err := parseCursor[v1.WorkerNodeID](in.Cursor)
	if err != nil {
		return pageRequest[groupScope, v1.WorkerNodeID]{}, err
	}
	return pageRequest[groupScope, v1.WorkerNodeID]{Parent: scope, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はワーカノードの一覧を取得します。一覧 API はサマリーを返すため、WorkerNodeSummary のまま出力します。
func (WorkerNodeListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[groupScope, v1.WorkerNodeID]) (any, error) {
	return newPage(apprun_dedicated.NewWorkerNodeOp(api, request.Parent.ClusterID, request.Parent.GroupID).List(ctx, request.MaxItems, request.Cursor))
}

// WorkerNodeReadInput はワーカノードの詳細を取得します。
type WorkerNodeReadInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	WorkerNodeID       string `name:"worker-node-id" required:"" help:"参照するワーカノード ID。"`
}

// Request はグループの指定とワーカノード ID を検証します。
func (in WorkerNodeReadInput) Request() (idRequest[groupScope, v1.WorkerNodeID], error) {
	scope, err := parseGroupScope(in.ClusterID, in.AutoScalingGroupID)
	if err != nil {
		return idRequest[groupScope, v1.WorkerNodeID]{}, err
	}
	id, err := parseID[v1.WorkerNodeID](in.WorkerNodeID)
	return idRequest[groupScope, v1.WorkerNodeID]{Parent: scope, ID: id}, err
}

// Call はワーカノードの詳細を取得します。
func (WorkerNodeReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[groupScope, v1.WorkerNodeID]) (any, error) {
	return apprun_dedicated.NewWorkerNodeOp(api, request.Parent.ClusterID, request.Parent.GroupID).Read(ctx, request.ID)
}

// WorkerNodeUpdateInput はワーカノードの draining 状態を変更します。
type WorkerNodeUpdateInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	WorkerNodeID       string `name:"worker-node-id" required:"" help:"更新するワーカノード ID。"`
	Draining           string `name:"draining" enum:"true,false" required:"" help:"draining 状態。true で draining、false で解除します。"`
}

// Request は指定を検証し、draining の値を bool に変換します。
func (in WorkerNodeUpdateInput) Request() (idBodyRequest[groupScope, v1.WorkerNodeID, bool], error) {
	scope, err := parseGroupScope(in.ClusterID, in.AutoScalingGroupID)
	if err != nil {
		return idBodyRequest[groupScope, v1.WorkerNodeID, bool]{}, err
	}
	id, err := parseID[v1.WorkerNodeID](in.WorkerNodeID)
	if err != nil {
		return idBodyRequest[groupScope, v1.WorkerNodeID, bool]{}, err
	}
	draining, err := strconv.ParseBool(in.Draining)
	if err != nil {
		return idBodyRequest[groupScope, v1.WorkerNodeID, bool]{}, fmt.Errorf("--draining は true または false で指定してください: %w", err)
	}
	return idBodyRequest[groupScope, v1.WorkerNodeID, bool]{Parent: scope, ID: id, Body: draining}, nil
}

// Call はワーカノードの draining 状態を更新します。結果は出力しません。
func (WorkerNodeUpdateInput) Call(ctx context.Context, api *v1.Client, request idBodyRequest[groupScope, v1.WorkerNodeID, bool]) (any, error) {
	return nil, apprun_dedicated.NewWorkerNodeOp(api, request.Parent.ClusterID, request.Parent.GroupID).Update(ctx, request.ID, request.Body)
}

// parseGroupScope はクラスタ ID とグループ ID を検証します。
func parseGroupScope(clusterID, groupID string) (groupScope, error) {
	parsedCluster, err := parseID[v1.ClusterID](clusterID)
	if err != nil {
		return groupScope{}, err
	}
	parsedGroup, err := parseID[v1.AutoScalingGroupID](groupID)
	if err != nil {
		return groupScope{}, err
	}
	return groupScope{ClusterID: parsedCluster, GroupID: parsedGroup}, nil
}

// LoadBalancerCommands はロードバランサのコマンド群です。
type LoadBalancerCommands struct {
	List   core.Command[*v1.Client, pageRequest[groupScope, v1.LoadBalancerID], LoadBalancerListInput]           `cmd:"" name:"list-load-balancers" help:"グループ内のロードバランサを一覧表示します。"`
	Create core.Command[*v1.Client, bodyRequest[groupScope, loadbalancer.CreateParams], LoadBalancerCreateInput] `cmd:"" name:"create-load-balancer" help:"ロードバランサを作成します。"`
	Read   core.Command[*v1.Client, idRequest[groupScope, v1.LoadBalancerID], LoadBalancerReadInput]             `cmd:"" name:"read-load-balancer" help:"ロードバランサの詳細を取得します。"`
	Delete core.Command[*v1.Client, idRequest[groupScope, v1.LoadBalancerID], LoadBalancerDeleteInput]           `cmd:"" name:"delete-load-balancer" help:"ロードバランサを削除します。"`
	Node   LoadBalancerNodeCommands                                                                              `embed:""`
}

// LoadBalancerNodeCommands はロードバランサノードのコマンド群です。
type LoadBalancerNodeCommands struct {
	List core.Command[*v1.Client, pageRequest[lbScope, v1.LoadBalancerNodeID], LoadBalancerNodeListInput] `cmd:"" name:"list-load-balancer-nodes" help:"ロードバランサのノード一覧を取得します。"`
	Read core.Command[*v1.Client, idRequest[lbScope, v1.LoadBalancerNodeID], LoadBalancerNodeReadInput]   `cmd:"" name:"read-load-balancer-node" help:"ロードバランサノードの詳細を取得します。"`
}

// LoadBalancerListInput はグループ内のロードバランサを一覧表示します。
type LoadBalancerListInput struct {
	core.NoRequestJSON
	ClusterID          string  `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string  `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	MaxItems           int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor             *string `help:"前ページの nextCursor。"`
}

// Request はグループの指定とカーソルを検証します。
func (in LoadBalancerListInput) Request() (pageRequest[groupScope, v1.LoadBalancerID], error) {
	scope, err := parseGroupScope(in.ClusterID, in.AutoScalingGroupID)
	if err != nil {
		return pageRequest[groupScope, v1.LoadBalancerID]{}, err
	}
	cursor, err := parseCursor[v1.LoadBalancerID](in.Cursor)
	if err != nil {
		return pageRequest[groupScope, v1.LoadBalancerID]{}, err
	}
	return pageRequest[groupScope, v1.LoadBalancerID]{Parent: scope, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はロードバランサの一覧を取得します。一覧 API はサマリーを返すため、ReadLoadBalancerSummary のまま出力します。
func (LoadBalancerListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[groupScope, v1.LoadBalancerID]) (any, error) {
	return newPage(apprun_dedicated.NewLoadBalancerOp(api, request.Parent.ClusterID, request.Parent.GroupID).List(ctx, request.MaxItems, request.Cursor))
}

// LoadBalancerCreateInput はロードバランサを作成します。
type LoadBalancerCreateInput struct {
	core.PlainRequestFlag "set:\"request_help=必須: name、serviceClassPath、interfaces です。nameServers は省略できます。serviceClassPath は list-load-balancer-service-classes で確認できます。\""
	ClusterID             string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID    string `name:"auto-scaling-group-id" required:"" help:"作成先グループ ID。"`
}

// Request はグループの指定と --request の JSON を検証します。
func (in LoadBalancerCreateInput) Request() (bodyRequest[groupScope, loadbalancer.CreateParams], error) {
	scope, err := parseGroupScope(in.ClusterID, in.AutoScalingGroupID)
	if err != nil {
		return bodyRequest[groupScope, loadbalancer.CreateParams]{}, err
	}
	body, err := decodeBody[loadbalancer.CreateParams](in.PlainRequestFlag)
	return bodyRequest[groupScope, loadbalancer.CreateParams]{Parent: scope, Body: body}, err
}

// Call はロードバランサを作成します。
func (LoadBalancerCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[groupScope, loadbalancer.CreateParams]) (any, error) {
	return apprun_dedicated.NewLoadBalancerOp(api, request.Parent.ClusterID, request.Parent.GroupID).Create(ctx, request.Body)
}

// LoadBalancerReadInput はロードバランサの詳細を取得します。
type LoadBalancerReadInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	LoadBalancerID     string `name:"load-balancer-id" required:"" help:"参照するロードバランサ ID。"`
}

// Request はグループの指定とロードバランサ ID を検証します。
func (in LoadBalancerReadInput) Request() (idRequest[groupScope, v1.LoadBalancerID], error) {
	return loadBalancerIDRequest(in.ClusterID, in.AutoScalingGroupID, in.LoadBalancerID)
}

// Call はロードバランサの詳細を取得します。
func (LoadBalancerReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[groupScope, v1.LoadBalancerID]) (any, error) {
	return apprun_dedicated.NewLoadBalancerOp(api, request.Parent.ClusterID, request.Parent.GroupID).Read(ctx, request.ID)
}

// LoadBalancerDeleteInput はロードバランサを削除します。
type LoadBalancerDeleteInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	LoadBalancerID     string `name:"load-balancer-id" required:"" help:"削除するロードバランサ ID。"`
}

// Request はグループの指定とロードバランサ ID を検証します。
func (in LoadBalancerDeleteInput) Request() (idRequest[groupScope, v1.LoadBalancerID], error) {
	return loadBalancerIDRequest(in.ClusterID, in.AutoScalingGroupID, in.LoadBalancerID)
}

// Call はロードバランサを削除します。結果は出力しません。
func (LoadBalancerDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[groupScope, v1.LoadBalancerID]) (any, error) {
	return nil, apprun_dedicated.NewLoadBalancerOp(api, request.Parent.ClusterID, request.Parent.GroupID).Delete(ctx, request.ID)
}

// loadBalancerIDRequest はグループの指定とロードバランサ ID を検証して ID のリクエストを組み立てます。
func loadBalancerIDRequest(clusterID, groupID, loadBalancerID string) (idRequest[groupScope, v1.LoadBalancerID], error) {
	scope, err := parseGroupScope(clusterID, groupID)
	if err != nil {
		return idRequest[groupScope, v1.LoadBalancerID]{}, err
	}
	id, err := parseID[v1.LoadBalancerID](loadBalancerID)
	return idRequest[groupScope, v1.LoadBalancerID]{Parent: scope, ID: id}, err
}

// LoadBalancerNodeListInput はロードバランサのノード一覧を取得します。
type LoadBalancerNodeListInput struct {
	core.NoRequestJSON
	ClusterID          string  `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string  `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	LoadBalancerID     string  `name:"load-balancer-id" required:"" help:"対象ロードバランサ ID。"`
	MaxItems           int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor             *string `help:"前ページの nextCursor。"`
}

// Request はロードバランサの指定とカーソルを検証します。
func (in LoadBalancerNodeListInput) Request() (pageRequest[lbScope, v1.LoadBalancerNodeID], error) {
	scope, err := parseLBScope(in.ClusterID, in.AutoScalingGroupID, in.LoadBalancerID)
	if err != nil {
		return pageRequest[lbScope, v1.LoadBalancerNodeID]{}, err
	}
	cursor, err := parseCursor[v1.LoadBalancerNodeID](in.Cursor)
	if err != nil {
		return pageRequest[lbScope, v1.LoadBalancerNodeID]{}, err
	}
	return pageRequest[lbScope, v1.LoadBalancerNodeID]{Parent: scope, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call はロードバランサのノード一覧を取得します。
func (LoadBalancerNodeListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[lbScope, v1.LoadBalancerNodeID]) (any, error) {
	return newPage(apprun_dedicated.NewLoadBalancerOp(api, request.Parent.Group.ClusterID, request.Parent.Group.GroupID).ListNodes(ctx, request.Parent.LoadBalancerID, request.MaxItems, request.Cursor))
}

// LoadBalancerNodeReadInput はロードバランサノードの詳細を取得します。
type LoadBalancerNodeReadInput struct {
	core.NoRequestJSON
	ClusterID          string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	AutoScalingGroupID string `name:"auto-scaling-group-id" required:"" help:"対象グループ ID。"`
	LoadBalancerID     string `name:"load-balancer-id" required:"" help:"対象ロードバランサ ID。"`
	NodeID             string `name:"node-id" required:"" help:"参照するロードバランサノード ID。"`
}

// Request はロードバランサの指定とノード ID を検証します。
func (in LoadBalancerNodeReadInput) Request() (idRequest[lbScope, v1.LoadBalancerNodeID], error) {
	scope, err := parseLBScope(in.ClusterID, in.AutoScalingGroupID, in.LoadBalancerID)
	if err != nil {
		return idRequest[lbScope, v1.LoadBalancerNodeID]{}, err
	}
	id, err := parseID[v1.LoadBalancerNodeID](in.NodeID)
	return idRequest[lbScope, v1.LoadBalancerNodeID]{Parent: scope, ID: id}, err
}

// Call はロードバランサノードの詳細を取得します。
func (LoadBalancerNodeReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[lbScope, v1.LoadBalancerNodeID]) (any, error) {
	return apprun_dedicated.NewLoadBalancerOp(api, request.Parent.Group.ClusterID, request.Parent.Group.GroupID).ReadNode(ctx, request.Parent.LoadBalancerID, request.ID)
}

// parseLBScope はクラスタ ID、グループ ID、ロードバランサ ID を検証します。
func parseLBScope(clusterID, groupID, loadBalancerID string) (lbScope, error) {
	scope, err := parseGroupScope(clusterID, groupID)
	if err != nil {
		return lbScope{}, err
	}
	lbID, err := parseID[v1.LoadBalancerID](loadBalancerID)
	if err != nil {
		return lbScope{}, err
	}
	return lbScope{Group: scope, LoadBalancerID: lbID}, nil
}

// CertificateCommands は証明書のコマンド群です。
type CertificateCommands struct {
	List   core.Command[*v1.Client, pageRequest[v1.ClusterID, v1.CertificateID], CertificateListInput]                               `cmd:"" name:"list-certificates" help:"クラスタの証明書一覧を取得します。"`
	Create core.Command[*v1.Client, bodyRequest[v1.ClusterID, certificate.CreateParams], CertificateCreateInput]                     `cmd:"" name:"create-certificate" help:"証明書を作成します。PEM を含む JSON は保護したファイルまたは標準入力から渡してください。"`
	Read   core.Command[*v1.Client, idRequest[v1.ClusterID, v1.CertificateID], CertificateReadInput]                                 `cmd:"" name:"read-certificate" help:"証明書の詳細を取得します。"`
	Update core.Command[*v1.Client, idBodyRequest[v1.ClusterID, v1.CertificateID, certificate.UpdateParams], CertificateUpdateInput] `cmd:"" name:"update-certificate" help:"証明書を更新します。PEM を含む JSON は保護したファイルまたは標準入力から渡してください。"`
	Delete core.Command[*v1.Client, idRequest[v1.ClusterID, v1.CertificateID], CertificateDeleteInput]                               `cmd:"" name:"delete-certificate" help:"証明書を削除します。"`
}

// CertificateListInput はクラスタの証明書一覧を取得します。
type CertificateListInput struct {
	core.NoRequestJSON
	ClusterID string  `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	MaxItems  int64   `name:"max-items" default:"20" help:"1ページあたりの最大件数。実 API が受け付ける上限を超える値はエラーになります。"`
	Cursor    *string `help:"前ページの nextCursor。"`
}

// Request はクラスタ ID とカーソルを検証します。
func (in CertificateListInput) Request() (pageRequest[v1.ClusterID, v1.CertificateID], error) {
	clusterID, err := parseID[v1.ClusterID](in.ClusterID)
	if err != nil {
		return pageRequest[v1.ClusterID, v1.CertificateID]{}, err
	}
	cursor, err := parseCursor[v1.CertificateID](in.Cursor)
	if err != nil {
		return pageRequest[v1.ClusterID, v1.CertificateID]{}, err
	}
	return pageRequest[v1.ClusterID, v1.CertificateID]{Parent: clusterID, MaxItems: in.MaxItems, Cursor: cursor}, nil
}

// Call は証明書の一覧を取得します。
func (CertificateListInput) Call(ctx context.Context, api *v1.Client, request pageRequest[v1.ClusterID, v1.CertificateID]) (any, error) {
	return newPage(apprun_dedicated.NewCertificateOp(api, request.Parent).List(ctx, request.MaxItems, request.Cursor))
}

// CertificateCreateInput は証明書を作成します。
// 秘密鍵を含むため、--request はファイルまたは標準入力に限ります。
type CertificateCreateInput struct {
	core.ProtectedRequestFlag "set:\"request_help=必須: name、certificatePem、privatekeyPem です。中間証明書は intermediateCertificatePem に指定します。\""
	ClusterID                 string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
}

// Request はクラスタ ID と --request の JSON を検証します。
func (in CertificateCreateInput) Request() (bodyRequest[v1.ClusterID, certificate.CreateParams], error) {
	clusterID, err := parseID[v1.ClusterID](in.ClusterID)
	if err != nil {
		return bodyRequest[v1.ClusterID, certificate.CreateParams]{}, err
	}
	body, err := decodeBody[certificate.CreateParams](in.ProtectedRequestFlag)
	return bodyRequest[v1.ClusterID, certificate.CreateParams]{Parent: clusterID, Body: body}, err
}

// Call は証明書を作成します。
func (CertificateCreateInput) Call(ctx context.Context, api *v1.Client, request bodyRequest[v1.ClusterID, certificate.CreateParams]) (any, error) {
	return apprun_dedicated.NewCertificateOp(api, request.Parent).Create(ctx, request.Body)
}

// CertificateReadInput は証明書の詳細を取得します。
type CertificateReadInput struct {
	core.NoRequestJSON
	ClusterID     string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	CertificateID string `name:"certificate-id" required:"" help:"参照する証明書 ID。"`
}

// Request はクラスタ ID と証明書 ID を検証します。
func (in CertificateReadInput) Request() (idRequest[v1.ClusterID, v1.CertificateID], error) {
	return certificateIDRequest(in.ClusterID, in.CertificateID)
}

// Call は証明書の詳細を取得します。
func (CertificateReadInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ClusterID, v1.CertificateID]) (any, error) {
	return apprun_dedicated.NewCertificateOp(api, request.Parent).Read(ctx, request.ID)
}

// CertificateUpdateInput は証明書を更新します。
// 秘密鍵を含むため、--request はファイルまたは標準入力に限ります。
type CertificateUpdateInput struct {
	core.ProtectedRequestFlag "set:\"request_help=必須: name、certificatePem、privatekeyPem です。中間証明書は intermediateCertificatePem に指定します。\""
	ClusterID                 string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	CertificateID             string `name:"certificate-id" required:"" help:"更新する証明書 ID。"`
}

// Request はクラスタ ID、証明書 ID、--request の JSON を検証します。
func (in CertificateUpdateInput) Request() (idBodyRequest[v1.ClusterID, v1.CertificateID, certificate.UpdateParams], error) {
	id, err := certificateIDRequest(in.ClusterID, in.CertificateID)
	if err != nil {
		return idBodyRequest[v1.ClusterID, v1.CertificateID, certificate.UpdateParams]{}, err
	}
	body, err := decodeBody[certificate.UpdateParams](in.ProtectedRequestFlag)
	return idBodyRequest[v1.ClusterID, v1.CertificateID, certificate.UpdateParams]{Parent: id.Parent, ID: id.ID, Body: body}, err
}

// Call は証明書を更新します。結果は出力しません。
func (CertificateUpdateInput) Call(ctx context.Context, api *v1.Client, request idBodyRequest[v1.ClusterID, v1.CertificateID, certificate.UpdateParams]) (any, error) {
	return nil, apprun_dedicated.NewCertificateOp(api, request.Parent).Update(ctx, request.ID, request.Body)
}

// CertificateDeleteInput は証明書を削除します。
type CertificateDeleteInput struct {
	core.NoRequestJSON
	ClusterID     string `name:"cluster-id" required:"" help:"対象クラスタ ID。"`
	CertificateID string `name:"certificate-id" required:"" help:"削除する証明書 ID。"`
}

// Request はクラスタ ID と証明書 ID を検証します。
func (in CertificateDeleteInput) Request() (idRequest[v1.ClusterID, v1.CertificateID], error) {
	return certificateIDRequest(in.ClusterID, in.CertificateID)
}

// Call は証明書を削除します。結果は出力しません。
func (CertificateDeleteInput) Call(ctx context.Context, api *v1.Client, request idRequest[v1.ClusterID, v1.CertificateID]) (any, error) {
	return nil, apprun_dedicated.NewCertificateOp(api, request.Parent).Delete(ctx, request.ID)
}

// certificateIDRequest はクラスタ ID と証明書 ID を検証して ID のリクエストを組み立てます。
func certificateIDRequest(clusterID, certificateID string) (idRequest[v1.ClusterID, v1.CertificateID], error) {
	parentID, err := parseID[v1.ClusterID](clusterID)
	if err != nil {
		return idRequest[v1.ClusterID, v1.CertificateID]{}, err
	}
	id, err := parseID[v1.CertificateID](certificateID)
	if err != nil {
		return idRequest[v1.ClusterID, v1.CertificateID]{}, err
	}
	return idRequest[v1.ClusterID, v1.CertificateID]{Parent: parentID, ID: id}, nil
}

// ServiceClassCommands はサービスクラスのコマンド群です。
type ServiceClassCommands struct {
	ListLB     core.Command[*v1.Client, core.NoRequest, ServiceClassListLBInput]     `cmd:"" name:"list-load-balancer-service-classes" help:"ロードバランサのサービスクラス一覧を取得します。"`
	ListWorker core.Command[*v1.Client, core.NoRequest, ServiceClassListWorkerInput] `cmd:"" name:"list-worker-service-classes" help:"ワーカノードのサービスクラス一覧を取得します。"`
}

// ServiceClassListLBInput はロードバランサのサービスクラス一覧を取得します。
type ServiceClassListLBInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (ServiceClassListLBInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はロードバランサのサービスクラス一覧を取得します。
func (ServiceClassListLBInput) Call(ctx context.Context, api *v1.Client, _ core.NoRequest) (any, error) {
	return apprun_dedicated.NewServiceClassOp(api).ListLB(ctx)
}

// ServiceClassListWorkerInput はワーカノードのサービスクラス一覧を取得します。
type ServiceClassListWorkerInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (ServiceClassListWorkerInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はワーカノードのサービスクラス一覧を取得します。
func (ServiceClassListWorkerInput) Call(ctx context.Context, api *v1.Client, _ core.NoRequest) (any, error) {
	return apprun_dedicated.NewServiceClassOp(api).ListWorker(ctx)
}
