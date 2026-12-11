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
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/dns"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// 入力の型はフラグの値を持つだけの構造体なので、kong を使わずに値を設定して確認します。

func requestFlag(json string) core.RequestFlag {
	return core.RequestFlag{Request: &json}
}

func TestFindInputRequest(t *testing.T) {
	t.Run("フラグを検索条件に変換する", func(t *testing.T) {
		request, err := FindInput{
			Name:  new("example"),
			Tags:  &[]string{"a", "b"},
			Count: new(10),
			From:  new(20),
		}.Request()
		require.NoError(t, err)
		// --name は分割せず 1 要素の Names にします
		require.Equal(t, &dns.FindRequest{Names: []string{"example"}, Tags: []string{"a", "b"}, Count: 10, From: 20}, request)
	})
	t.Run("指定なしは条件なしの検索になる", func(t *testing.T) {
		request, err := FindInput{}.Request()
		require.NoError(t, err)
		require.Equal(t, &dns.FindRequest{}, request)
	})
	t.Run("--request はそのまま検索条件になる", func(t *testing.T) {
		request, err := FindInput{RequestFlag: requestFlag(`{"Names":["a","b"],"Count":3}`)}.Request()
		require.NoError(t, err)
		require.Equal(t, &dns.FindRequest{Names: []string{"a", "b"}, Count: 3}, request)
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := FindInput{RequestFlag: requestFlag(`{}`), Name: new("example")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestReadInputRequest(t *testing.T) {
	request, err := ReadInput{ID: new(int64(123))}.Request()
	require.NoError(t, err)
	require.Equal(t, types.ID(123), request.ID)

	_, err = ReadInput{}.Request()
	require.ErrorContains(t, err, "--id または --request が必要です")

	_, err = ReadInput{RequestFlag: requestFlag(`{"ID":1}`), ID: new(int64(2))}.Request()
	require.ErrorContains(t, err, "併用できません")
}

func TestCreateInputRequest(t *testing.T) {
	t.Run("フラグから作成リクエストを組み立てる", func(t *testing.T) {
		request, err := CreateInput{
			Name:                      new("example.com"),
			Description:               new("説明"),
			Tags:                      &[]string{"tag"},
			IconID:                    new(int64(5)),
			Records:                   []string{"name=www,type=A,rdata=192.0.2.1,ttl=3600"},
			MonitoringSuiteLogEnabled: new(true),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &dns.CreateRequest{
			Name:        "example.com",
			Description: "説明",
			Tags:        types.Tags{"tag"},
			IconID:      types.ID(5),
			Records: iaas.DNSRecords{{
				Name: "www", Type: types.EDNSRecordType("A"), RData: "192.0.2.1", TTL: 3600,
			}},
			MonitoringSuiteLog: &iaas.MonitoringSuiteLog{Enabled: true},
		}, request)
	})
	t.Run("レコード未指定でも空配列を送る", func(t *testing.T) {
		request, err := CreateInput{Name: new("example.com")}.Request()
		require.NoError(t, err)
		require.NotNil(t, request.Records)
		require.Empty(t, request.Records)
	})
	t.Run("名前は必須", func(t *testing.T) {
		_, err := CreateInput{Description: new("説明")}.Request()
		require.ErrorContains(t, err, "--name または --request が必要です")
	})
	t.Run("レコードの書式の誤りを報告する", func(t *testing.T) {
		_, err := CreateInput{Name: new("example.com"), Records: []string{"name=www"}}.Request()
		require.ErrorContains(t, err, "--record 1")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := CreateInput{RequestFlag: requestFlag(`{"Name":"example.com"}`), Name: new("example.com")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("指定した項目だけを設定し、未指定は nil のままにする", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Description: new("")}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		// 空文字列は「説明を空にする」指定として送ります
		require.NotNil(t, request.Description)
		require.Empty(t, *request.Description)
		// 未指定の項目は現在値を引き継ぐため nil のままにします
		require.Nil(t, request.Tags)
		require.Nil(t, request.IconID)
		require.Nil(t, request.Records)
		require.Nil(t, request.MonitoringSuiteLog)
	})
	t.Run("すべての項目を設定する", func(t *testing.T) {
		request, err := UpdateInput{
			ID:                        new(int64(123)),
			Tags:                      &[]string{"tag"},
			IconID:                    new(int64(5)),
			Records:                   []string{"name=www,type=A,rdata=192.0.2.1,ttl=3600"},
			MonitoringSuiteLogEnabled: new(false),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, types.Tags{"tag"}, *request.Tags)
		require.Equal(t, types.ID(5), *request.IconID)
		require.Len(t, request.Records, 1)
		require.Equal(t, &iaas.MonitoringSuiteLog{Enabled: false}, request.MonitoringSuiteLog)
	})
	t.Run("空の --record はレコードを全削除する指定になる", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Records: []string{}}.Request()
		require.NoError(t, err)
		require.NotNil(t, request.Records)
		require.Empty(t, request.Records)
	})
	t.Run("ID は必須", func(t *testing.T) {
		_, err := UpdateInput{Description: new("x")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("更新する項目が必要", func(t *testing.T) {
		_, err := UpdateInput{ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "更新するフラグが必要です")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := UpdateInput{RequestFlag: requestFlag(`{"ID":1}`), ID: new(int64(1))}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestDeleteInputRequest(t *testing.T) {
	request, err := DeleteInput{ID: new(int64(123)), FailIfNotFound: new(true)}.Request()
	require.NoError(t, err)
	require.Equal(t, &dns.DeleteRequest{ID: types.ID(123), FailIfNotFound: true}, request)

	_, err = DeleteInput{}.Request()
	require.ErrorContains(t, err, "--id または --request が必要です")

	_, err = DeleteInput{RequestFlag: requestFlag(`{"ID":1}`), FailIfNotFound: new(true)}.Request()
	require.ErrorContains(t, err, "併用できません")
}

// deleteAPI は Delete だけを実装するテスト用の API です。
type deleteAPI struct {
	API
	request *dns.DeleteRequest
}

func (api *deleteAPI) DeleteWithContext(_ context.Context, request *dns.DeleteRequest) error {
	api.request = request
	return nil
}

// delete は結果を出力しないため、Call は出力する値として nil を返します。
func TestDeleteInputCallReturnsNoOutput(t *testing.T) {
	api := &deleteAPI{}
	request := &dns.DeleteRequest{ID: types.ID(123)}
	result, err := DeleteInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Nil(t, result)
	require.Same(t, request, api.request)
}
