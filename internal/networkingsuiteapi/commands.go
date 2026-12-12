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

package networkingsuiteapi

import (
	"context"
	"fmt"
	"strings"

	networkingsuite "github.com/sacloud/sacloud-sdk-go/api/networking-suite"
	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/srn"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

const (
	subnetGroupResource         = "sakura.networking-suite.subnet-group"
	subnetResource              = "sakura.networking-suite.subnet"
	interfaceConnectionResource = "sakura.networking-suite.interface-connection"
	addressResource             = "sakura.networking-suite.address"
	interfaceResource           = "sakura.iaas.interface"
)

// ClientFactory は SDK の API クライアントを構築する関数です。
type ClientFactory func() (*v1.Client, error)

// Commands は networking-suite-api のコマンドです。各コマンドは、入力の型を core.Command に渡して定義します。
type Commands struct {
	// operationId 派生名への移行 (ADR 0074) に合わせ、subnet-group / subnet /
	// interface-connection / address のグループ階層を Kong の embed で展開して
	// 1 階層のフラット構造にしています。
	SubnetGroup         SubnetGroupCommands         `embed:""`
	Subnet              SubnetCommands              `embed:""`
	InterfaceConnection InterfaceConnectionCommands `embed:""`
	Address             AddressCommands             `embed:""`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory ClientFactory) Commands {
	var commands Commands
	core.Bind(&commands.SubnetGroup.List, runtime, factory)
	core.Bind(&commands.SubnetGroup.Read, runtime, factory)
	core.Bind(&commands.SubnetGroup.Create, runtime, factory)
	core.Bind(&commands.SubnetGroup.Update, runtime, factory)
	core.Bind(&commands.SubnetGroup.Delete, runtime, factory)
	core.Bind(&commands.Subnet.List, runtime, factory)
	core.Bind(&commands.Subnet.Read, runtime, factory)
	core.Bind(&commands.Subnet.Create, runtime, factory)
	core.Bind(&commands.Subnet.Update, runtime, factory)
	core.Bind(&commands.Subnet.Delete, runtime, factory)
	core.Bind(&commands.InterfaceConnection.Create, runtime, factory)
	core.Bind(&commands.InterfaceConnection.Delete, runtime, factory)
	core.Bind(&commands.Address.List, runtime, factory)
	core.Bind(&commands.Address.Read, runtime, factory)
	return commands
}

// NewClient は SDK の設定から networking-suite の API クライアントを構築します。
func NewClient(trace bool) (*v1.Client, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	return networkingsuite.NewClient(client)
}

// resourceUpdate は SRN で指定したリソースへ送る更新リクエストです。
type resourceUpdate[T any] struct {
	resource srn.SRN
	body     T
}

// outputOf は SDK の戻り値を出力用の値へ変換します。エラーの場合は出力しません。
func outputOf[T any](value T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return value, nil
}

type requiredFlag struct {
	name  string
	value *string
}

func requireFlags(values ...requiredFlag) error {
	var missing []string
	for _, value := range values {
		if value.value == nil {
			missing = append(missing, "--"+value.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s が必要です", strings.Join(missing, " と "))
	}
	return nil
}

func parseSRN(value, expectedResource string) (srn.SRN, error) {
	parsed, err := srn.Parse(value)
	if err != nil {
		return srn.SRN{}, fmt.Errorf("SRN の形式が正しくありません: %w", err)
	}
	if parsed.Resource != expectedResource {
		return srn.SRN{}, fmt.Errorf("SRN のリソース種別が正しくありません: %s を指定してください", expectedResource)
	}
	return parsed, nil
}

type SubnetGroupCommands struct {
	List   core.Command[*v1.Client, core.NoRequest, SubnetGroupListInput]                         `cmd:"" name:"list-subnet-groups" help:"サブネットグループを一覧表示します。例: skr networking-suite-api list-subnet-groups"`
	Read   core.Command[*v1.Client, srn.SRN, SubnetGroupReadInput]                                `cmd:"" name:"read-subnet-group" help:"SRN を指定してサブネットグループを参照します。例: skr networking-suite-api read-subnet-group SUBNET-GROUP-SRN"`
	Create core.Command[*v1.Client, v1.CreateSubnetGroup, SubnetGroupCreateInput]                 `cmd:"" name:"create-subnet-group" help:"リージョン単位のサブネットグループを作成します。例: skr networking-suite-api create-subnet-group --name NAME --description DESCRIPTION --ipv4-address-range-cidr 10.0.0.0/16 --region is1"`
	Update core.Command[*v1.Client, resourceUpdate[v1.UpdateSubnetGroup], SubnetGroupUpdateInput] `cmd:"" name:"update-subnet-group" help:"サブネットグループの名前と説明を更新します。両方の値を指定してください。例: skr networking-suite-api update-subnet-group SUBNET-GROUP-SRN --name NAME --description DESCRIPTION"`
	Delete core.Command[*v1.Client, srn.SRN, SubnetGroupDeleteInput]                              `cmd:"" name:"delete-subnet-group" help:"サブネットグループを削除します。配下のサブネットを先に削除してください。例: skr networking-suite-api delete-subnet-group SUBNET-GROUP-SRN"`
}

// SubnetGroupListInput は list-subnet-groups の入力です。
type SubnetGroupListInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (SubnetGroupListInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はサブネットグループの一覧を取得します。
func (SubnetGroupListInput) Call(ctx context.Context, api *v1.Client, _ core.NoRequest) (any, error) {
	return outputOf(networkingsuite.NewSubnetGroupsOp(api).List(ctx))
}

// SubnetGroupReadInput は read-subnet-group の入力です。
type SubnetGroupReadInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"参照するサブネットグループの SRN。list-subnet-groups の出力に含まれます。"`
}

// Request は SRN を検証します。
func (in SubnetGroupReadInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, subnetGroupResource)
}

// Call はサブネットグループを参照します。
func (SubnetGroupReadInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return outputOf(networkingsuite.NewSubnetGroupsOp(api).Read(ctx, resource))
}

// SubnetGroupCreateInput は create-subnet-group の入力です。
type SubnetGroupCreateInput struct {
	core.PlainRequestFlag `set:"request_help=Name、Description、IPv4AddressRangeCIDR、Region.Code が必要です。"`
	Name                  *string `help:"必須: サブネットグループ名。"`
	Description           *string `help:"必須: サブネットグループの説明。"`
	IPv4AddressRange      *string `name:"ipv4-address-range-cidr" help:"必須: サブネットグループの IPv4 CIDR。10.0.0.0/8、172.16.0.0/12、192.168.0.0/16、100.64.0.0/10 の範囲内で /16 から /28 を指定します。"`
	Region                *string `help:"必須: Region.Code に対応するリージョンコード (例: is1)。"`
}

// Request は入力を検証して API リクエストを組み立てます。
func (in SubnetGroupCreateInput) Request() (v1.CreateSubnetGroup, error) {
	var request v1.CreateSubnetGroup
	flagsSet := in.Name != nil || in.Description != nil || in.IPv4AddressRange != nil || in.Region != nil
	if decoded, err := in.DecodeRequest(&request, flagsSet); decoded || err != nil {
		return request, err
	}
	if err := requireFlags(
		requiredFlag{"name", in.Name},
		requiredFlag{"description", in.Description},
		requiredFlag{"ipv4-address-range-cidr", in.IPv4AddressRange},
		requiredFlag{"region", in.Region},
	); err != nil {
		return v1.CreateSubnetGroup{}, err
	}
	return v1.CreateSubnetGroup{
		Name:                 *in.Name,
		Description:          *in.Description,
		IPv4AddressRangeCIDR: *in.IPv4AddressRange,
		Region:               v1.Region{Code: *in.Region},
	}, nil
}

// Call はサブネットグループを作成します。
func (SubnetGroupCreateInput) Call(ctx context.Context, api *v1.Client, request v1.CreateSubnetGroup) (any, error) {
	return outputOf(networkingsuite.NewSubnetGroupsOp(api).Create(ctx, request))
}

// SubnetGroupUpdateInput は update-subnet-group の入力です。
type SubnetGroupUpdateInput struct {
	core.PlainRequestFlag `set:"request_help=Name と Description が必要です。"`
	SRN                   string  `arg:"" help:"更新するサブネットグループの SRN。"`
	Name                  *string `help:"必須: 更新後の名前。"`
	Description           *string `help:"必須: 更新後の説明。"`
}

// Request は SRN を検証して API リクエストを組み立てます。
func (in SubnetGroupUpdateInput) Request() (resourceUpdate[v1.UpdateSubnetGroup], error) {
	resource, err := parseSRN(in.SRN, subnetGroupResource)
	if err != nil {
		return resourceUpdate[v1.UpdateSubnetGroup]{}, err
	}
	var body v1.UpdateSubnetGroup
	flagsSet := in.Name != nil || in.Description != nil
	if decoded, err := in.DecodeRequest(&body, flagsSet); decoded || err != nil {
		return resourceUpdate[v1.UpdateSubnetGroup]{resource: resource, body: body}, err
	}
	if err := requireFlags(requiredFlag{"name", in.Name}, requiredFlag{"description", in.Description}); err != nil {
		return resourceUpdate[v1.UpdateSubnetGroup]{}, err
	}
	return resourceUpdate[v1.UpdateSubnetGroup]{
		resource: resource,
		body:     v1.UpdateSubnetGroup{Name: *in.Name, Description: *in.Description},
	}, nil
}

// Call はサブネットグループを更新します。
func (SubnetGroupUpdateInput) Call(ctx context.Context, api *v1.Client, request resourceUpdate[v1.UpdateSubnetGroup]) (any, error) {
	return outputOf(networkingsuite.NewSubnetGroupsOp(api).Update(ctx, request.resource, request.body))
}

// SubnetGroupDeleteInput は delete-subnet-group の入力です。
type SubnetGroupDeleteInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"削除するサブネットグループの SRN。配下のサブネットがないことを確認してください。"`
}

// Request は SRN を検証します。
func (in SubnetGroupDeleteInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, subnetGroupResource)
}

// Call はサブネットグループを削除します。出力はありません。
func (SubnetGroupDeleteInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return nil, networkingsuite.NewSubnetGroupsOp(api).Delete(ctx, resource)
}

type SubnetCommands struct {
	List   core.Command[*v1.Client, srn.SRN, SubnetListInput]                           `cmd:"" name:"list-subnets" help:"サブネットグループの SRN を指定してサブネットを一覧表示します。例: skr networking-suite-api list-subnets SUBNET-GROUP-SRN"`
	Read   core.Command[*v1.Client, srn.SRN, SubnetReadInput]                           `cmd:"" name:"read-subnet" help:"SRN を指定してサブネットを参照します。例: skr networking-suite-api read-subnet SUBNET-SRN"`
	Create core.Command[*v1.Client, v1.CreateSubnet, SubnetCreateInput]                 `cmd:"" name:"create-subnet" help:"サブネットグループにゾーン別サブネットを作成します。例: skr networking-suite-api create-subnet --name NAME --description DESCRIPTION --ipv4-address-range-cidr 10.0.1.0/24 --zone is1b --subnet-group-srn SUBNET-GROUP-SRN"`
	Update core.Command[*v1.Client, resourceUpdate[v1.UpdateSubnet], SubnetUpdateInput] `cmd:"" name:"update-subnet" help:"サブネットの名前と説明を更新します。両方の値を指定してください。例: skr networking-suite-api update-subnet SUBNET-SRN --name NAME --description DESCRIPTION"`
	Delete core.Command[*v1.Client, srn.SRN, SubnetDeleteInput]                         `cmd:"" name:"delete-subnet" help:"サブネットを削除します。接続中の NIC がないことを確認してください。例: skr networking-suite-api delete-subnet SUBNET-SRN"`
}

// SubnetListInput は list-subnets の入力です。
type SubnetListInput struct {
	core.NoRequestJSON
	SubnetGroupSRN string `arg:"" help:"一覧を取得する親サブネットグループの SRN。"`
}

// Request は親サブネットグループの SRN を検証します。
func (in SubnetListInput) Request() (srn.SRN, error) {
	return parseSRN(in.SubnetGroupSRN, subnetGroupResource)
}

// Call は親サブネットグループのサブネットを一覧表示します。
func (SubnetListInput) Call(ctx context.Context, api *v1.Client, group srn.SRN) (any, error) {
	return outputOf(networkingsuite.NewSubnetsOp(api).List(ctx, group))
}

// SubnetReadInput は read-subnet の入力です。
type SubnetReadInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"参照するサブネットの SRN。list-subnets SUBNET-GROUP-SRN の出力に含まれます。"`
}

// Request は SRN を検証します。
func (in SubnetReadInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, subnetResource)
}

// Call はサブネットを参照します。
func (SubnetReadInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return outputOf(networkingsuite.NewSubnetsOp(api).Read(ctx, resource))
}

// SubnetCreateInput は create-subnet の入力です。
type SubnetCreateInput struct {
	core.PlainRequestFlag `set:"request_help=Name、Description、IPv4AddressRangeCIDR、Zone.Code、SubnetGroup.SRN が必要です。"`
	Name                  *string `help:"必須: サブネット名。"`
	Description           *string `help:"必須: サブネットの説明。"`
	IPv4AddressRange      *string `name:"ipv4-address-range-cidr" help:"必須: 親範囲内で他のサブネットと重複しない IPv4 CIDR (/16 から /28)。"`
	Zone                  *string `help:"必須: Zone.Code に対応する配置先ゾーンコード (例: is1c)。"`
	SubnetGroupSRN        *string `name:"subnet-group-srn" help:"必須: API の SubnetGroup.SRN に対応する親サブネットグループの SRN。"`
}

// Request は入力を検証して API リクエストを組み立てます。
func (in SubnetCreateInput) Request() (v1.CreateSubnet, error) {
	var request v1.CreateSubnet
	flagsSet := in.Name != nil || in.Description != nil || in.IPv4AddressRange != nil || in.Zone != nil || in.SubnetGroupSRN != nil
	if decoded, err := in.DecodeRequest(&request, flagsSet); decoded || err != nil {
		return request, err
	}
	if err := requireFlags(
		requiredFlag{"name", in.Name},
		requiredFlag{"description", in.Description},
		requiredFlag{"ipv4-address-range-cidr", in.IPv4AddressRange},
		requiredFlag{"zone", in.Zone},
		requiredFlag{"subnet-group-srn", in.SubnetGroupSRN},
	); err != nil {
		return v1.CreateSubnet{}, err
	}
	if _, err := parseSRN(*in.SubnetGroupSRN, subnetGroupResource); err != nil {
		return v1.CreateSubnet{}, fmt.Errorf("--subnet-group-srn: %w", err)
	}
	return v1.CreateSubnet{
		Name:                 *in.Name,
		Description:          *in.Description,
		IPv4AddressRangeCIDR: *in.IPv4AddressRange,
		Zone:                 v1.Zone{Code: *in.Zone},
		SubnetGroup:          v1.SakuraResourceNameRef{SRN: *in.SubnetGroupSRN},
	}, nil
}

// Call はサブネットを作成します。
func (SubnetCreateInput) Call(ctx context.Context, api *v1.Client, request v1.CreateSubnet) (any, error) {
	return outputOf(networkingsuite.NewSubnetsOp(api).Create(ctx, request))
}

// SubnetUpdateInput は update-subnet の入力です。
type SubnetUpdateInput struct {
	core.PlainRequestFlag `set:"request_help=Name と Description が必要です。"`
	SRN                   string  `arg:"" help:"更新するサブネットの SRN。"`
	Name                  *string `help:"必須: 更新後の名前。"`
	Description           *string `help:"必須: 更新後の説明。"`
}

// Request は SRN を検証して API リクエストを組み立てます。
func (in SubnetUpdateInput) Request() (resourceUpdate[v1.UpdateSubnet], error) {
	resource, err := parseSRN(in.SRN, subnetResource)
	if err != nil {
		return resourceUpdate[v1.UpdateSubnet]{}, err
	}
	var body v1.UpdateSubnet
	flagsSet := in.Name != nil || in.Description != nil
	if decoded, err := in.DecodeRequest(&body, flagsSet); decoded || err != nil {
		return resourceUpdate[v1.UpdateSubnet]{resource: resource, body: body}, err
	}
	if err := requireFlags(requiredFlag{"name", in.Name}, requiredFlag{"description", in.Description}); err != nil {
		return resourceUpdate[v1.UpdateSubnet]{}, err
	}
	return resourceUpdate[v1.UpdateSubnet]{
		resource: resource,
		body:     v1.UpdateSubnet{Name: *in.Name, Description: *in.Description},
	}, nil
}

// Call はサブネットを更新します。
func (SubnetUpdateInput) Call(ctx context.Context, api *v1.Client, request resourceUpdate[v1.UpdateSubnet]) (any, error) {
	return outputOf(networkingsuite.NewSubnetsOp(api).Update(ctx, request.resource, request.body))
}

// SubnetDeleteInput は delete-subnet の入力です。
type SubnetDeleteInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"削除するサブネットの SRN。接続中の NIC がないことを確認してください。"`
}

// Request は SRN を検証します。
func (in SubnetDeleteInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, subnetResource)
}

