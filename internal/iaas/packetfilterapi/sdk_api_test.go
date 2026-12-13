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

package packetfilterapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/stretchr/testify/require"
)

func TestFindPassesSortToAPI(t *testing.T) {
	op := &packetFilterAPIFake{}
	api := &sdkAPI{op: op}
	sort := search.SortKeys{search.SortKeyDesc("CreatedAt")}
	var request FindRequest
	require.NoError(t, json.Unmarshal([]byte(`{"Zone":"is1b","Sort":["-CreatedAt"],"Count":10,"From":20}`), &request))

	_, err := api.FindWithContext(context.Background(), &request)

	require.NoError(t, err)
	require.NotNil(t, op.condition)
	require.Equal(t, sort, op.condition.Sort)
	require.Equal(t, 10, op.condition.Count)
	require.Equal(t, 20, op.condition.From)
}

// TestFindConvertsNamesToFilter は、Names を検索条件の Filter へ変換し、
// 指定しない場合は Filter を設定しないことを確認します。
func TestFindConvertsNamesToFilter(t *testing.T) {
	op := &packetFilterAPIFake{}
	api := &sdkAPI{op: op}

	_, err := api.FindWithContext(context.Background(), &FindRequest{Zone: "is1b", Names: []string{"web", "front"}})
	require.NoError(t, err)
	require.Equal(t, search.Filter{search.Key("Name"): search.AndEqual("web", "front")}, op.condition.Filter)

	_, err = api.FindWithContext(context.Background(), &FindRequest{Zone: "is1b"})
	require.NoError(t, err)
	require.Nil(t, op.condition.Filter)
}

func TestRejectsMissingIDBeforeCallingAPI(t *testing.T) {
	op := &packetFilterAPIFake{}
	api := &sdkAPI{op: op}
	ctx := context.Background()

	_, err := api.ReadWithContext(ctx, &ReadRequest{Zone: "is1b"})
	require.ErrorContains(t, err, "ID is required")
	_, err = api.UpdateWithContext(ctx, &UpdateRequest{Zone: "is1b", Name: new("renamed")})
	require.ErrorContains(t, err, "ID is required")
	err = api.DeleteWithContext(ctx, &DeleteRequest{Zone: "is1b"})
	require.ErrorContains(t, err, "ID is required")
	require.Empty(t, op.calls)
}

func TestCreateBuildsAPIRequest(t *testing.T) {
	op := &packetFilterAPIFake{}
	api := &sdkAPI{op: op}
	expression := []*iaas.PacketFilterExpression{{Protocol: types.Protocols.TCP, DestinationPort: "443", Action: types.Actions.Allow}}

	_, err := api.CreateWithContext(context.Background(), &CreateRequest{
		Zone: "is1b", Name: "filter", Description: "example", Expression: expression,
	})

	require.NoError(t, err)
	require.Equal(t, []string{"create is1b"}, op.calls)
	require.Equal(t, &iaas.PacketFilterCreateRequest{Name: "filter", Description: "example", Expression: expression}, op.createRequest)
}

// TestUpdateBuildsAPIRequest は、指定した項目だけを更新リクエストへ設定し、
// OriginalExpressionHash を省略した場合も補完せずにそのまま API へ渡すことを確認します。
func TestUpdateBuildsAPIRequest(t *testing.T) {
	expression := []*iaas.PacketFilterExpression{{Protocol: types.Protocols.TCP, DestinationPort: "8443", Action: types.Actions.Allow}}
	for _, test := range []struct {
		name     string
		request  UpdateRequest
		want     iaas.PacketFilterUpdateRequest
		wantHash string
	}{
		{name: "すべて省略", request: UpdateRequest{}},
		{
			name: "すべて指定",
			request: UpdateRequest{
				Name: new("updated"), Description: new("example"),
				Expression: expression, OriginalExpressionHash: "hash",
			},
			want:     iaas.PacketFilterUpdateRequest{Name: "updated", Description: "example", Expression: expression},
			wantHash: "hash",
		},
		{
			name:    "空のルール配列をハッシュなしで指定",
			request: UpdateRequest{Expression: []*iaas.PacketFilterExpression{}},
			want:    iaas.PacketFilterUpdateRequest{Expression: []*iaas.PacketFilterExpression{}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			op := &packetFilterAPIFake{}
			api := &sdkAPI{op: op}
			test.request.Zone = "is1b"
			test.request.ID = 123

			_, err := api.UpdateWithContext(context.Background(), &test.request)

			require.NoError(t, err)
			require.Equal(t, []string{"update is1b 123"}, op.calls)
			require.Equal(t, &test.want, op.updateRequest)
			require.Equal(t, test.wantHash, op.originalExpressionHash)
		})
	}
}

func TestUpdateReturnsAPIError(t *testing.T) {
	op := &packetFilterAPIFake{updateErr: errors.New("API rejected expression update")}
	api := &sdkAPI{op: op}

	_, err := api.UpdateWithContext(context.Background(), &UpdateRequest{
		Zone: "is1b", ID: 123, Expression: []*iaas.PacketFilterExpression{},
	})

	require.ErrorIs(t, err, op.updateErr)
}

type packetFilterAPIFake struct {
	iaas.PacketFilterAPI
	calls                  []string
	condition              *iaas.FindCondition
	createRequest          *iaas.PacketFilterCreateRequest
	updateRequest          *iaas.PacketFilterUpdateRequest
	originalExpressionHash string
	updateErr              error
}

func (api *packetFilterAPIFake) Find(_ context.Context, zone string, condition *iaas.FindCondition) (*iaas.PacketFilterFindResult, error) {
	api.calls = append(api.calls, "find "+zone)
	api.condition = condition
	return &iaas.PacketFilterFindResult{}, nil
}

func (api *packetFilterAPIFake) Create(_ context.Context, zone string, request *iaas.PacketFilterCreateRequest) (*iaas.PacketFilter, error) {
	api.calls = append(api.calls, "create "+zone)
	api.createRequest = request
	return &iaas.PacketFilter{ID: 123, Name: request.Name}, nil
}

func (api *packetFilterAPIFake) Update(_ context.Context, zone string, id types.ID, request *iaas.PacketFilterUpdateRequest, originalExpressionHash string) (*iaas.PacketFilter, error) {
	api.calls = append(api.calls, fmt.Sprintf("update %s %d", zone, id))
	api.updateRequest = request
	api.originalExpressionHash = originalExpressionHash
	if api.updateErr != nil {
		return nil, api.updateErr
	}
	return &iaas.PacketFilter{ID: id}, nil
}
