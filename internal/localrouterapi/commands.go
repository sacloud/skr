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

package localrouterapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	localrouter "github.com/sacloud/sacloud-sdk-go/service/iaas/localrouter"
	"github.com/sacloud/skr/internal/core"
)

// API はローカルルータの操作を公開するサービスのインターフェースです。
type API interface {
	FindWithContext(context.Context, *localrouter.FindRequest) ([]*iaas.LocalRouter, error)
	ReadWithContext(context.Context, *localrouter.ReadRequest) (*iaas.LocalRouter, error)
	CreateWithContext(context.Context, *localrouter.CreateRequest) (*iaas.LocalRouter, error)
	UpdateWithContext(context.Context, *localrouter.UpdateRequest) (*iaas.LocalRouter, error)
	UpdateSettingsWithContext(context.Context, *UpdateSettingsRequest) (*iaas.LocalRouter, error)
	DeleteWithContext(context.Context, *localrouter.DeleteRequest) error
	HealthWithContext(context.Context, *localrouter.HealthRequest) (*iaas.LocalRouterHealth, error)
	MonitorLocalRouterWithContext(context.Context, *localrouter.MonitorLocalRouterRequest) ([]*iaas.MonitorLocalRouterValue, error)
}

// APIFactory は API を構築する関数です。
type APIFactory func() (API, error)

// UpdateSettingsRequest は update-settings の部分更新入力です。
// 指定しない設定は現在値が引き継がれ、Peers や StaticRoutes に空配列を指定すると一覧を消去します。
type UpdateSettingsRequest struct {
	ID           types.ID
	Switch       *iaas.LocalRouterSwitch
	Interface    *iaas.LocalRouterInterface
	Peers        *[]*iaas.LocalRouterPeer
	StaticRoutes *[]*iaas.LocalRouterStaticRoute
}

// Commands は local-router-api のコマンドです。各コマンドは、入力の型 (FindInput など) を
// core.Command に渡して定義します。入力の型が、リクエストの組み立てと API の呼び出しを実装します。
type Commands struct {
	Find               core.Command[API, *localrouter.FindRequest, FindInput]                             `cmd:"" help:"ローカルルータを検索します。例: skr local-router-api find --name example"`
	Create             core.Command[API, *localrouter.CreateRequest, CreateInput]                         `cmd:"" help:"ローカルルータを作成します。スイッチ接続は --switch-id とインターフェースのフラグ、スタティックルートは --static-route を繰り返して指定します。ピア設定など複雑な設定には --request JSON を使います。接続設定を指定する場合はスイッチとインターフェースの両方が必要です。"`
	Read               core.Command[API, *localrouter.ReadRequest, ReadInput]                             `cmd:"" help:"指定した ID のローカルルータを読み取ります。例: skr local-router-api read --id 123456789012"`
	Update             core.Command[API, *localrouter.UpdateRequest, UpdateInput]                         `cmd:"" help:"ローカルルータの指定項目を更新します。省略した設定は変更しません。スイッチやインターフェースのフラグを指定するとその設定全体を置き換え、スタティックルートを指定すると一覧全体を置き換えます。"`
	UpdateSettings     core.Command[API, *UpdateSettingsRequest, UpdateSettingsInput]                     `cmd:"" help:"ローカルルータの接続設定 (スイッチ、インターフェース、スタティックルート、ピア) のみを更新します。省略した設定は変更しません。スイッチとインターフェースの設定全体を組み立てるため、保持したい項目も再指定してください。スイッチ接続の解除は生の API 操作が必要です。"`
	Delete             core.Command[API, *localrouter.DeleteRequest, DeleteInput]                         `cmd:"" help:"指定した ID のローカルルータを削除します。"`
	HealthStatus       core.Command[API, *localrouter.HealthRequest, HealthStatusInput]                   `cmd:"" help:"ローカルルータのピアの稼働状態と学習したルートを取得します。"`
	MonitorLocalRouter core.Command[API, *localrouter.MonitorLocalRouterRequest, MonitorLocalRouterInput] `cmd:"" help:"ローカルルータのトラフィックモニタリングを取得します。"`
}

// NewCommands は各コマンドに Runtime と APIFactory を設定します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	core.Bind(&commands.Find, runtime, factory)
	core.Bind(&commands.Create, runtime, factory)
	core.Bind(&commands.Read, runtime, factory)
	core.Bind(&commands.Update, runtime, factory)
	core.Bind(&commands.UpdateSettings, runtime, factory)
	core.Bind(&commands.Delete, runtime, factory)
	core.Bind(&commands.HealthStatus, runtime, factory)
	core.Bind(&commands.MonitorLocalRouter, runtime, factory)
	return commands
}

