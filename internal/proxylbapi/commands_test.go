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
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/proxylb"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// 入力の型はフラグの値を持つだけの構造体なので、kong を使わずに値を設定して確認します。
// フラグからのリクエストの組み立ては input_test.go で確認します。

func inlineRequest(json string) core.PlainRequestFlag {
	return core.PlainRequestFlag{Request: &json}
}

// protectedRequestFile は JSON をファイルに書き出し、--request @path の形で返します。
func protectedRequestFile(t *testing.T, json string) core.ProtectedRequestFlag {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(json), 0o600))
	return core.ProtectedRequestFlag{Request: new("@" + path)}
}

// fakeAPI は API の全操作を記録する単純な実装です。
type fakeAPI struct {
	calls []string
	err   error
}

func (f *fakeAPI) record(name string) error {
	f.calls = append(f.calls, name)
	return f.err
}

func (f *fakeAPI) FindWithContext(context.Context, *proxylb.FindRequest) ([]*iaas.ProxyLB, error) {
	return nil, f.record("find")
}

func (f *fakeAPI) ReadWithContext(context.Context, *proxylb.ReadRequest) (*iaas.ProxyLB, error) {
	return &iaas.ProxyLB{ID: 1}, f.record("read")
}

func (f *fakeAPI) CreateWithContext(context.Context, *proxylb.CreateRequest) (*iaas.ProxyLB, error) {
	return &iaas.ProxyLB{ID: 1}, f.record("create")
}

func (f *fakeAPI) UpdateWithContext(context.Context, *proxylb.UpdateRequest) (*iaas.ProxyLB, error) {
	return &iaas.ProxyLB{ID: 1}, f.record("update")
}

func (f *fakeAPI) DeleteWithContext(context.Context, *proxylb.DeleteRequest) error {
	return f.record("delete")
}

func (f *fakeAPI) GetCertificatesWithContext(context.Context, *proxylb.GetCertificatesRequest) (*iaas.ProxyLBCertificates, error) {
	return &iaas.ProxyLBCertificates{}, f.record("get-certificates")
}

func (f *fakeAPI) SetCertificatesWithContext(context.Context, *proxylb.SetCertificatesRequest) error {
	return f.record("set-certificates")
}

func (f *fakeAPI) DeleteCertificatesWithContext(context.Context, *proxylb.DeleteCertificatesRequest) error {
	return f.record("delete-certificates")
}

func (f *fakeAPI) RenewLetsEncryptCertWithContext(context.Context, *proxylb.RenewLetsEncryptCertRequest) error {
	return f.record("renew-lets-encrypt-cert")
}

func (f *fakeAPI) HealthStatusWithContext(context.Context, *proxylb.HealthStatusRequest) (*iaas.ProxyLBHealth, error) {
	return &iaas.ProxyLBHealth{}, f.record("health-status")
}

func (f *fakeAPI) MonitorConnectionWithContext(context.Context, *proxylb.MonitorConnectionRequest) ([]*iaas.MonitorConnectionValue, error) {
	return nil, f.record("monitor-connection")
}

func TestFindInputRequest(t *testing.T) {
	request, err := FindInput{Name: new("example"), Tags: &[]string{"a", "b"}, Count: new(10), From: new(20)}.Request()
	require.NoError(t, err)
	// --name は分割せず 1 要素の Names にします
	require.Equal(t, &proxylb.FindRequest{Names: []string{"example"}, Tags: []string{"a", "b"}, Count: 10, From: 20}, request)

	// 検索条件はすべて任意で、指定なしは全件検索になります
	request, err = FindInput{}.Request()
	require.NoError(t, err)
	require.Equal(t, &proxylb.FindRequest{}, request)

	_, err = FindInput{PlainRequestFlag: inlineRequest(`{"Names":["x"]}`), Name: new("x")}.Request()
	require.ErrorContains(t, err, "併用できません")
}