// Call はサブネットを削除します。出力はありません。
func (SubnetDeleteInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return nil, networkingsuite.NewSubnetsOp(api).Delete(ctx, resource)
}

type InterfaceConnectionCommands struct {
	Create core.Command[*v1.Client, networkingsuite.CreateInterfaceConnectionParams, InterfaceConnectionCreateInput] `cmd:"" name:"create-interface-connection" help:"指定したサーバ NIC をサブネットへ接続します。例: skr networking-suite-api create-interface-connection --interface-srn INTERFACE-SRN --subnet-srn SUBNET-SRN"`
	Delete core.Command[*v1.Client, srn.SRN, InterfaceConnectionDeleteInput]                                         `cmd:"" name:"delete-interface-connection" help:"NIC とサブネットの接続を解除します。サーバは停止状態にしてください。例: skr networking-suite-api delete-interface-connection INTERFACE-CONNECTION-SRN"`
}

// InterfaceConnectionCreateInput は create-interface-connection の入力です。
// 入力は個別フラグだけで受け付け、--request は持ちません。
type InterfaceConnectionCreateInput struct {
	core.NoRequestJSON
	InterfaceSRN         *string `name:"interface-srn" help:"必須: 接続するサーバ NIC の SRN。Server read の NIC ID とゾーンから srnv1:sakura-ZONE:sakura.iaas.interface:ID の形式で構成します。"`
	SubnetSRN            *string `name:"subnet-srn" help:"必須: 接続先サブネットの SRN。"`
	EphemeralIPv4Address *string `name:"ephemeral-ipv4-address" help:"任意: API の EphemeralIPv4Address に対応する、サブネット内で未使用の IPv4 アドレス。省略すると自動割り当てです。"`
}

