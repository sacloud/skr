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

package proxylbapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/proxylb"
	"github.com/sacloud/skr/internal/core"
)

// API はエンハンスドロードバランサの操作を公開するサービスのインターフェースです。
type API interface {
	FindWithContext(context.Context, *proxylb.FindRequest) ([]*iaas.ProxyLB, error)
	ReadWithContext(context.Context, *proxylb.ReadRequest) (*iaas.ProxyLB, error)
	CreateWithContext(context.Context, *proxylb.CreateRequest) (*iaas.ProxyLB, error)
	UpdateWithContext(context.Context, *proxylb.UpdateRequest) (*iaas.ProxyLB, error)
	DeleteWithContext(context.Context, *proxylb.DeleteRequest) error
	GetCertificatesWithContext(context.Context, *proxylb.GetCertificatesRequest) (*iaas.ProxyLBCertificates, error)
	SetCertificatesWithContext(context.Context, *proxylb.SetCertificatesRequest) error
	DeleteCertificatesWithContext(context.Context, *proxylb.DeleteCertificatesRequest) error
	RenewLetsEncryptCertWithContext(context.Context, *proxylb.RenewLetsEncryptCertRequest) error
	HealthStatusWithContext(context.Context, *proxylb.HealthStatusRequest) (*iaas.ProxyLBHealth, error)
	MonitorConnectionWithContext(context.Context, *proxylb.MonitorConnectionRequest) ([]*iaas.MonitorConnectionValue, error)
}

// APIFactory は API を構築する関数です。
type APIFactory func() (API, error)

// Commands は proxylb-api のコマンドです。各コマンドは、入力の型 (FindInput など) を
// core.Command に渡して定義します。入力の型が、リクエストの組み立てと API の呼び出しを実装します。
type Commands struct {
	Find                 core.Command[API, *proxylb.FindRequest, FindInput]                                 `cmd:"" help:"エンハンスドロードバランサを検索します。例: skr proxylb-api find --name example"`
	Read                 core.Command[API, *proxylb.ReadRequest, ReadInput]                                 `cmd:"" help:"指定した ID のエンハンスドロードバランサを読み取ります。例: skr proxylb-api read --id 123456789012"`
	Create               core.Command[API, *proxylb.CreateRequest, CreateInput]                             `cmd:"" help:"エンハンスドロードバランサを作成します。リッスンポートは --bind-port、配下サーバーは --server を繰り返して指定します。複雑な設定には --request JSON を使います。Rules など、専用フラグのない API フィールドも --request JSON で指定します。"`
	Update               core.Command[API, *proxylb.UpdateRequest, UpdateInput]                             `cmd:"" help:"エンハンスドロードバランサの指定項目を更新します。省略した設定は変更しません。ヘルスチェックのフラグを指定するとヘルスチェック設定全体を置き換えるため、保持したいヘルスチェック項目も再指定してください。リッスンポートや配下サーバーを指定すると一覧全体を置き換えます。"`
	Delete               core.Command[API, *proxylb.DeleteRequest, DeleteInput]                             `cmd:"" help:"指定した ID のエンハンスドロードバランサを削除します。"`
	GetCertificates      core.Command[API, *proxylb.GetCertificatesRequest, GetCertificatesInput]           `cmd:"" help:"エンハンスドロードバランサに登録された証明書を取得します。"`
	SetCertificates      core.Command[API, *proxylb.SetCertificatesRequest, SetCertificatesInput]           `cmd:"" help:"エンハンスドロードバランサの証明書を置き換えます。秘密鍵を含むため証明書は保護したファイルまたは標準入力から渡してください。API は証明書一式を置き換えるため、追加証明書だけの差し替えでも主証明書の再指定が必要です。"`
	DeleteCertificates   core.Command[API, *proxylb.DeleteCertificatesRequest, DeleteCertificatesInput]     `cmd:"" help:"エンハンスドロードバランサから証明書を削除します。"`
	RenewLetsEncryptCert core.Command[API, *proxylb.RenewLetsEncryptCertRequest, RenewLetsEncryptCertInput] `cmd:"" help:"Let's Encrypt 設定の証明書を更新します。Let's Encrypt による自動更新には --lets-encrypt-enabled での設定が必要です。"`
	HealthStatus         core.Command[API, *proxylb.HealthStatusRequest, HealthStatusInput]                 `cmd:"" help:"エンハンスドロードバランサの配下サーバーの稼働状態を取得します。"`
	MonitorConnection    core.Command[API, *proxylb.MonitorConnectionRequest, MonitorConnectionInput]       `cmd:"" help:"エンハンスドロードバランサの接続数モニタリングを取得します。"`
}

