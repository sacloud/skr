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
package gslbapi

import (
	"context"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/sacloud-sdk-go/service/iaas/gslb"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// 入力の型はフラグの値を持つだけの構造体なので、kong を使わずに値を設定して確認します。
// フラグからのリクエストの組み立ては input_test.go で確認します。

func requestFlag(json string) core.RequestFlag {
	return core.RequestFlag{Request: &json}
}

func TestFindInputRequest(t *testing.T) {
	request, err := FindInput{Name: new("example"), Tags: &[]string{"a", "b"}, Count: new(10), From: new(20)}.Request()
	require.NoError(t, err)
	// --name は分割せず 1 要素の Names にします
	require.Equal(t, &gslb.FindRequest{Names: []string{"example"}, Tags: []string{"a", "b"}, Count: 10, From: 20}, request)

	request, err = FindInput{RequestFlag: requestFlag(`{"Names":["a","b"]}`)}.Request()
	require.NoError(t, err)
	require.Equal(t, &gslb.FindRequest{Names: []string{"a", "b"}}, request)

	_, err = FindInput{RequestFlag: requestFlag(`{}`), Name: new("example")}.Request()
	require.ErrorContains(t, err, "併用できません")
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
		request, err := CreateInput{Name: new("example"), HealthCheckProtocol: new("ping")}.Request()
		require.NoError(t, err)
		require.Equal(t, "example", request.Name)
		require.Equal(t, types.GSLBHealthCheckProtocols.Ping, request.HealthCheck.Protocol)
	})
	t.Run("--request はそのまま作成リクエストになる", func(t *testing.T) {
		request, err := CreateInput{
			RequestFlag: requestFlag(`{"Name":"json-gslb","HealthCheck":{"Protocol":"ping"},"DestinationServers":[]}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, "json-gslb", request.Name)
		require.Equal(t, types.GSLBHealthCheckProtocols.Ping, request.HealthCheck.Protocol)
		require.NotNil(t, request.DestinationServers)
	})
	t.Run("名前は必須", func(t *testing.T) {
		_, err := CreateInput{HealthCheckProtocol: new("ping")}.Request()
		require.ErrorContains(t, err, "--name または --request が必要です")
	})
	t.Run("監視プロトコルは必須", func(t *testing.T) {
		_, err := CreateInput{Name: new("example")}.Request()
		require.ErrorContains(t, err, "--health-check-protocol が必要です")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := CreateInput{RequestFlag: requestFlag(`{"Name":"x"}`), Name: new("x")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("指定した項目だけを設定する", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Weighted: new(false)}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		require.NotNil(t, request.Weighted)
		require.Nil(t, request.Name)
		require.Nil(t, request.HealthCheck)
	})
	t.Run("ID は必須", func(t *testing.T) {
		_, err := UpdateInput{Name: new("x")}.Request()
		require.ErrorContains(t, err, "--id または --request が必要です")
	})
	t.Run("更新する項目が必要", func(t *testing.T) {
		_, err := UpdateInput{ID: new(int64(123))}.Request()
		require.ErrorContains(t, err, "更新するフラグが必要です")
	})
	t.Run("--request とフラグは併用できない", func(t *testing.T) {
		_, err := UpdateInput{RequestFlag: requestFlag(`{"ID":123}`), Weighted: new(false)}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestDeleteInputRequest(t *testing.T) {
	request, err := DeleteInput{ID: new(int64(123)), FailIfNotFound: new(true)}.Request()
	require.NoError(t, err)
	require.Equal(t, &gslb.DeleteRequest{ID: types.ID(123), FailIfNotFound: true}, request)

	_, err = DeleteInput{}.Request()
	require.ErrorContains(t, err, "--id または --request が必要です")

	// false の指定も「フラグを指定した」として扱います
	_, err = DeleteInput{RequestFlag: requestFlag(`{"ID":123}`), FailIfNotFound: new(false)}.Request()
	require.ErrorContains(t, err, "併用できません")
}

// deleteAPI は Delete だけを実装するテスト用の API です。
type deleteAPI struct {
	API
	request *gslb.DeleteRequest
}

func (api *deleteAPI) DeleteWithContext(_ context.Context, request *gslb.DeleteRequest) error {
	api.request = request
	return nil
}

// delete は結果を出力しないため、Call は出力する値として nil を返します。
func TestDeleteInputCallReturnsNoOutput(t *testing.T) {
	api := &deleteAPI{}
	request := &gslb.DeleteRequest{ID: types.ID(123)}
	result, err := DeleteInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Nil(t, result)
	require.Same(t, request, api.request)
}
