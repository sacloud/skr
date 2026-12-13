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

package switchapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/stretchr/testify/require"

	iaasmock "github.com/sacloud/skr/internal/sakumock/iaas"
)

// TestDeleteWithContextHonorsFailIfNotFound は存在しない Switch の削除が、モックの 404 を
// iaas.IsNotFoundError で分類できることを前提に FailIfNotFound に応じた挙動になることを確認します。
// モックが plain error を返していた頃は FailIfNotFound=false でもエラーになり、実 API と挙動が異なりました。
func TestDeleteWithContextHonorsFailIfNotFound(t *testing.T) {
	server := iaasmock.NewTestServer(iaasmock.Config{})
	t.Cleanup(server.Close)
	api := &sdkAPI{caller: server, op: iaas.NewSwitchOp(server)}
	ctx := context.Background()

	err := api.DeleteWithContext(ctx, &DeleteRequest{Zone: "is1b", ID: types.ID(9999), FailIfNotFound: true})
	require.Error(t, err)
	var apiErr iaas.APIError
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusNotFound, apiErr.ResponseCode(), "error response code")

	err = api.DeleteWithContext(ctx, &DeleteRequest{Zone: "is1b", ID: types.ID(9999), FailIfNotFound: false})
	require.NoError(t, err)
}

// TestFindConvertsNamesAndTagsToFilter は、Names と Tags を検索条件の Filter へ変換し、
// どちらも指定しない場合は Filter を設定しないことを確認します。
func TestFindConvertsNamesAndTagsToFilter(t *testing.T) {
	for _, test := range []struct {
		name    string
		request FindRequest
		want    search.Filter
	}{
		{name: "条件なし", request: FindRequest{Zone: "is1b"}},
		{
			name:    "Names だけ",
			request: FindRequest{Zone: "is1b", Names: []string{"web", "front"}},
			want:    search.Filter{search.Key("Name"): search.AndEqual("web", "front")},
		},
		{
			name:    "Tags だけ",
			request: FindRequest{Zone: "is1b", Tags: []string{"production", "web"}},
			want:    search.Filter{search.Key("Tags.Name"): search.TagsAndEqual("production", "web")},
		},
		{
			name:    "Names と Tags",
			request: FindRequest{Zone: "is1b", Names: []string{"web"}, Tags: []string{"production"}},
			want: search.Filter{
				search.Key("Name"):      search.AndEqual("web"),
				search.Key("Tags.Name"): search.TagsAndEqual("production"),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			op := &switchAPIFake{}
			api := &sdkAPI{op: op}
			test.request.Sort = search.SortKeys{search.SortKeyDesc("CreatedAt")}
			test.request.Count = 10
			test.request.From = 20

			_, err := api.FindWithContext(context.Background(), &test.request)

			require.NoError(t, err)
			require.Equal(t, "is1b", op.zone)
			require.NotNil(t, op.condition)
			require.Equal(t, test.want, op.condition.Filter)
			require.Equal(t, test.request.Sort, op.condition.Sort)
			require.Equal(t, 10, op.condition.Count)
			require.Equal(t, 20, op.condition.From)
		})
	}
}

func TestReadRejectsMissingIDBeforeCallingAPI(t *testing.T) {
	op := &switchAPIFake{}
	api := &sdkAPI{op: op}

	_, err := api.ReadWithContext(context.Background(), &ReadRequest{Zone: "is1b"})

	require.ErrorContains(t, err, "ID is required")
	require.Empty(t, op.calls)
}

// TestUpdatePreservesOmittedFields は、省略した項目を現在値から引き継ぎ、
// 明示した項目は空文字列や 0 であっても更新リクエストへ反映することを確認します。
func TestUpdatePreservesOmittedFields(t *testing.T) {
	current := iaas.Switch{
		ID: 123, Name: "current", Description: "created", Tags: types.Tags{"production", "web"},
		IconID: 456, NetworkMaskLen: 28, DefaultRoute: "192.0.2.1",
	}
	for _, test := range []struct {
		name    string
		request UpdateRequest
		want    iaas.SwitchUpdateRequest
	}{
		{
			name:    "すべて省略",
			request: UpdateRequest{},
			want: iaas.SwitchUpdateRequest{
				Name: "current", Description: "created", Tags: types.Tags{"production", "web"},
				IconID: 456, NetworkMaskLen: 28, DefaultRoute: "192.0.2.1",
			},
		},
		{
			name:    "Name と Tags だけ",
			request: UpdateRequest{Name: new("renamed"), Tags: &types.Tags{"updated", "cli"}},
			want: iaas.SwitchUpdateRequest{
				Name: "renamed", Description: "created", Tags: types.Tags{"updated", "cli"},
				IconID: 456, NetworkMaskLen: 28, DefaultRoute: "192.0.2.1",
			},
		},
		{
			name: "空の値を明示",
			request: UpdateRequest{
				Description: new(""), Tags: &types.Tags{}, IconID: new(types.ID(0)),
				NetworkMaskLen: new(0), DefaultRoute: new(""),
			},
			want: iaas.SwitchUpdateRequest{Name: "current", Tags: types.Tags{}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			readResult := current
			op := &switchAPIFake{readResult: &readResult}
			api := &sdkAPI{op: op}
			test.request.Zone = "is1b"
			test.request.ID = 123

			_, err := api.UpdateWithContext(context.Background(), &test.request)

			require.NoError(t, err)
			require.Equal(t, []string{"read is1b 123", "update is1b 123"}, op.calls)
			require.Equal(t, &test.want, op.updateRequest)
		})
	}
}

// TestUpdateDoesNotCallUpdateWhenReadFails は、現在値を取得できない場合に更新 API を呼ばないことを確認します。
func TestUpdateDoesNotCallUpdateWhenReadFails(t *testing.T) {
	op := &switchAPIFake{readErr: errors.New("read failed")}
	api := &sdkAPI{op: op}

	_, err := api.UpdateWithContext(context.Background(), &UpdateRequest{Zone: "is1b", ID: 123, Name: new("renamed")})

	require.ErrorIs(t, err, op.readErr)
	require.Equal(t, []string{"read is1b 123"}, op.calls)
}

type switchAPIFake struct {
	iaas.SwitchAPI
	calls         []string
	zone          string
	condition     *iaas.FindCondition
	readResult    *iaas.Switch
	readErr       error
	updateRequest *iaas.SwitchUpdateRequest
}

func (api *switchAPIFake) Find(_ context.Context, zone string, condition *iaas.FindCondition) (*iaas.SwitchFindResult, error) {
	api.calls = append(api.calls, "find "+zone)
	api.zone = zone
	api.condition = condition
	return &iaas.SwitchFindResult{}, nil
}

func (api *switchAPIFake) Read(_ context.Context, zone string, id types.ID) (*iaas.Switch, error) {
	api.calls = append(api.calls, fmt.Sprintf("read %s %d", zone, id))
	if api.readErr != nil {
		return nil, api.readErr
	}
	return api.readResult, nil
}

func (api *switchAPIFake) Update(_ context.Context, zone string, id types.ID, request *iaas.SwitchUpdateRequest) (*iaas.Switch, error) {
	api.calls = append(api.calls, fmt.Sprintf("update %s %d", zone, id))
	api.updateRequest = request
	return &iaas.Switch{ID: id, Name: request.Name}, nil
}
