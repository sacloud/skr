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

package gslbapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/gslb"
	"github.com/sacloud/skr/internal/core"
)

// API は GSLB の操作を公開するサービスのインターフェースです。
type API interface {
	FindWithContext(context.Context, *gslb.FindRequest) ([]*iaas.GSLB, error)
	ReadWithContext(context.Context, *gslb.ReadRequest) (*iaas.GSLB, error)
	CreateWithContext(context.Context, *gslb.CreateRequest) (*iaas.GSLB, error)
	UpdateWithContext(context.Context, *gslb.UpdateRequest) (*iaas.GSLB, error)
	DeleteWithContext(context.Context, *gslb.DeleteRequest) error
}

// APIFactory は API を構築する関数です。
type APIFactory func() (API, error)

// Commands は gslb-api のコマンドです。各コマンドは、入力の型 (FindInput など) を
// core.Command に渡して定義します。入力の型が、リクエストの組み立てと API の呼び出しを実装します。
type Commands struct {
	Find   core.Command[API, *gslb.FindRequest, FindInput]     `cmd:"" help:"GSLB を検索します。Name は完全一致です。例: skr gslb-api find --name example"`
	Read   core.Command[API, *gslb.ReadRequest, ReadInput]     `cmd:"" help:"指定した ID の GSLB を読み取ります。例: skr gslb-api read --id 123456789012"`
	Create core.Command[API, *gslb.CreateRequest, CreateInput] `cmd:"" help:"GSLB を作成します。監視方法には --health-check-protocol を指定します。実サーバーは --destination-server を繰り返して指定できます。MonitoringSuiteLog など、専用フラグのない API フィールドは --request JSON で指定します。"`
	Update core.Command[API, *gslb.UpdateRequest, UpdateInput] `cmd:"" help:"GSLB の指定項目を更新します。省略した設定は変更しません。ヘルスチェックのフラグを指定すると監視設定全体を置き換えるため、保持したい監視項目も再指定してください。実サーバーを指定すると一覧全体を置き換えます。"`
	Delete core.Command[API, *gslb.DeleteRequest, DeleteInput] `cmd:"" help:"指定した ID の GSLB を削除します。"`
}

// NewCommands は各コマンドに Runtime と APIFactory を設定します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	core.Bind(&commands.Find, runtime, factory)
	core.Bind(&commands.Read, runtime, factory)
	core.Bind(&commands.Create, runtime, factory)
	core.Bind(&commands.Update, runtime, factory)
	core.Bind(&commands.Delete, runtime, factory)
	return commands
}

// FindInput は find の入力です。
type FindInput struct {
	core.PlainRequestFlag
	Name  *string   `name:"name" help:"任意: 名前の完全一致検索。複数名は --request JSON の Names 配列で指定します。"`
	Tags  *[]string `name:"tags" sep:"," help:"任意: タグによる絞り込み。カンマ区切りで指定します。"`
	Count *int      `name:"count" help:"任意: 取得件数。"`
	From  *int      `name:"from" help:"任意: 取得開始位置。"`
}

// Request は検索条件を組み立てます。
func (in FindInput) Request() (*gslb.FindRequest, error) {
	request := &gslb.FindRequest{}
	flagsSet := in.Name != nil || in.Tags != nil || in.Count != nil || in.From != nil
	if decoded, err := in.DecodeRequest(request, flagsSet); decoded || err != nil {
		return request, err
	}
	if in.Name != nil {
		request.Names = []string{*in.Name}
	}
	if in.Tags != nil {
		request.Tags = *in.Tags
	}
	if in.Count != nil {
		request.Count = *in.Count
	}
	if in.From != nil {
		request.From = *in.From
	}
	return request, nil
}

// Call は GSLB を検索します。
func (FindInput) Call(ctx context.Context, api API, request *gslb.FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}

// ReadInput は read の入力です。
type ReadInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: GSLB ID。"`
}

// Request は読み取り対象を組み立てます。
func (in ReadInput) Request() (*gslb.ReadRequest, error) {
	request := &gslb.ReadRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は GSLB を読み取ります。
func (ReadInput) Call(ctx context.Context, api API, request *gslb.ReadRequest) (any, error) {
	return api.ReadWithContext(ctx, request)
}

// CreateInput は create の入力です。
type CreateInput struct {
	core.PlainRequestFlag
	Name                    *string   `name:"name" help:"必須: GSLB 名。"`
	Description             *string   `name:"description" help:"任意: GSLB の説明。"`
	Tags                    *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                  *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	DelayLoop               *int      `name:"delay-loop" help:"任意: 実サーバーのチェック間隔 (秒)。10～60 の整数です。"`
	Weighted                *bool     `name:"weighted" help:"任意: 重み付け応答を有効にします。"`
	SorryServer             *string   `name:"sorry-server" help:"任意: 全実サーバーがダウンした場合の誘導先 IP アドレス。"`
	HealthCheckProtocol     *string   `name:"health-check-protocol" help:"必須: 監視プロトコル (http, https, tcp, ping)。"`
	HealthCheckHostHeader   *string   `name:"health-check-host-header" help:"任意: HealthCheck.HostHeader。"`
	HealthCheckPath         *string   `name:"health-check-path" help:"任意: HealthCheck.Path。"`
	HealthCheckResponseCode *int      `name:"health-check-response-code" help:"任意: HealthCheck.ResponseCode。"`
	HealthCheckPort         *int      `name:"health-check-port" help:"任意: HealthCheck.Port。"`
	DestinationServers      []string  `name:"destination-server" sep:"none" help:"任意: 実サーバーを追加します。形式: ip-address=IP[,enabled=true|false][,weight=1..10000]。繰り返し指定できます。"`
}

// Request は作成リクエストを組み立てます。
func (in CreateInput) Request() (*gslb.CreateRequest, error) {
	request := &gslb.CreateRequest{}
	if decoded, err := in.DecodeRequest(request, in.hasFlags()); decoded || err != nil {
		return request, err
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name または --request が必要です")
	}
	if in.HealthCheckProtocol == nil {
		return nil, fmt.Errorf("--health-check-protocol が必要です")
	}
	return createRequestFromFlags(&in)
}

func (in CreateInput) hasFlags() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.DelayLoop != nil || in.Weighted != nil || in.SorryServer != nil ||
		in.HealthCheckProtocol != nil || in.HealthCheckHostHeader != nil || in.HealthCheckPath != nil ||
		in.HealthCheckResponseCode != nil || in.HealthCheckPort != nil || in.DestinationServers != nil
}