// Request は個別フラグを検証して API リクエストを組み立てます。
func (in InterfaceConnectionCreateInput) Request() (networkingsuite.CreateInterfaceConnectionParams, error) {
	if err := requireFlags(requiredFlag{"interface-srn", in.InterfaceSRN}, requiredFlag{"subnet-srn", in.SubnetSRN}); err != nil {
		return networkingsuite.CreateInterfaceConnectionParams{}, err
	}
	iface, err := parseSRN(*in.InterfaceSRN, interfaceResource)
	if err != nil {
		return networkingsuite.CreateInterfaceConnectionParams{}, fmt.Errorf("--interface-srn: %w", err)
	}
	subnet, err := parseSRN(*in.SubnetSRN, subnetResource)
	if err != nil {
		return networkingsuite.CreateInterfaceConnectionParams{}, fmt.Errorf("--subnet-srn: %w", err)
	}
	return networkingsuite.CreateInterfaceConnectionParams{
		InterfaceSRN: iface,
		SubnetSRN:    subnet,
		IPAddress:    in.EphemeralIPv4Address,
	}, nil
}

// Call はサーバ NIC をサブネットへ接続します。
func (InterfaceConnectionCreateInput) Call(ctx context.Context, api *v1.Client, params networkingsuite.CreateInterfaceConnectionParams) (any, error) {
	return outputOf(networkingsuite.NewInterfaceConnectionOp(api).Create(ctx, params))
}

