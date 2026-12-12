// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package dnsapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/dns"
	"github.com/sacloud/skr/internal/core"
)

// API は DNS の操作を公開するサービスのインターフェースです。
type API interface {
	FindWithContext(context.Context, *dns.FindRequest) ([]*iaas.DNS, error)
	ReadWithContext(context.Context, *dns.ReadRequest) (*iaas.DNS, error)
	CreateWithContext(context.Context, *dns.CreateRequest) (*iaas.DNS, error)
	UpdateWithContext(context.Context, *dns.UpdateRequest) (*iaas.DNS, error)
	DeleteWithContext(context.Context, *dns.DeleteRequest) error
}

// APIFactory は API を構築する関数です。
type APIFactory func() (API, error)

// Commands は dns-api のコマンドです。各コマンドは、入力の型 (FindInput など) を
// core.Command に渡して定義します。入力の型が、リクエストの組み立てと API の呼び出しを実装します。
type Commands struct {
	Find   core.Command[API, *dns.FindRequest, FindInput]     `cmd:"" help:"DNS ゾーンを検索します。--name はゾーン名の部分一致検索です。例: skr dns-api find --name example"`
	Read   core.Command[API, *dns.ReadRequest, ReadInput]     `cmd:"" help:"指定した ID の DNS ゾーンを読み取ります。レコード一覧と権威 DNS サーバーも返します。例: skr dns-api read --id 123456789012"`
	Create core.Command[API, *dns.CreateRequest, CreateInput] `cmd:"" help:"DNS ゾーンを作成します。レコードは --record を繰り返して指定します。ゾーン名の変更はできないため、既存の DNS ゾーン名と重複しない名前を指定してください。カンマを含むレコード値など、フラグで表現できない値は --request JSON を使います。"`
	Update core.Command[API, *dns.UpdateRequest, UpdateInput] `cmd:"" help:"DNS ゾーンの指定項目を更新します。省略した設定は変更しません。--record を指定するとレコード一覧全体を置き換えるため、保持したいレコードも再指定してください。ゾーン名 (Name) は変更できません。"`
	Delete core.Command[API, *dns.DeleteRequest, DeleteInput] `cmd:"" help:"指定した ID の DNS ゾーンを削除します。"`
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
	Name  *string   `name:"name" help:"任意: ゾーン名の部分一致検索。値を分割せず1要素の Names に変換します。複数名は --request JSON の Names 配列で指定します。"`
	Tags  *[]string `name:"tags" sep:"," help:"任意: タグによる絞り込み。カンマ区切りで指定します。"`
	Count *int      `name:"count" help:"任意: 取得件数。"`
	From  *int      `name:"from" help:"任意: 取得開始位置。"`
}

// Request は検索条件を組み立てます。
func (in FindInput) Request() (*dns.FindRequest, error) {
	request := &dns.FindRequest{}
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

// Call は DNS ゾーンを検索します。
func (FindInput) Call(ctx context.Context, api API, request *dns.FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}

// ReadInput は read の入力です。
type ReadInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: DNS ゾーン ID。"`
}