// FindInput は find の入力です。
type FindInput struct {
	core.PlainRequestFlag
	Name  *string   `name:"name" help:"任意: 名前の部分一致検索。値を分割せず1要素の Names に変換します。複数名は --request JSON の Names 配列で指定します。"`
	Tags  *[]string `name:"tags" sep:"," help:"任意: タグによる絞り込み。カンマ区切りで指定します。"`
	Count *int      `name:"count" help:"任意: 取得件数。"`
	From  *int      `name:"from" help:"任意: 取得開始位置。"`
}

// Request は検索条件を組み立てます。検索条件はすべて任意で、指定なしは全件検索です。
func (in FindInput) Request() (*localrouter.FindRequest, error) {
	request := &localrouter.FindRequest{}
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

// Call はローカルルータを検索します。
func (FindInput) Call(ctx context.Context, api API, request *localrouter.FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}

// ReadInput は read の入力です。
type ReadInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: ローカルルータ ID。"`
}

// Request は読み取り対象を組み立てます。
func (in ReadInput) Request() (*localrouter.ReadRequest, error) {
	request := &localrouter.ReadRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call はローカルルータを読み取ります。
func (ReadInput) Call(ctx context.Context, api API, request *localrouter.ReadRequest) (any, error) {
	return api.ReadWithContext(ctx, request)
}

// CreateInput は create の入力です。
// Peers[].SecretKey など秘密情報を受け取れるため、--request はファイルまたは標準入力に限ります。
type CreateInput struct {
	core.ProtectedRequestFlag
	Name                      *string   `name:"name" help:"必須: ローカルルータ名。"`
	Description               *string   `name:"description" help:"任意: ローカルルータの説明。"`
	Tags                      *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                    *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	SwitchID                  *string   `name:"switch-id" help:"任意: 接続するスイッチの ID (API の Switch.Code)。スイッチのフラグを指定した場合は必須です。"`
	SwitchCategory            *string   `name:"switch-category" help:"任意: スイッチのカテゴリ (API の Switch.Category)。さくらのクラウドのスイッチは cloud、さくらの VPS などは vps です。"`
	SwitchZoneID              *string   `name:"switch-zone-id" help:"任意: スイッチのゾーン (API の Switch.ZoneID)。is1b など、さくらのクラウドのスイッチではゾーン名です。"`
	InterfaceVirtualIPAddress *string   `name:"interface-virtual-ip-address" help:"任意: VRRP の仮想 IP アドレス (API の Interface.VirtualIPAddress)。"`
	InterfaceIPAddress        []string  `name:"interface-ip-address" sep:"," help:"任意: インターフェースの IP アドレス (API の Interface.IPAddress)。カンマ区切りまたは繰り返しで指定します。"`
	InterfaceNetworkMaskLen   *int      `name:"interface-network-mask-len" help:"任意: ネットワークマスク長 (API の Interface.NetworkMaskLen)。"`
	InterfaceVRID             *int      `name:"interface-vrid" help:"任意: VRRP のグループ ID (API の Interface.VRID)。"`
	StaticRoutes              []string  `name:"static-route" sep:"none" help:"任意: スタティックルートを追加します。形式: prefix=CIDR,next-hop=IP。prefix と next-hop は必須です。繰り返し指定できます。"`
}

func (in CreateInput) hasFlags() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.hasSwitchFlags() || in.hasInterfaceFlags() || in.StaticRoutes != nil
}

func (in CreateInput) hasSwitchFlags() bool {
	return in.SwitchID != nil || in.SwitchCategory != nil || in.SwitchZoneID != nil
}

func (in CreateInput) hasInterfaceFlags() bool {
	return in.InterfaceVirtualIPAddress != nil || in.InterfaceIPAddress != nil ||
		in.InterfaceNetworkMaskLen != nil || in.InterfaceVRID != nil
}

// Request は作成リクエストを組み立てます。
func (in CreateInput) Request() (*localrouter.CreateRequest, error) {
	request := &localrouter.CreateRequest{}
	decoded, err := in.DecodeRequest(request, in.hasFlags())
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, finalizeCreateRequest(request, false)
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name または --request が必要です")
	}
	request, err = createRequestFromFlags(&in)
	if err != nil {
		return nil, err
	}
	return request, finalizeCreateRequest(request, true)
}

// Call はローカルルータを作成します。
func (CreateInput) Call(ctx context.Context, api API, request *localrouter.CreateRequest) (any, error) {
	return api.CreateWithContext(ctx, request)
}

