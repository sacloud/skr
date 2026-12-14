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

package diskplanapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/stretchr/testify/require"
)

func TestSDKAPIFindUsesLowLevelOperationAndPreservesResponse(t *testing.T) {
	caller := &apiCaller{response: []byte(`{"Total":2,"From":1,"Count":1,"DiskPlans":[{"ID":"4","Name":"ssd"}]}`)}
	api := NewSDKAPI(caller)

	result, err := api.FindWithContext(context.Background(), &FindRequest{
		Zone: "test-zone",
		Filter: map[string]any{
			"Name":         "ss",
			"StorageClass": []any{"ssd", "hdd"},
			"Size>=":       20,
		},
		Count: 1,
		From:  1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || result.From != 1 || result.Count != 1 ||
		len(result.DiskPlans) != 1 || result.DiskPlans[0].Name != "ssd" {
		t.Fatalf("Find result = %+v", result)
	}
	if len(caller.calls) != 1 || !strings.HasSuffix(caller.calls[0].uri, "/api/cloud/1.1/product/disk") {
		t.Fatalf("API caller requests = %+v", caller.calls)
	}
	var condition struct {
		Count  int
		From   int
		Filter map[string]json.RawMessage
	}
	if err := json.Unmarshal(caller.calls[0].body, &condition); err != nil {
		t.Fatal(err)
	}
	if condition.Count != 1 || condition.From != 1 {
		t.Fatalf("Find condition = %+v", condition)
	}
	for key, want := range map[string]string{
		"Name":         `"ss"`,
		"StorageClass": `["ssd","hdd"]`,
		"Size>=":       `"20"`,
	} {
		if got := string(condition.Filter[key]); got != want {
			t.Errorf("Find filter %s = %s, want %s", key, got, want)
		}
	}
}

func TestSDKAPIReadRejectsInvalidRequestBeforeCallingAPI(t *testing.T) {
	caller := &apiCaller{}
	api := NewSDKAPI(caller)
	_, err := api.ReadWithContext(context.Background(), &ReadRequest{Zone: "test-zone"})
	if err == nil {
		t.Fatal("Read accepted a missing ID")
	}
	if len(caller.calls) != 0 {
		t.Fatalf("invalid Read reached API caller: %+v", caller.calls)
	}
}

type apiCaller struct {
	calls    []apiCall
	response []byte
	err      error
}

type apiCall struct {
	method string
	uri    string
	body   []byte
}

func (caller *apiCaller) Do(_ context.Context, method, uri string, body any) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	caller.calls = append(caller.calls, apiCall{method: method, uri: uri, body: data})
	if caller.err != nil {
		return nil, caller.err
	}
	if caller.response == nil {
		return nil, errors.New("unexpected API call")
	}
	return caller.response, nil
}

var _ iaas.APICaller = (*apiCaller)(nil)

// 検索結果が空のときも、応答のエンベロープと空の配列を保ちます。
// 配列が null になると、--query で配列を前提にした式が失敗します。
func TestSDKAPIFindKeepsEmptyArrayForEmptyResult(t *testing.T) {
	for _, response := range []string{
		`{"Total":0,"From":0,"Count":0,"DiskPlans":[]}`,
		`{"Total":0,"From":0,"Count":0}`,
	} {
		caller := &apiCaller{response: []byte(response)}
		result, err := NewSDKAPI(caller).FindWithContext(context.Background(), &FindRequest{Zone: "test-zone"})
		require.NoError(t, err)
		require.NotNil(t, result.DiskPlans)
		data, err := json.Marshal(result)
		require.NoError(t, err)
		require.JSONEq(t, `{"Total":0,"From":0,"Count":0,"DiskPlans":[]}`, string(data))
	}
}

func TestSDKAPIFindReturnsAPIError(t *testing.T) {
	wantErr := errors.New("DiskPlan Find failure")
	result, err := NewSDKAPI(&apiCaller{err: wantErr}).FindWithContext(context.Background(), &FindRequest{Zone: "test-zone"})
	require.ErrorIs(t, err, wantErr)
	require.Nil(t, result)
}

func TestSDKAPIReadUsesLowLevelOperation(t *testing.T) {
	caller := &apiCaller{response: []byte(`{"DiskPlan":{"ID":"17","Name":"test-plan"}}`)}
	plan, err := NewSDKAPI(caller).ReadWithContext(context.Background(), &ReadRequest{Zone: "test-zone", ID: 17})
	require.NoError(t, err)
	require.EqualValues(t, 17, plan.ID)
	require.Equal(t, "test-plan", plan.Name)
	require.Len(t, caller.calls, 1)
	require.Equal(t, "GET", caller.calls[0].method)
	require.True(t, strings.HasSuffix(caller.calls[0].uri, "/api/cloud/1.1/product/disk/17"), "request URI = %q", caller.calls[0].uri)
}