func TestIDOnlyInputsRequest(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		request, err := ReadInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = ReadInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = ReadInput{PlainRequestFlag: inlineRequest(`{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("get-certificates", func(t *testing.T) {
		request, err := GetCertificatesInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = GetCertificatesInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("delete-certificates", func(t *testing.T) {
		request, err := DeleteCertificatesInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = DeleteCertificatesInput{PlainRequestFlag: inlineRequest(`{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("renew-lets-encrypt-cert", func(t *testing.T) {
		request, err := RenewLetsEncryptCertInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = RenewLetsEncryptCertInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("health-status", func(t *testing.T) {
		request, err := HealthStatusInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = HealthStatusInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("delete", func(t *testing.T) {
		request, err := DeleteInput{ID: new(int64(123)), FailIfNotFound: new(true)}.Request()
		require.NoError(t, err)
		require.Equal(t, &proxylb.DeleteRequest{ID: types.ID(123), FailIfNotFound: true}, request)
		_, err = DeleteInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = DeleteInput{PlainRequestFlag: inlineRequest(`{"ID":123}`), FailIfNotFound: new(true)}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("monitor-connection", func(t *testing.T) {
		request, err := MonitorConnectionInput{ID: new(int64(123)), Start: new("2026-01-01T00:00:00Z"), End: new("2026-01-01T01:00:00Z")}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		require.Equal(t, "2026-01-01T00:00:00Z", request.Start.UTC().Format("2006-01-02T15:04:05Z"))
		require.Equal(t, "2026-01-01T01:00:00Z", request.End.UTC().Format("2006-01-02T15:04:05Z"))
		_, err = MonitorConnectionInput{Start: new("2026-01-01T00:00:00Z")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = MonitorConnectionInput{ID: new(int64(123)), Start: new("invalid")}.Request()
		require.ErrorContains(t, err, "RFC3339")
		_, err = MonitorConnectionInput{PlainRequestFlag: inlineRequest(`{"ID":123}`), Start: new("2026-01-01T00:00:00Z")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

// create、update、set-certificates の JSON は秘密情報を受け取れるため、直接指定を拒否し、
// ファイルまたは標準入力に限ります。
func TestSecretCapableInputsRejectInlineRequest(t *testing.T) {
	inline := core.ProtectedRequestFlag{Request: new(`{"Name":"json-proxylb","OriginGuard":{"Token":"guard-secret"}}`)}
	for name, request := range map[string]func() error{
		"create": func() error { _, err := CreateInput{ProtectedRequestFlag: inline}.Request(); return err },
		"update": func() error { _, err := UpdateInput{ProtectedRequestFlag: inline}.Request(); return err },
		"set-certificates": func() error {
			_, err := SetCertificatesInput{ProtectedRequestFlag: inline, ID: new(int64(123))}.Request()
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := request()
			require.ErrorContains(t, err, "@path (ファイル) または - (標準入力)")
			// エラーには指定した値を含めません
			require.NotContains(t, err.Error(), "guard-secret")
			require.NotContains(t, err.Error(), "json-proxylb")
		})
	}
}

func TestCreateInputRequest(t *testing.T) {
	t.Run("flags apply the timeout default", func(t *testing.T) {
		request, err := CreateInput{
			Name: new("example"), Plan: new(100),
			HealthCheckProtocol: new("tcp"), HealthCheckDelayLoop: new(10),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, "example", request.Name)
		require.Equal(t, types.EProxyLBPlan(100), request.Plan)
		require.Equal(t, &iaas.ProxyLBTimeout{InactiveSec: 10}, request.Timeout)
	})

	t.Run("required flags", func(t *testing.T) {
		_, err := CreateInput{Plan: new(100), HealthCheckProtocol: new("tcp"), HealthCheckDelayLoop: new(10)}.Request()
		require.ErrorContains(t, err, "--name または --request が必要です")
		_, err = CreateInput{Name: new("example"), HealthCheckProtocol: new("tcp"), HealthCheckDelayLoop: new(10)}.Request()
		require.ErrorContains(t, err, "--plan または --request が必要です")
	})

	t.Run("file request", func(t *testing.T) {
		request, err := CreateInput{ProtectedRequestFlag: protectedRequestFile(t,
			`{"Name":"json-proxylb","Plan":100,"Region":"tk1","HealthCheck":{"Protocol":"http","DelayLoop":10,"Path":"/"},"BindPorts":[{"ProxyMode":"http","Port":80}]}`)}.Request()
		require.NoError(t, err)
		require.Equal(t, "json-proxylb", request.Name)
		require.Equal(t, types.EProxyLBPlan(100), request.Plan)
		require.Len(t, request.BindPorts, 1)
		// 未指定のタイムアウトは既定値が設定される
		require.Equal(t, &iaas.ProxyLBTimeout{InactiveSec: 10}, request.Timeout)
	})

	t.Run("request with flags", func(t *testing.T) {
		_, err := CreateInput{ProtectedRequestFlag: protectedRequestFile(t, `{"Name":"x"}`), Name: new("x")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})

	t.Run("unknown field in request", func(t *testing.T) {
		_, err := CreateInput{ProtectedRequestFlag: protectedRequestFile(t, `{"Name":"x","NoSuchField":1}`)}.Request()
		require.ErrorContains(t, err, "NoSuchField")
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("omitted fields stay nil", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Description: new("")}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		require.NotNil(t, request.Description)
		require.Empty(t, *request.Description)
		require.Nil(t, request.Name)
		require.Nil(t, request.Timeout, "Update inherits the current timeout instead of the create default")
	})

	t.Run("required", func(t *testing.T) {
		_, err := UpdateInput{Name: new("renamed")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = UpdateInput{ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "更新するフラグが必要です")
		_, err = UpdateInput{ID: new(int64(123)), HealthCheckProtocol: new("tcp")}.Request()
		require.ErrorContains(t, err, "--health-check-delay-loop")
	})

	t.Run("file request", func(t *testing.T) {
		request, err := UpdateInput{ProtectedRequestFlag: protectedRequestFile(t,
			`{"ID":123,"Description":"json-updated","HealthCheck":{"Protocol":"tcp","DelayLoop":20},"Rules":[]}`)}.Request()
		require.NoError(t, err)
		require.EqualValues(t, 123, request.ID)
		require.NotNil(t, request.Description)
		require.Equal(t, "json-updated", *request.Description)
		require.NotNil(t, request.Rules)
		require.Nil(t, request.Timeout)
	})

	t.Run("request with ID", func(t *testing.T) {
		_, err := UpdateInput{ProtectedRequestFlag: protectedRequestFile(t, `{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestSetCertificatesInputRequest(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(certPath, []byte("cert"), 0o600))
	require.NoError(t, os.WriteFile(keyPath, []byte("key"), 0o600))

	request, err := SetCertificatesInput{ID: new(int64(123)), PrimaryCert: new("@" + certPath), PrimaryKey: new("@" + keyPath)}.Request()
	require.NoError(t, err)
	require.Equal(t, types.ID(123), request.ID)
	require.Equal(t, "cert", request.PrimaryCerts.ServerCertificate)
	require.Equal(t, "key", request.PrimaryCerts.PrivateKey)

	_, err = SetCertificatesInput{PrimaryCert: new("@" + certPath), PrimaryKey: new("@" + keyPath)}.Request()
	require.ErrorContains(t, err, "--id または --request が必要です")
	_, err = SetCertificatesInput{ID: new(int64(123)), PrimaryCert: new("inline-cert"), PrimaryKey: new("@" + keyPath)}.Request()
	require.ErrorContains(t, err, "--primary-cert には @path または - (標準入力) を指定してください")
	_, err = SetCertificatesInput{ID: new(int64(123)), PrimaryCert: new("@" + certPath)}.Request()
	require.ErrorContains(t, err, "--primary-cert と --primary-key が必要です")

	// --request と証明書の個別フラグ、--id は併用できません
	_, err = SetCertificatesInput{ProtectedRequestFlag: protectedRequestFile(t, `{"PrimaryCerts":{}}`), PrimaryCert: new("@" + certPath)}.Request()
	require.ErrorContains(t, err, "併用できません")
	_, err = SetCertificatesInput{ProtectedRequestFlag: protectedRequestFile(t, `{"PrimaryCerts":{}}`), ID: new(int64(123))}.Request()
	require.ErrorContains(t, err, "併用できません")
}

// 出力を持たない操作は nil を返し、API を呼び出したことを確認します。
// 出力を持つ操作は API の応答を返します。
func TestCallInvokesAPI(t *testing.T) {
	ctx := context.Background()
	api := &fakeAPI{}

	result, err := DeleteInput{}.Call(ctx, api, &proxylb.DeleteRequest{ID: 1})
	require.NoError(t, err)
	require.Nil(t, result)

	result, err = SetCertificatesInput{}.Call(ctx, api, &proxylb.SetCertificatesRequest{ID: 1})
	require.NoError(t, err)
	require.Nil(t, result)

	result, err = DeleteCertificatesInput{}.Call(ctx, api, &proxylb.DeleteCertificatesRequest{ID: 1})
	require.NoError(t, err)
	require.Nil(t, result)

	result, err = RenewLetsEncryptCertInput{}.Call(ctx, api, &proxylb.RenewLetsEncryptCertRequest{ID: 1})
	require.NoError(t, err)
	require.Nil(t, result)

	result, err = ReadInput{}.Call(ctx, api, &proxylb.ReadRequest{ID: 1})
	require.NoError(t, err)
	require.NotNil(t, result)

	require.Equal(t, []string{"delete", "set-certificates", "delete-certificates", "renew-lets-encrypt-cert", "read"}, api.calls)

	api.err = errors.New("api failure")
	_, err = HealthStatusInput{}.Call(ctx, api, &proxylb.HealthStatusRequest{ID: 1})
	require.ErrorIs(t, err, api.err)
}

// update のフラグは、指定した項目をそれぞれ API のフィールドへ設定します。
func TestUpdateInputRequestSetsEveryField(t *testing.T) {
	request, err := UpdateInput{
		ID:                         new(int64(123)),
		Name:                       new("renamed"),
		Tags:                       &[]string{"web"},
		IconID:                     new(int64(9)),
		Plan:                       new(500),
		SorryServerIP:              new("192.0.2.99"),
		SorryServerPort:            new(80),
		BindPorts:                  []string{"proxy-mode=http,port=80"},
		Servers:                    []string{"ip-address=192.0.2.10,port=8080"},
		LetsEncryptEnabled:         new(true),
		LetsEncryptCommonName:      new("example.com"),
		LetsEncryptSubjectAltNames: &[]string{"www.example.com"},
		StickySession:              new(true),
		Gzip:                       new(true),
		BackendHTTPKeepAlive:       new("safe"),
		ProxyProtocol:              new(true),
		SyslogServer:               new("192.0.2.50"),
		SyslogPort:                 new(514),
		TimeoutInactiveSec:         new(30),
		MonitoringSuiteLogEnabled:  new(true),
		StrictRule:                 new(true),
	}.Request()
	require.NoError(t, err)
	require.Equal(t, "renamed", *request.Name)
	require.Equal(t, types.Tags{"web"}, *request.Tags)
	require.Equal(t, types.ID(9), *request.IconID)
	require.Equal(t, types.EProxyLBPlan(500), *request.Plan)
	require.Equal(t, "192.0.2.99", request.SorryServer.IPAddress)
	require.Len(t, *request.BindPorts, 1)
	require.Len(t, *request.Servers, 1)
	require.True(t, request.LetsEncrypt.Enabled)
	// スティッキーセッションの方式は cookie に固定します
	require.Equal(t, &iaas.ProxyLBStickySession{Enabled: true, Method: "cookie"}, request.StickySession)
	require.True(t, request.Gzip.Enabled)
	require.Equal(t, types.EProxyLBBackendHttpKeepAlive("safe"), request.BackendHttpKeepAlive.Mode)
	require.True(t, request.ProxyProtocol.Enabled)
	require.Equal(t, "192.0.2.50", request.Syslog.Server)
	require.Equal(t, &iaas.ProxyLBTimeout{InactiveSec: 30}, request.Timeout)
	require.True(t, request.MonitoringSuiteLog.Enabled)

	_, err = UpdateInput{ID: new(int64(123)), BackendHTTPKeepAlive: new("unknown")}.Request()
	require.ErrorContains(t, err, "--backend-http-keep-alive")
}

// 証明書は標準入力からも読み込めます。
func TestSetCertificatesInputReadsCertificateFromStdin(t *testing.T) {
	stdin := os.Stdin
	t.Cleanup(func() { os.Stdin = stdin })
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	os.Stdin = reader
	_, err = writer.WriteString("stdin-cert")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	keyPath := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(keyPath, []byte("key"), 0o600))

	request, err := SetCertificatesInput{ID: new(int64(123)), PrimaryCert: new("-"), PrimaryKey: new("@" + keyPath)}.Request()
	require.NoError(t, err)
	require.Equal(t, "stdin-cert", request.PrimaryCerts.ServerCertificate)
	require.Equal(t, "key", request.PrimaryCerts.PrivateKey)
}