// UpdateInput は update の入力です。
// Peers[].SecretKey など秘密情報を受け取れるため、--request はファイルまたは標準入力に限ります。
type UpdateInput struct {
	core.ProtectedRequestFlag
	ID                        *int64    `name:"id" help:"必須: 更新するローカルルータ ID。"`
	Name                      *string   `name:"name" help:"任意: ローカルルータ名。"`
	Description               *string   `name:"description" help:"任意: ローカルルータの説明。空文字列を指定すると説明を空にします。"`
	Tags                      *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                    *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	SwitchID                  *string   `name:"switch-id" help:"任意: 接続するスイッチの ID (API の Switch.Code)。スイッチのフラグを指定するとスイッチ設定全体を置き換えます。"`
	SwitchCategory            *string   `name:"switch-category" help:"任意: スイッチのカテゴリ (API の Switch.Category)。さくらのクラウドのスイッチは cloud、さくらの VPS などは vps です。"`
	SwitchZoneID              *string   `name:"switch-zone-id" help:"任意: スイッチのゾーン (API の Switch.ZoneID)。is1b など、さくらのクラウドのスイッチではゾーン名です。"`
	InterfaceVirtualIPAddress *string   `name:"interface-virtual-ip-address" help:"任意: VRRP の仮想 IP アドレス (API の Interface.VirtualIPAddress)。"`
	InterfaceIPAddress        []string  `name:"interface-ip-address" sep:"," help:"任意: インターフェースの IP アドレス (API の Interface.IPAddress)。カンマ区切りまたは繰り返しで指定します。"`
	InterfaceNetworkMaskLen   *int      `name:"interface-network-mask-len" help:"任意: ネットワークマスク長 (API の Interface.NetworkMaskLen)。"`
	InterfaceVRID             *int      `name:"interface-vrid" help:"任意: VRRP のグループ ID (API の Interface.VRID)。"`
	StaticRoutes              []string  `name:"static-route" sep:"none" help:"任意: スタティックルート一覧全体を置き換えます。形式: prefix=CIDR,next-hop=IP。prefix と next-hop は必須です。繰り返し指定できます。"`
}

func (in UpdateInput) hasUpdateFields() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.hasSwitchFlags() || in.hasInterfaceFlags() || in.StaticRoutes != nil
}

func (in UpdateInput) hasSwitchFlags() bool {
	return in.SwitchID != nil || in.SwitchCategory != nil || in.SwitchZoneID != nil
}

func (in UpdateInput) hasInterfaceFlags() bool {
	return in.InterfaceVirtualIPAddress != nil || in.InterfaceIPAddress != nil ||
		in.InterfaceNetworkMaskLen != nil || in.InterfaceVRID != nil
}