// Request は読み取り対象を組み立てます。
func (in ReadInput) Request() (*dns.ReadRequest, error) {
	request := &dns.ReadRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は DNS ゾーンを読み取ります。
func (ReadInput) Call(ctx context.Context, api API, request *dns.ReadRequest) (any, error) {
	return api.ReadWithContext(ctx, request)
}

// CreateInput は create の入力です。
type CreateInput struct {
	core.PlainRequestFlag
	Name                      *string   `name:"name" help:"必須: DNS ゾーン名 (例: example.com)。作成後に変更できません。"`
	Description               *string   `name:"description" help:"任意: DNS ゾーンの説明。"`
	Tags                      *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                    *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	Records                   []string  `name:"record" sep:"none" help:"任意: 作成時に登録するレコード。形式: name=レコード名,type=レコード種別,rdata=レコード値,ttl=秒。繰り返し指定できます。type には A, AAAA, ALIAS, CNAME, NS, MX, TXT, SRV, CAA, HTTPS, SVCB, PTR を指定できます。"`
	MonitoringSuiteLogEnabled *bool     `name:"monitoring-suite-log-enabled" help:"任意: モニタリングスイートへのログ連携を有効にします。"`
}

// Request は作成リクエストを組み立てます。
// レコードは未指定でも空配列を送り、レコードを持たないゾーンの作成を明示します。
func (in CreateInput) Request() (*dns.CreateRequest, error) {
	request := &dns.CreateRequest{}
	flagsSet := in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.Records != nil || in.MonitoringSuiteLogEnabled != nil
	if decoded, err := in.DecodeRequest(request, flagsSet); decoded || err != nil {
		return request, err
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name または --request が必要です")
	}
	records, err := parseDNSRecords(in.Records)
	if err != nil {
		return nil, err
	}
	if records == nil {
		records = make(iaas.DNSRecords, 0)
	}
	request.Name = *in.Name
	request.Records = records
	if in.Description != nil {
		request.Description = *in.Description
	}
	if in.Tags != nil {
		request.Tags = types.Tags(*in.Tags)
	}
	if in.IconID != nil {
		request.IconID = types.ID(*in.IconID)
	}
	if in.MonitoringSuiteLogEnabled != nil {
		request.MonitoringSuiteLog = &iaas.MonitoringSuiteLog{Enabled: *in.MonitoringSuiteLogEnabled}
	}
	return request, nil
}

// Call は DNS ゾーンを作成します。
func (CreateInput) Call(ctx context.Context, api API, request *dns.CreateRequest) (any, error) {
	return api.CreateWithContext(ctx, request)
}

// UpdateInput は update の入力です。
type UpdateInput struct {
	core.PlainRequestFlag
	ID                        *int64    `name:"id" help:"必須: 更新する DNS ゾーン ID。"`
	Description               *string   `name:"description" help:"任意: DNS ゾーンの説明。空文字列を指定すると説明を空にします。"`
	Tags                      *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                    *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	Records                   []string  `name:"record" sep:"none" help:"任意: レコード一覧全体を置き換えます。形式: name=レコード名,type=レコード種別,rdata=レコード値,ttl=秒。繰り返し指定できます。指定しない場合は既存のレコードを維持します。"`
	MonitoringSuiteLogEnabled *bool     `name:"monitoring-suite-log-enabled" help:"任意: モニタリングスイートへのログ連携を有効／無効にします。"`
}

// Request は更新リクエストを組み立てます。
// 未指定の項目は nil のままにし、SDK が現在値を引き継ぎます。
func (in UpdateInput) Request() (*dns.UpdateRequest, error) {
	request := &dns.UpdateRequest{}
	hasUpdateFields := in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.Records != nil || in.MonitoringSuiteLogEnabled != nil
	if decoded, err := in.DecodeRequest(request, in.ID != nil || hasUpdateFields); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	if !hasUpdateFields {
		return nil, fmt.Errorf("更新するフラグが必要です")
	}
	request.ID = types.ID(*in.ID)
	request.Description = in.Description
	if in.Tags != nil {
		tags := types.Tags(*in.Tags)
		request.Tags = &tags
	}
	if in.IconID != nil {
		iconID := types.ID(*in.IconID)
		request.IconID = &iconID
	}
	if in.Records != nil {
		records, err := parseDNSRecords(in.Records)
		if err != nil {
			return nil, err
		}
		request.Records = records
	}
	if in.MonitoringSuiteLogEnabled != nil {
		request.MonitoringSuiteLog = &iaas.MonitoringSuiteLog{Enabled: *in.MonitoringSuiteLogEnabled}
	}
	return request, nil
}

// Call は DNS ゾーンを更新します。
func (UpdateInput) Call(ctx context.Context, api API, request *dns.UpdateRequest) (any, error) {
	return api.UpdateWithContext(ctx, request)
}

// DeleteInput は delete の入力です。
type DeleteInput struct {
	core.PlainRequestFlag
	ID             *int64 `name:"id" help:"必須: 削除する DNS ゾーン ID。"`
	FailIfNotFound *bool  `name:"fail-if-not-found" help:"対象が存在しない場合にエラーにします。"`
}

// Request は削除対象を組み立てます。
func (in DeleteInput) Request() (*dns.DeleteRequest, error) {
	request := &dns.DeleteRequest{}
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

// Call は DNS ゾーンを削除します。結果は出力しません。
func (DeleteInput) Call(ctx context.Context, api API, request *dns.DeleteRequest) (any, error) {
	return nil, api.DeleteWithContext(ctx, request)
}
