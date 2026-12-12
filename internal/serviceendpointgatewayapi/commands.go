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

// Package serviceendpointgatewayapi はさくらのクラウド
// サービスエンドポイントゲートウェイのコマンド実装を提供します。
package serviceendpointgatewayapi

import (
	"context"
	"fmt"
	"math"

	seg "github.com/sacloud/sacloud-sdk-go/api/service-endpoint-gateway"
	v1 "github.com/sacloud/sacloud-sdk-go/api/service-endpoint-gateway/apis/v1"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

// Commands は service-endpoint-gateway-api のコマンド群です。
type Commands struct {
	// operationId 派生名への移行 (ADR 0074) に合わせ、appliance のグループ階層を
	// Kong の embed で展開して 1 階層のフラット構造にしています。
	Appliance ApplianceCommands `embed:""`
}

// ApplianceCreateInput は Create の入力です。リクエストが単純なスカラー値 (スイッチ ID、
// ネットマスク長、ゲートウェイ IP アドレス) のみで表現できるため、個別フラグと --request の
// JSON の両経路を受け付けます。
type ApplianceCreateInput struct {
	core.PlainRequestFlag `set:"request_help=Appliance.Remark に Switch.ID、Network.NetworkMaskLen、Servers[].IPAddress を指定します。Class と Plan は自動的に設定されます。"`
	SwitchID              *string  `name:"switch-id" help:"必須: 接続先スイッチの ID。スイッチ単体が対象で、ルータ＋スイッチでは利用できません。iaas-api switch list で確認できます。"`
	NetworkMaskLen        *int     `name:"network-mask-len" help:"必須: サービスエンドポイントゲートウェイに割り当てるサブネットマスク長。例: 24"`
	ServerIPs             []string `name:"server-ip" help:"任意: サービスエンドポイントゲートウェイに割り当てる IPv4 アドレス (ゲートウェイアドレス)。ネットマスク長とともにゲートウェイのサブネットを構成します。例: --server-ip 192.168.2.110"`
}

// createRequestBody は --request JSON のデコード先です。API リクエストの Class と
// Plan は SDK の Create が固定値を設定するため、利用者が指定する Remark だけを
// 受け付けます。Remark のデコードは Switch、Network、Servers の指定を検証します。
type createRequestBody struct {
	Appliance struct {
		Remark v1.ModelsRemarkApplianceCreateRemark `json:"Remark"`
	} `json:"Appliance"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in ApplianceCreateInput) Request() (*v1.ModelsApplianceCreateServiceEndpointGatewayRequest, error) {
	flagsSet := in.SwitchID != nil || in.NetworkMaskLen != nil || len(in.ServerIPs) > 0
	var body createRequestBody
	decoded, err := in.DecodeRequest(&body, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &v1.ModelsApplianceCreateServiceEndpointGatewayRequest{
			Appliance: v1.ModelsApplianceApplianceCreateBody{Remark: body.Appliance.Remark},
		}, nil
	}
	if !flagsSet {
		return nil, fmt.Errorf("--request または個別フラグが必要です")
	}
	if in.SwitchID == nil {
		return nil, fmt.Errorf("--switch-id が必要です")
	}
	if in.NetworkMaskLen == nil {
		return nil, fmt.Errorf("--network-mask-len が必要です")
	}
	// サブネットマスク長は API のフィールド (int32) に収まる範囲で受けます
	if *in.NetworkMaskLen < 0 || *in.NetworkMaskLen > math.MaxInt32 {
		return nil, fmt.Errorf("--network-mask-len は 0 から %d の範囲で指定してください", math.MaxInt32)
	}
	// Servers は API のリクエストで必須のため、未指定でも空配列を送ります。
	servers := make([]v1.ModelsRemarkServerRemark, 0, len(in.ServerIPs))
	for _, ip := range in.ServerIPs {
		servers = append(servers, v1.ModelsRemarkServerRemark{IPAddress: ip})
	}
	return &v1.ModelsApplianceCreateServiceEndpointGatewayRequest{
		Appliance: v1.ModelsApplianceApplianceCreateBody{
			Remark: v1.ModelsRemarkApplianceCreateRemark{
				Switch:  v1.ModelsRemarkSwitchRemark{ID: *in.SwitchID},
				Network: v1.ModelsRemarkNetworkRemark{NetworkMaskLen: int32(*in.NetworkMaskLen)},
				Servers: servers,
			},
		},
	}, nil
}

// Call はサービスエンドポイントゲートウェイを作成します。
func (in ApplianceCreateInput) Call(ctx context.Context, api ApplianceAPI, request *v1.ModelsApplianceCreateServiceEndpointGatewayRequest) (any, error) {
	return api.Create(ctx, *request)
}

// NewApplianceAPI は Appliance コマンド用の API を構築します。
func NewApplianceAPI(trace bool) (ApplianceAPI, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	segClient, err := seg.NewClient(client)
	if err != nil {
		return nil, err
	}
	return seg.NewServiceEndpointGatewayOp(segClient), nil
}
