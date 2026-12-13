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

package serviceclassapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/stretchr/testify/require"
)

// apiCaller は、API へ送信するリクエストの本文を記録します。
type apiCaller struct {
	response []byte
	err      error
	method   string
	uri      string
	body     map[string]any
}

func (caller *apiCaller) Do(_ context.Context, method, uri string, body any) ([]byte, error) {
	caller.method, caller.uri = method, uri
	caller.body = nil
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &caller.body); err != nil {
			return nil, err
		}
	}
	if caller.err != nil {
		return nil, caller.err
	}
	return caller.response, nil
}

var _ iaas.APICaller = (*apiCaller)(nil)

func TestSDKAPIFindPassesPagingAndSort(t *testing.T) {
	caller := &apiCaller{
		response: []byte(`{"Total":1,"Count":1,"ServiceClasses":[{"ServiceClassID":"17","ServiceClassName":"decoded-class","ServiceClassPath":"cloud/decoded-class","DisplayName":"Decoded Class","IsPublic":true}]}`),
	}
	result, err := NewAPI(caller).FindWithContext(context.Background(), &FindRequest{
		Zone:  "json-zone",
		Count: 5,
		From:  8,
		Sort:  search.SortKeys{search.SortKeyDesc("Name")},
	})
	require.NoError(t, err)
	// 応答のエンベロープからサービスクラスの配列だけを返します
	require.Len(t, result, 1)
	require.EqualValues(t, 17, result[0].ID)
	require.Equal(t, "decoded-class", result[0].ServiceClassName)
	require.Equal(t, "cloud/decoded-class", result[0].ServiceClassPath)
	require.Equal(t, "Decoded Class", result[0].DisplayName)
	require.True(t, result[0].IsPublic)

	require.Equal(t, "GET", caller.method)
	parsed, err := url.Parse(caller.uri)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(parsed.Path, "/cloud/zone/json-zone/api/cloud/1.1/public/price"), "request path = %q", parsed.Path)
	require.EqualValues(t, 5, caller.body["Count"])
	require.EqualValues(t, 8, caller.body["From"])
	require.Equal(t, []any{"-Name"}, caller.body["Sort"])
}

func TestSDKAPIFindWithoutSort(t *testing.T) {
	caller := &apiCaller{response: []byte(`{"Total":0,"Count":0,"ServiceClasses":[]}`)}
	_, err := NewAPI(caller).FindWithContext(context.Background(), &FindRequest{Zone: "flag-zone", Count: 3, From: 1})
	require.NoError(t, err)
	require.EqualValues(t, 3, caller.body["Count"])
	require.EqualValues(t, 1, caller.body["From"])
	require.Empty(t, caller.body["Sort"])
}

func TestSDKAPIFindReturnsAPIError(t *testing.T) {
	wantErr := errors.New("serviceclass API failure")
	result, err := NewAPI(&apiCaller{err: wantErr}).FindWithContext(context.Background(), &FindRequest{Zone: "test-zone"})
	require.ErrorIs(t, err, wantErr)
	require.Nil(t, result)
}