// NewCommands は各コマンドに Runtime と APIFactory を設定します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	core.Bind(&commands.Find, runtime, factory)
	core.Bind(&commands.Read, runtime, factory)
	core.Bind(&commands.Create, runtime, factory)
	core.Bind(&commands.Update, runtime, factory)
	core.Bind(&commands.Delete, runtime, factory)
	core.Bind(&commands.GetCertificates, runtime, factory)
	core.Bind(&commands.SetCertificates, runtime, factory)
	core.Bind(&commands.DeleteCertificates, runtime, factory)
	core.Bind(&commands.RenewLetsEncryptCert, runtime, factory)
	core.Bind(&commands.HealthStatus, runtime, factory)
	core.Bind(&commands.MonitorConnection, runtime, factory)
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
func (in FindInput) Request() (*proxylb.FindRequest, error) {
	request := &proxylb.FindRequest{}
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

// Call はエンハンスドロードバランサを検索します。
func (FindInput) Call(ctx context.Context, api API, request *proxylb.FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}

// ReadInput は read の入力です。
type ReadInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
}

// Request は読み取り対象を組み立てます。
func (in ReadInput) Request() (*proxylb.ReadRequest, error) {
	request := &proxylb.ReadRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call はエンハンスドロードバランサを読み取ります。
func (ReadInput) Call(ctx context.Context, api API, request *proxylb.ReadRequest) (any, error) {
	return api.ReadWithContext(ctx, request)
}

// CreateInput は create の入力です。
// OriginGuard.Token など秘密情報を受け取れるため、--request はファイルまたは標準入力に限ります。
type CreateInput struct {
	core.ProtectedRequestFlag
	Name                       *string   `name:"name" help:"必須: エンハンスドロードバランサ名。"`
	Description                *string   `name:"description" help:"任意: エンハンスドロードバランサの説明。"`
	Tags                       *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                     *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	Plan                       *int      `name:"plan" help:"必須: プラン (CPS)。100, 500, 1000, 5000, 10000, 50000, 100000, 400000 のいずれかです。"`
	Region                     *string   `name:"region" help:"任意: 設置先リージョン (tk1, is1, anycast)。"`
	UseVIPFailover             *bool     `name:"use-vip-failover" help:"任意: VIP フェイルオーバーを有効にします。"`
	HealthCheckProtocol        *string   `name:"health-check-protocol" help:"必須: 監視プロトコル (http, tcp)。ヘルスチェックのフラグを指定するとヘルスチェック設定全体を構成します。"`
	HealthCheckDelayLoop       *int      `name:"health-check-delay-loop" help:"必須: 監視間隔 (秒)。"`
	HealthCheckHost            *string   `name:"health-check-host" help:"任意: 監視の Host ヘッダー (http のみ)。"`
	HealthCheckPath            *string   `name:"health-check-path" help:"必須 (http のみ): 監視パス。"`
	SorryServerIP              *string   `name:"sorry-server-ip" help:"任意: 全配下サーバーがダウンした場合の誘導先 IP アドレス。"`
	SorryServerPort            *int      `name:"sorry-server-port" help:"任意: 誘導先ポート。ソーリーサーバーのフラグを指定した場合は必須です。"`
	BindPorts                  []string  `name:"bind-port" sep:"none" help:"任意: リッスンポートを追加します。形式: proxy-mode=http|https|tcp,port=ポート番号[,redirect-to-https=true|false][,support-http2=true|false][,ssl-policy=ポリシー名]。redirect-to-https は http のみ、support-http2 と ssl-policy は https のみ指定できます。AddResponseHeader は JSON で指定します。繰り返し指定できます。"`
	Servers                    []string  `name:"server" sep:"none" help:"任意: 配下サーバーを追加します。形式: ip-address=IP,port=ポート番号[,server-group=グループ名][,enabled=true|false][,proxy-ssl=true|false]。enabled を省略すると無効で登録されます。繰り返し指定できます。"`
	LetsEncryptEnabled         *bool     `name:"lets-encrypt-enabled" help:"任意: Let's Encrypt による証明書の自動更新を有効にします。"`
	LetsEncryptCommonName      *string   `name:"lets-encrypt-common-name" help:"任意: Let's Encrypt で取得する証明書の共通名 (FQDN)。Let's Encrypt のフラグを指定した場合は必須です。"`
	LetsEncryptSubjectAltNames *[]string `name:"lets-encrypt-subject-alt-names" sep:"," help:"任意: 証明書の SAN。カンマ区切りで指定します。"`
	StickySession              *bool     `name:"sticky-session" help:"任意: セッション維持 (Sticky session) を有効にします。方式は cookie になります。"`
	Gzip                       *bool     `name:"gzip" help:"任意: レスポンスの Gzip 圧縮を有効にします。"`
	BackendHTTPKeepAlive       *string   `name:"backend-http-keep-alive" help:"任意: 実サーバーとの HTTP 持続接続 (safe, aggressive)。"`
	ProxyProtocol              *bool     `name:"proxy-protocol" help:"任意: Proxy Protocol v2 を有効にします。"`
	SyslogServer               *string   `name:"syslog-server" help:"任意: ログの送信先 syslog サーバー。"`
	SyslogPort                 *int      `name:"syslog-port" help:"任意: syslog のポート番号。syslog のフラグを指定した場合は必須です。"`
	TimeoutInactiveSec         *int      `name:"timeout-inactive-sec" help:"任意: アイドル接続のタイムアウト (秒)。未指定時は 10 が設定されます。"`
	MonitoringSuiteLogEnabled  *bool     `name:"monitoring-suite-log-enabled" help:"任意: モニタリングスイートへのログ連携を有効にします。"`
	StrictRule                 *bool     `name:"strict-rule" help:"任意: Strict ルールを有効にします。有効にすると振り分けルールを指定した順序で適用します。"`
}

func (in CreateInput) hasFlags() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.Plan != nil || in.Region != nil || in.UseVIPFailover != nil ||
		in.HealthCheckProtocol != nil || in.HealthCheckDelayLoop != nil || in.HealthCheckHost != nil || in.HealthCheckPath != nil ||
		in.SorryServerIP != nil || in.SorryServerPort != nil || in.BindPorts != nil || in.Servers != nil ||
		in.LetsEncryptEnabled != nil || in.LetsEncryptCommonName != nil || in.LetsEncryptSubjectAltNames != nil ||
		in.StickySession != nil || in.Gzip != nil || in.BackendHTTPKeepAlive != nil || in.ProxyProtocol != nil ||
		in.SyslogServer != nil || in.SyslogPort != nil || in.TimeoutInactiveSec != nil ||
		in.MonitoringSuiteLogEnabled != nil || in.StrictRule != nil
}