// Call は GSLB を作成します。
func (CreateInput) Call(ctx context.Context, api API, request *gslb.CreateRequest) (any, error) {
	return api.CreateWithContext(ctx, request)
}

// UpdateInput は update の入力です。
type UpdateInput struct {
	core.PlainRequestFlag
	ID                        *int64    `name:"id" help:"必須: 更新する GSLB ID。"`
	Name                      *string   `name:"name" help:"任意: GSLB 名。"`
	Description               *string   `name:"description" help:"任意: GSLB の説明。空文字列を指定すると説明を空にします。"`
	Tags                      *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                    *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	DelayLoop                 *int      `name:"delay-loop" help:"任意: 実サーバーのチェック間隔 (秒)。10～60 の整数です。"`
	Weighted                  *bool     `name:"weighted" help:"任意: 重み付け応答の有効／無効。"`
	SorryServer               *string   `name:"sorry-server" help:"任意: 全実サーバーがダウンした場合の誘導先 IP アドレス。"`
	HealthCheckProtocol       *string   `name:"health-check-protocol" help:"HealthCheck を指定する場合は必須。監視プロトコル (http, https, tcp, ping)。"`
	HealthCheckHostHeader     *string   `name:"health-check-host-header" help:"任意: HealthCheck.HostHeader。"`
	HealthCheckPath           *string   `name:"health-check-path" help:"任意: HealthCheck.Path。"`
	HealthCheckResponseCode   *int      `name:"health-check-response-code" help:"任意: HealthCheck.ResponseCode。"`
	HealthCheckPort           *int      `name:"health-check-port" help:"任意: HealthCheck.Port。"`
	DestinationServers        []string  `name:"destination-server" sep:"none" help:"任意: 実サーバー一覧全体を置き換えます。形式: ip-address=IP[,enabled=true|false][,weight=1..10000]。繰り返し指定できます。"`
	MonitoringSuiteLogEnabled *bool     `name:"monitoring-suite-log-enabled" help:"任意: モニタリングスイートへのログ連携を有効／無効にします。"`
}

// Request は更新リクエストを組み立てます。
// 未指定の項目は nil のままにし、SDK が現在値を引き継ぎます。
func (in UpdateInput) Request() (*gslb.UpdateRequest, error) {
	request := &gslb.UpdateRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil || in.hasUpdateFields()); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request, err := updateRequestFromFlags(&in)
	if err != nil {
		return nil, err
	}
	if !in.hasUpdateFields() {
		return nil, fmt.Errorf("更新するフラグが必要です")
	}
	return request, nil
}

func (in UpdateInput) hasUpdateFields() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.DelayLoop != nil || in.Weighted != nil || in.SorryServer != nil ||
		in.HealthCheckProtocol != nil || in.HealthCheckHostHeader != nil || in.HealthCheckPath != nil ||
		in.HealthCheckResponseCode != nil || in.HealthCheckPort != nil || in.DestinationServers != nil ||
		in.MonitoringSuiteLogEnabled != nil
}

// Call は GSLB を更新します。
func (UpdateInput) Call(ctx context.Context, api API, request *gslb.UpdateRequest) (any, error) {
	return api.UpdateWithContext(ctx, request)
}

// DeleteInput は delete の入力です。
type DeleteInput struct {
	core.PlainRequestFlag
	ID             *int64 `name:"id" help:"必須: 削除する GSLB ID。"`
	FailIfNotFound *bool  `name:"fail-if-not-found" help:"対象が存在しない場合にエラーにします。"`
}

// Request は削除対象を組み立てます。
func (in DeleteInput) Request() (*gslb.DeleteRequest, error) {
	request := &gslb.DeleteRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil || in.FailIfNotFound != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	if in.FailIfNotFound != nil {
		request.FailIfNotFound = *in.FailIfNotFound
	}
	return request, nil
}

// Call は GSLB を削除します。結果は出力しません。
func (DeleteInput) Call(ctx context.Context, api API, request *gslb.DeleteRequest) (any, error) {
	return nil, api.DeleteWithContext(ctx, request)
}
