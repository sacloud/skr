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
package localrouterapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/localrouter"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// 入力の型はフラグの値を持つだけの構造体なので、kong を使わずに値を設定して確認します。
// フラグからのリクエストの組み立ては input_test.go で確認します。

func requestFlag(json string) core.PlainRequestFlag {
	return core.PlainRequestFlag{Request: &json}
}

// requestFile は、JSON をファイルに書き出し、--request @path の形で返します。
func requestFile(t *testing.T, json string) core.ProtectedRequestFlag {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(json), 0o600))
	return core.ProtectedRequestFlag{Request: new("@" + path)}
}

func TestFindInputRequest(t *testing.T) {
	request, err := FindInput{Name: new("example"), Tags: &[]string{"a", "b"}, Count: new(10), From: new(20)}.Request()
	require.NoError(t, err)
	// --name は分割せず 1 要素の Names にします
	require.Equal(t, &localrouter.FindRequest{Names: []string{"example"}, Tags: []string{"a", "b"}, Count: 10, From: 20}, request)

	// 検索条件はすべて任意で、指定なしは全件検索になります
	request, err = FindInput{}.Request()
	require.NoError(t, err)
	require.Equal(t, &localrouter.FindRequest{}, request)

	_, err = FindInput{PlainRequestFlag: requestFlag(`{"Names":["x"]}`), Name: new("x")}.Request()
	require.ErrorContains(t, err, "併用できません")
}