// Request は作成リクエストを組み立てます。
func (in CreateInput) Request() (*proxylb.CreateRequest, error) {
	request := &proxylb.CreateRequest{}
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
	if in.Plan == nil {
		return nil, fmt.Errorf("--plan または --request が必要です")
	}
	request, err = createRequestFromFlags(&in)
	if err != nil {
		return nil, err
	}
	return request, finalizeCreateRequest(request, true)
}

// Call はエンハンスドロードバランサを作成します。
func (CreateInput) Call(ctx context.Context, api API, request *proxylb.CreateRequest) (any, error) {
	return api.CreateWithContext(ctx, request)
}

// UpdateInput は update の入力です。
// OriginGuard.Token など秘密情報を受け取れるため、--request はファイルまたは標準入力に限ります。
type UpdateInput struct {
	core.ProtectedRequestFlag
	ID                         *int64    `name:"id" help:"必須: 更新するエンハンスドロードバランサ ID。"`
	Name                       *string   `name:"name" help:"任意: エンハンスドロードバランサ名。"`
	Description                *string   `name:"description" help:"任意: エンハンスドロードバランサの説明。空文字列を指定すると説明を空にします。"`
	Tags                       *[]string `name:"tags" sep:"," help:"任意: API の Tags 配列。カンマ区切りで指定します。"`
	IconID                     *int64    `name:"icon-id" help:"任意: アイコン ID。"`
	Plan                       *int      `name:"plan" help:"任意: プラン (CPS)。変更するとプラン変更 API が呼ばれます。100, 500, 1000, 5000, 10000, 50000, 100000, 400000 のいずれかです。"`
	HealthCheckProtocol        *string   `name:"health-check-protocol" help:"任意: 監視プロトコル (http, tcp)。ヘルスチェックのフラグを指定するとヘルスチェック設定全体を置き換えます。未指定時は既存の設定が引き継がれます。"`
	HealthCheckDelayLoop       *int      `name:"health-check-delay-loop" help:"必須: 監視間隔 (秒)。ヘルスチェックのフラグを指定した場合は必須です。"`
	HealthCheckHost            *string   `name:"health-check-host" help:"任意: 監視の Host ヘッダー (http のみ)。"`
	HealthCheckPath            *string   `name:"health-check-path" help:"必須 (http のみ): 監視パス。"`
	SorryServerIP              *string   `name:"sorry-server-ip" help:"任意: 全配下サーバーがダウンした場合の誘導先 IP アドレス。"`
	SorryServerPort            *int      `name:"sorry-server-port" help:"任意: 誘導先ポート。ソーリーサーバーのフラグを指定した場合は必須です。"`
	BindPorts                  []string  `name:"bind-port" sep:"none" help:"任意: リッスンポート一覧全体を置き換えます。形式: proxy-mode=http|https|tcp,port=ポート番号[,redirect-to-https=true|false][,support-http2=true|false][,ssl-policy=ポリシー名]。redirect-to-https は http のみ、support-http2 と ssl-policy は https のみ指定できます。AddResponseHeader は JSON で指定します。繰り返し指定できます。"`
	Servers                    []string  `name:"server" sep:"none" help:"任意: 配下サーバー一覧全体を置き換えます。形式: ip-address=IP,port=ポート番号[,server-group=グループ名][,enabled=true|false][,proxy-ssl=true|false]。繰り返し指定できます。"`
	LetsEncryptEnabled         *bool     `name:"lets-encrypt-enabled" help:"任意: Let's Encrypt による証明書の自動更新の有効／無効。Let's Encrypt のフラグを指定すると Let's Encrypt 設定全体を置き換えます。"`
	LetsEncryptCommonName      *string   `name:"lets-encrypt-common-name" help:"任意: Let's Encrypt で取得する証明書の共通名 (FQDN)。Let's Encrypt のフラグを指定した場合は必須です。"`
	LetsEncryptSubjectAltNames *[]string `name:"lets-encrypt-subject-alt-names" sep:"," help:"任意: 証明書の SAN。カンマ区切りで指定します。"`
	StickySession              *bool     `name:"sticky-session" help:"任意: セッション維持 (Sticky session) の有効／無効。方式は cookie になります。"`
	Gzip                       *bool     `name:"gzip" help:"任意: レスポンスの Gzip 圧縮の有効／無効。"`
	BackendHTTPKeepAlive       *string   `name:"backend-http-keep-alive" help:"任意: 実サーバーとの HTTP 持続接続 (safe, aggressive)。"`
	ProxyProtocol              *bool     `name:"proxy-protocol" help:"任意: Proxy Protocol v2 の有効／無効。"`
	SyslogServer               *string   `name:"syslog-server" help:"任意: ログの送信先 syslog サーバー。"`
	SyslogPort                 *int      `name:"syslog-port" help:"任意: syslog のポート番号。syslog のフラグを指定した場合は必須です。"`
	TimeoutInactiveSec         *int      `name:"timeout-inactive-sec" help:"任意: アイドル接続のタイムアウト (秒)。未指定時は既存の値が引き継がれます。"`
	MonitoringSuiteLogEnabled  *bool     `name:"monitoring-suite-log-enabled" help:"任意: モニタリングスイートへのログ連携の有効／無効。"`
	StrictRule                 *bool     `name:"strict-rule" help:"任意: Strict ルールの有効／無効。有効にすると振り分けルールを指定した順序で適用します。"`
}