// Request は更新リクエストを組み立てます。
// 未指定の項目は nil のままにし、SDK が現在値を引き継ぎます。
func (in UpdateInput) Request() (*localrouter.UpdateRequest, error) {
	request := &localrouter.UpdateRequest{}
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

// Call はローカルルータを更新します。
func (UpdateInput) Call(ctx context.Context, api API, request *localrouter.UpdateRequest) (any, error) {
	return api.UpdateWithContext(ctx, request)
}

// UpdateSettingsInput は update-settings の入力です。
// Peers[].SecretKey など秘密情報を受け取れるため、--request はファイルまたは標準入力に限ります。
type UpdateSettingsInput struct {
	core.ProtectedRequestFlag
	ID                        *int64   `name:"id" help:"必須: 更新するローカルルータ ID。--request と併用できます。"`
	SwitchID                  *string  `name:"switch-id" help:"任意: 接続するスイッチの ID (API の Switch.Code)。スイッチのフラグを指定するとスイッチ設定全体を置き換えます。"`
	SwitchCategory            *string  `name:"switch-category" help:"任意: スイッチのカテゴリ (API の Switch.Category)。さくらのクラウドのスイッチは cloud、さくらの VPS などは vps です。"`
	SwitchZoneID              *string  `name:"switch-zone-id" help:"任意: スイッチのゾーン (API の Switch.ZoneID)。is1b など、さくらのクラウドのスイッチではゾーン名です。"`
	InterfaceVirtualIPAddress *string  `name:"interface-virtual-ip-address" help:"任意: VRRP の仮想 IP アドレス (API の Interface.VirtualIPAddress)。"`
	InterfaceIPAddress        []string `name:"interface-ip-address" sep:"," help:"任意: インターフェースの IP アドレス (API の Interface.IPAddress)。カンマ区切りまたは繰り返しで指定します。"`
	InterfaceNetworkMaskLen   *int     `name:"interface-network-mask-len" help:"任意: ネットワークマスク長 (API の Interface.NetworkMaskLen)。"`
	InterfaceVRID             *int     `name:"interface-vrid" help:"任意: VRRP のグループ ID (API の Interface.VRID)。"`
	StaticRoutes              []string `name:"static-route" sep:"none" help:"任意: スタティックルート一覧全体を置き換えます。形式: prefix=CIDR,next-hop=IP。prefix と next-hop は必須です。繰り返し指定できます。"`
}

func (in UpdateSettingsInput) hasFlags() bool {
	return in.hasSwitchFlags() || in.hasInterfaceFlags() || in.StaticRoutes != nil
}

func (in UpdateSettingsInput) hasSwitchFlags() bool {
	return in.SwitchID != nil || in.SwitchCategory != nil || in.SwitchZoneID != nil
}

func (in UpdateSettingsInput) hasInterfaceFlags() bool {
	return in.InterfaceVirtualIPAddress != nil || in.InterfaceIPAddress != nil ||
		in.InterfaceNetworkMaskLen != nil || in.InterfaceVRID != nil
}

// Request は接続設定の更新リクエストを組み立てます。
// --id は対象の指定であり設定フラグではないため、--request とも併用できます。
func (in UpdateSettingsInput) Request() (*UpdateSettingsRequest, error) {
	if in.ID == nil {
		return nil, fmt.Errorf("--id が必要です")
	}
	request := &UpdateSettingsRequest{}
	decoded, err := in.DecodeRequest(request, in.hasFlags())
	if err != nil {
		return nil, err
	}
	if !decoded {
		return updateSettingsRequestFromFlags(&in)
	}
	// リクエスト JSON に ID がある場合は --id と一致する必要があります
	if request.ID != 0 && request.ID != types.ID(*in.ID) {
		return nil, fmt.Errorf("--id とリクエスト JSON の ID が一致しません")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call はローカルルータの接続設定を更新します。
func (UpdateSettingsInput) Call(ctx context.Context, api API, request *UpdateSettingsRequest) (any, error) {
	return api.UpdateSettingsWithContext(ctx, request)
}

// DeleteInput は delete の入力です。
type DeleteInput struct {
	core.PlainRequestFlag
	ID             *int64 `name:"id" help:"必須: 削除するローカルルータ ID。"`
	FailIfNotFound *bool  `name:"fail-if-not-found" help:"対象が存在しない場合にエラーにします。"`
}

// Request は削除対象を組み立てます。
func (in DeleteInput) Request() (*localrouter.DeleteRequest, error) {
	request := &localrouter.DeleteRequest{}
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

// Call はローカルルータを削除します。結果は出力しません。
func (DeleteInput) Call(ctx context.Context, api API, request *localrouter.DeleteRequest) (any, error) {
	return nil, api.DeleteWithContext(ctx, request)
}

// HealthStatusInput は health-status の入力です。
type HealthStatusInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: ローカルルータ ID。"`
}

// Request は取得対象を組み立てます。
func (in HealthStatusInput) Request() (*localrouter.HealthRequest, error) {
	request := &localrouter.HealthRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call はピアの稼働状態と学習したルートを取得します。
func (HealthStatusInput) Call(ctx context.Context, api API, request *localrouter.HealthRequest) (any, error) {
	return api.HealthWithContext(ctx, request)
}

// MonitorLocalRouterInput は monitor-local-router の入力です。
type MonitorLocalRouterInput struct {
	core.PlainRequestFlag
	ID    *int64  `name:"id" help:"必須: ローカルルータ ID。"`
	Start *string `name:"start" help:"任意: 取得開始時刻 (RFC3339 形式)。未指定時は end の1時間前です。"`
	End   *string `name:"end" help:"任意: 取得終了時刻 (RFC3339 形式)。未指定時は現在時刻です。"`
}

// Request はモニタリングの取得条件を組み立てます。
func (in MonitorLocalRouterInput) Request() (*localrouter.MonitorLocalRouterRequest, error) {
	request := &localrouter.MonitorLocalRouterRequest{}
	flagsSet := in.ID != nil || in.Start != nil || in.End != nil
	if decoded, err := in.DecodeRequest(request, flagsSet); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	if err := buildMonitorLocalRouterCondition(&in, request); err != nil {
		return nil, err
	}
	return request, nil
}

// Call はトラフィックのモニタリング値を取得します。
func (MonitorLocalRouterInput) Call(ctx context.Context, api API, request *localrouter.MonitorLocalRouterRequest) (any, error) {
	return api.MonitorLocalRouterWithContext(ctx, request)
}