func TestIDOnlyInputsRequest(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		request, err := ReadInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = ReadInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = ReadInput{PlainRequestFlag: requestFlag(`{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("health-status", func(t *testing.T) {
		request, err := HealthStatusInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = HealthStatusInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = HealthStatusInput{PlainRequestFlag: requestFlag(`{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("delete", func(t *testing.T) {
		request, err := DeleteInput{ID: new(int64(123)), FailIfNotFound: new(true)}.Request()
		require.NoError(t, err)
		require.Equal(t, &localrouter.DeleteRequest{ID: types.ID(123), FailIfNotFound: true}, request)
		_, err = DeleteInput{}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = DeleteInput{PlainRequestFlag: requestFlag(`{"ID":123}`), ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("monitor-local-router", func(t *testing.T) {
		request, err := MonitorLocalRouterInput{ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		_, err = MonitorLocalRouterInput{Start: new("2026-11-13T09:00:00Z")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
		_, err = MonitorLocalRouterInput{ID: new(int64(123)), Start: new("invalid")}.Request()
		require.ErrorContains(t, err, "RFC3339")
		_, err = MonitorLocalRouterInput{PlainRequestFlag: requestFlag(`{"ID":123}`), Start: new("2026-11-13T09:00:00Z")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

// create、update、update-settings の JSON は Peers[].SecretKey などの秘密情報を受け取れるため、
// 直接指定を拒否し、ファイルまたは標準入力に限ります。
func TestSecretCapableInputsRejectInlineRequest(t *testing.T) {
	inline := core.ProtectedRequestFlag{Request: new(`{"Name":"json-lr","Peers":[{"SecretKey":"peer-secret"}]}`)}
	for name, request := range map[string]func() error{
		"create": func() error { _, err := CreateInput{ProtectedRequestFlag: inline}.Request(); return err },
		"update": func() error { _, err := UpdateInput{ProtectedRequestFlag: inline}.Request(); return err },
		"update-settings": func() error {
			_, err := UpdateSettingsInput{ProtectedRequestFlag: inline, ID: new(int64(123))}.Request()
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := request()
			require.ErrorContains(t, err, "@path (ファイル) または - (標準入力)")
			// エラーには指定した値を含めません
			require.NotContains(t, err.Error(), "peer-secret")
			require.NotContains(t, err.Error(), "json-lr")
		})
	}
}

func TestCreateInputRequest(t *testing.T) {
	t.Run("ファイルの JSON を作成リクエストにする", func(t *testing.T) {
		request, err := CreateInput{ProtectedRequestFlag: requestFile(t, `{
			"Name":"json-lr",
			"Switch":{"Code":"123456789012","Category":"cloud","ZoneID":"is1b"},
			"Interface":{"VirtualIPAddress":"192.0.2.1","IPAddress":["192.0.2.2"],"NetworkMaskLen":24,"VRID":100},
			"Peers":[{"ID":1,"SecretKey":"peer-secret","Enabled":true}]
		}`)}.Request()
		require.NoError(t, err)
		require.Equal(t, "json-lr", request.Name)
		require.Len(t, request.Peers, 1)
		require.Equal(t, "peer-secret", request.Peers[0].SecretKey)
	})
	t.Run("JSON でもスイッチとインターフェースは対で必要", func(t *testing.T) {
		_, err := CreateInput{ProtectedRequestFlag: requestFile(t, `{"Name":"json-lr","Switch":{"Code":"123456789012"}}`)}.Request()
		require.ErrorContains(t, err, "接続設定にはスイッチとインターフェースの両方が必要です")
	})
	t.Run("名前は必須", func(t *testing.T) {
		_, err := CreateInput{SwitchID: new("123456789012")}.Request()
		require.ErrorContains(t, err, "--name または --request が必要です")
	})
	t.Run("フラグでもスイッチとインターフェースは対で必要", func(t *testing.T) {
		_, err := CreateInput{Name: new("x"), SwitchID: new("123456789012")}.Request()
		require.ErrorContains(t, err, "接続設定にはスイッチとインターフェースの両方が必要です")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := CreateInput{ProtectedRequestFlag: requestFile(t, `{"Name":"x"}`), Name: new("x")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("ID は必須", func(t *testing.T) {
		_, err := UpdateInput{Description: new("d")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("更新する項目が必要", func(t *testing.T) {
		_, err := UpdateInput{ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "更新するフラグが必要です")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := UpdateInput{ProtectedRequestFlag: requestFile(t, `{"ID":123}`), Description: new("d")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestUpdateSettingsInputRequest(t *testing.T) {
	t.Run("--id は常に必須", func(t *testing.T) {
		_, err := UpdateSettingsInput{SwitchID: new("123456789012")}.Request()
		require.ErrorContains(t, err, "--id が必要です")
		_, err = UpdateSettingsInput{ProtectedRequestFlag: requestFile(t, `{"Peers":[]}`)}.Request()
		require.ErrorContains(t, err, "--id が必要です")
	})
	t.Run("--id は --request と併用でき、空配列は一覧の消去になる", func(t *testing.T) {
		request, err := UpdateSettingsInput{
			ProtectedRequestFlag: requestFile(t, `{"ID":123,"StaticRoutes":[],"Peers":[]}`),
			ID:                   new(int64(123)),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		require.NotNil(t, request.StaticRoutes)
		require.Empty(t, *request.StaticRoutes)
		require.NotNil(t, request.Peers)
		require.Empty(t, *request.Peers)
		// JSON にない設定は nil のままにし、現在値を引き継ぎます
		require.Nil(t, request.Switch)
		require.Nil(t, request.Interface)
	})
	t.Run("JSON に ID がなければ --id を使う", func(t *testing.T) {
		request, err := UpdateSettingsInput{ProtectedRequestFlag: requestFile(t, `{"Peers":[]}`), ID: new(int64(123))}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
	})
	t.Run("JSON の ID と --id の不一致はエラー", func(t *testing.T) {
		_, err := UpdateSettingsInput{ProtectedRequestFlag: requestFile(t, `{"ID":123}`), ID: new(int64(456))}.Request()
		require.ErrorContains(t, err, "--id とリクエスト JSON の ID が一致しません")
	})
	t.Run("--request と設定フラグは併用できない", func(t *testing.T) {
		_, err := UpdateSettingsInput{
			ProtectedRequestFlag: requestFile(t, `{"ID":123}`), ID: new(int64(123)), SwitchID: new("123456789012"),
		}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}