func (in UpdateInput) hasUpdateFields() bool {
	return in.Name != nil || in.Description != nil || in.Tags != nil || in.IconID != nil ||
		in.Plan != nil ||
		in.HealthCheckProtocol != nil || in.HealthCheckDelayLoop != nil || in.HealthCheckHost != nil || in.HealthCheckPath != nil ||
		in.SorryServerIP != nil || in.SorryServerPort != nil || in.BindPorts != nil || in.Servers != nil ||
		in.LetsEncryptEnabled != nil || in.LetsEncryptCommonName != nil || in.LetsEncryptSubjectAltNames != nil ||
		in.StickySession != nil || in.Gzip != nil || in.BackendHTTPKeepAlive != nil || in.ProxyProtocol != nil ||
		in.SyslogServer != nil || in.SyslogPort != nil || in.TimeoutInactiveSec != nil ||
		in.MonitoringSuiteLogEnabled != nil || in.StrictRule != nil
}

// Request は更新リクエストを組み立てます。
// 未指定の項目は nil のままにし、SDK が現在値を引き継ぎます。
func (in UpdateInput) Request() (*proxylb.UpdateRequest, error) {
	request := &proxylb.UpdateRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil || in.hasUpdateFields()); decoded || err != nil {
		if err != nil {
			return nil, err
		}
		return request, finalizeUpdateRequest(request, false)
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
	return request, finalizeUpdateRequest(request, true)
}