// InterfaceConnectionDeleteInput は delete-interface-connection の入力です。
type InterfaceConnectionDeleteInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"削除するインターフェースコネクションの SRN。"`
}

// Request は SRN を検証します。
func (in InterfaceConnectionDeleteInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, interfaceConnectionResource)
}

// Call は接続を解除します。出力はありません。
func (InterfaceConnectionDeleteInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return nil, networkingsuite.NewInterfaceConnectionOp(api).Delete(ctx, resource)
}

type AddressCommands struct {
	List core.Command[*v1.Client, networkingsuite.AddressesListParams, AddressListInput] `cmd:"" name:"list-addresses" help:"サブネットに割り当てられた IPv4 アドレスを一覧表示します。例: skr networking-suite-api list-addresses SUBNET-SRN"`
	Read core.Command[*v1.Client, srn.SRN, AddressReadInput]                             `cmd:"" name:"read-address" help:"SRN を指定して IPv4 アドレスを参照します。例: skr networking-suite-api read-address ADDRESS-SRN"`
}

// AddressListInput は list-addresses の入力です。
type AddressListInput struct {
	core.NoRequestJSON
	SubnetSRN              string  `arg:"" help:"アドレス一覧を取得するサブネットの SRN。"`
	InterfaceConnectionSRN *string `name:"interface-connection-srn" help:"任意: 対象のインターフェースコネクション SRN で結果を絞り込みます。"`
}

// Request は SRN を検証して API リクエストを組み立てます。
func (in AddressListInput) Request() (networkingsuite.AddressesListParams, error) {
	subnet, err := parseSRN(in.SubnetSRN, subnetResource)
	if err != nil {
		return networkingsuite.AddressesListParams{}, err
	}
	params := networkingsuite.AddressesListParams{SubnetSRN: subnet}
	if in.InterfaceConnectionSRN != nil {
		connection, err := parseSRN(*in.InterfaceConnectionSRN, interfaceConnectionResource)
		if err != nil {
			return networkingsuite.AddressesListParams{}, fmt.Errorf("--interface-connection-srn: %w", err)
		}
		params.InterfaceConnectionSRN = &connection
	}
	return params, nil
}

// Call は IPv4 アドレスの一覧を取得します。
func (AddressListInput) Call(ctx context.Context, api *v1.Client, params networkingsuite.AddressesListParams) (any, error) {
	return outputOf(networkingsuite.NewAddressesOp(api).List(ctx, params))
}

// AddressReadInput は read-address の入力です。
type AddressReadInput struct {
	core.NoRequestJSON
	SRN string `arg:"" help:"参照するアドレスの SRN。list-addresses SUBNET-SRN の出力に含まれます。"`
}

// Request は SRN を検証します。
func (in AddressReadInput) Request() (srn.SRN, error) {
	return parseSRN(in.SRN, addressResource)
}

// Call は IPv4 アドレスを参照します。
func (AddressReadInput) Call(ctx context.Context, api *v1.Client, resource srn.SRN) (any, error) {
	return outputOf(networkingsuite.NewAddressesOp(api).Read(ctx, resource))
}