// Call はエンハンスドロードバランサを更新します。
func (UpdateInput) Call(ctx context.Context, api API, request *proxylb.UpdateRequest) (any, error) {
	return api.UpdateWithContext(ctx, request)
}

// DeleteInput は delete の入力です。
type DeleteInput struct {
	core.PlainRequestFlag
	ID             *int64 `name:"id" help:"必須: 削除するエンハンスドロードバランサ ID。"`
	FailIfNotFound *bool  `name:"fail-if-not-found" help:"対象が存在しない場合にエラーにします。"`
}

// Request は削除対象を組み立てます。
func (in DeleteInput) Request() (*proxylb.DeleteRequest, error) {
	request := &proxylb.DeleteRequest{}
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

// Call はエンハンスドロードバランサを削除します。削除は出力を持ちません。
func (DeleteInput) Call(ctx context.Context, api API, request *proxylb.DeleteRequest) (any, error) {
	return nil, api.DeleteWithContext(ctx, request)
}

// GetCertificatesInput は get-certificates の入力です。
type GetCertificatesInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
}

// Request は証明書の取得対象を組み立てます。
func (in GetCertificatesInput) Request() (*proxylb.GetCertificatesRequest, error) {
	request := &proxylb.GetCertificatesRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は登録された証明書を取得します。
func (GetCertificatesInput) Call(ctx context.Context, api API, request *proxylb.GetCertificatesRequest) (any, error) {
	return api.GetCertificatesWithContext(ctx, request)
}

// SetCertificatesInput は set-certificates の入力です。
// 秘密鍵を含むため、--request と証明書の個別フラグはファイルまたは標準入力だけを受け付けます。
type SetCertificatesInput struct {
	core.ProtectedRequestFlag
	ID                  *int64  `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
	PrimaryCert         *string `name:"primary-cert" help:"主証明書 (サーバー証明書) の PEM。--primary-key と併せて必須です。@path または -（標準入力）で指定します。-（標準入力）はこのコマンドの1項目にだけ指定できます。"`
	PrimaryIntermediate *string `name:"primary-intermediate" help:"主証明書の中間証明書の PEM。@path または -（標準入力）で指定します。-（標準入力）はこのコマンドの1項目にだけ指定できます。"`
	PrimaryKey          *string `name:"primary-key" help:"主証明書の秘密鍵の PEM。--primary-cert と併せて必須です。@path または -（標準入力）で指定します。-（標準入力）はこのコマンドの1項目にだけ指定できます。"`
	AdditionalCerts     *string `name:"additional-certs" help:"追加証明書の JSON 配列。各要素は ServerCertificate、IntermediateCertificate、PrivateKey を持ちます。@path または -（標準入力）で指定します。-（標準入力）はこのコマンドの1項目にだけ指定できます。秘密鍵を含むため直接指定は受け付けません。"`
}

func (in SetCertificatesInput) hasFlags() bool {
	return in.PrimaryCert != nil || in.PrimaryIntermediate != nil || in.PrimaryKey != nil || in.AdditionalCerts != nil
}

// Request は証明書の置き換えリクエストを組み立てます。
func (in SetCertificatesInput) Request() (*proxylb.SetCertificatesRequest, error) {
	request := &proxylb.SetCertificatesRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil || in.hasFlags()); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	return setCertificatesRequestFromFlags(&in)
}

// Call は証明書を置き換えます。出力はありません。
func (SetCertificatesInput) Call(ctx context.Context, api API, request *proxylb.SetCertificatesRequest) (any, error) {
	return nil, api.SetCertificatesWithContext(ctx, request)
}

// DeleteCertificatesInput は delete-certificates の入力です。
type DeleteCertificatesInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
}

// Request は証明書の削除対象を組み立てます。
func (in DeleteCertificatesInput) Request() (*proxylb.DeleteCertificatesRequest, error) {
	request := &proxylb.DeleteCertificatesRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は登録された証明書を削除します。出力はありません。
func (DeleteCertificatesInput) Call(ctx context.Context, api API, request *proxylb.DeleteCertificatesRequest) (any, error) {
	return nil, api.DeleteCertificatesWithContext(ctx, request)
}

// RenewLetsEncryptCertInput は renew-lets-encrypt-cert の入力です。
type RenewLetsEncryptCertInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
}

// Request は証明書の更新対象を組み立てます。
func (in RenewLetsEncryptCertInput) Request() (*proxylb.RenewLetsEncryptCertRequest, error) {
	request := &proxylb.RenewLetsEncryptCertRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は Let's Encrypt の証明書を更新します。出力はありません。
func (RenewLetsEncryptCertInput) Call(ctx context.Context, api API, request *proxylb.RenewLetsEncryptCertRequest) (any, error) {
	return nil, api.RenewLetsEncryptCertWithContext(ctx, request)
}

// HealthStatusInput は health-status の入力です。
type HealthStatusInput struct {
	core.PlainRequestFlag
	ID *int64 `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
}

// Request は稼働状態の取得対象を組み立てます。
func (in HealthStatusInput) Request() (*proxylb.HealthStatusRequest, error) {
	request := &proxylb.HealthStatusRequest{}
	if decoded, err := in.DecodeRequest(request, in.ID != nil); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	return request, nil
}

// Call は配下サーバーの稼働状態を取得します。
func (HealthStatusInput) Call(ctx context.Context, api API, request *proxylb.HealthStatusRequest) (any, error) {
	return api.HealthStatusWithContext(ctx, request)
}

// MonitorConnectionInput は monitor-connection の入力です。
type MonitorConnectionInput struct {
	core.PlainRequestFlag
	ID    *int64  `name:"id" help:"必須: エンハンスドロードバランサ ID。"`
	Start *string `name:"start" help:"任意: 取得開始時刻 (RFC3339 形式)。未指定時は end の1時間前です。"`
	End   *string `name:"end" help:"任意: 取得終了時刻 (RFC3339 形式)。未指定時は現在時刻です。"`
}

// Request は接続数モニタリングの取得条件を組み立てます。
func (in MonitorConnectionInput) Request() (*proxylb.MonitorConnectionRequest, error) {
	request := &proxylb.MonitorConnectionRequest{}
	flagsSet := in.ID != nil || in.Start != nil || in.End != nil
	if decoded, err := in.DecodeRequest(request, flagsSet); decoded || err != nil {
		return request, err
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id または --request が必要です")
	}
	request.ID = types.ID(*in.ID)
	if err := buildMonitorConnectionCondition(&in, request); err != nil {
		return nil, err
	}
	return request, nil
}

// Call は接続数モニタリングの値を取得します。
func (MonitorConnectionInput) Call(ctx context.Context, api API, request *proxylb.MonitorConnectionRequest) (any, error) {
	return api.MonitorConnectionWithContext(ctx, request)
}
