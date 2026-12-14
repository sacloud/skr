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

package findrequest

import (
	"encoding/json"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// decodeBoth は、同じ JSON を Request と ZoneRequest の両方へデコードします。
// Zone 以外の扱いが 2 つの型で一致することを、各テストで確かめるために使います。
func decodeBoth(t *testing.T, input string) (*Request, *ZoneRequest, error) {
	t.Helper()
	var request Request
	requestErr := json.Unmarshal([]byte(input), &request)
	var zoneRequest ZoneRequest
	zoneErr := json.Unmarshal([]byte(input), &zoneRequest)
	if requestErr != nil || zoneErr != nil {
		require.Error(t, requestErr)
		require.Error(t, zoneErr)
		return nil, nil, requestErr
	}
	require.Equal(t, request, Request{
		Count:   zoneRequest.Count,
		From:    zoneRequest.From,
		Sort:    zoneRequest.Sort,
		Filter:  zoneRequest.Filter,
		Include: zoneRequest.Include,
		Exclude: zoneRequest.Exclude,
	})
	return &request, &zoneRequest, nil
}

func TestUnmarshalJSONKeepsFilterNumbersExact(t *testing.T) {
	request, _, err := decodeBoth(t, `{"Filter":{"ID":1234567890123456789,"IDs":[1234567890123456789,1234567890123456790]}}`)
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"ID":  json.Number("1234567890123456789"),
		"IDs": []any{json.Number("1234567890123456789"), json.Number("1234567890123456790")},
	}, request.Filter)
}

func TestUnmarshalJSONLeavesFilterNilWhenOmittedOrNull(t *testing.T) {
	for _, input := range []string{`{}`, `{"Filter":null}`} {
		request, _, err := decodeBoth(t, input)
		require.NoError(t, err)
		require.Nil(t, request.Filter)
	}
}

func TestUnmarshalJSONRejectsNonObjectFilter(t *testing.T) {
	for _, input := range []string{`{"Filter":"invalid"}`, `{"Filter":["invalid"]}`, `{"Filter":123}`} {
		_, _, err := decodeBoth(t, input)
		require.ErrorContains(t, err, "decode Filter: ")
	}
}

func TestUnmarshalJSONSort(t *testing.T) {
	// search.SortKeys は文字列形式 (昇順 "Name"、降順 "-Name") だけをデコードします
	request, _, err := decodeBoth(t, `{"Sort":["Name","-MemoryMB"]}`)
	require.NoError(t, err)
	require.Equal(t, search.SortKeys{search.SortKeyAsc("Name"), search.SortKeyDesc("MemoryMB")}, request.Sort)

	_, _, err = decodeBoth(t, `{"Sort":[{"Key":"Name","Order":1}]}`)
	require.Error(t, err)
}

func TestUnmarshalJSONZone(t *testing.T) {
	// Zone を読み込むのは ZoneRequest だけです。型にないフィールドは、この型のデコードでは無視します
	// (--request での拒否は core の厳密なデコードが型のフィールドと照合して行います)
	request, zoneRequest, err := decodeBoth(t, `{"Zone":"is1b","Count":3,"Unknown":"ignored"}`)
	require.NoError(t, err)
	require.Equal(t, "is1b", zoneRequest.Zone)
	require.Equal(t, 3, zoneRequest.Count)
	require.Equal(t, &Request{Count: 3}, request)
}

func TestUnmarshalJSONRejectsTrailingJSON(t *testing.T) {
	_, _, err := decodeBoth(t, `{} {}`)
	require.Error(t, err)
}

func TestFindCondition(t *testing.T) {
	request, zoneRequest, err := decodeBoth(t, `{
		"Zone":"is1b",
		"Count":50,
		"From":10,
		"Sort":["Name","-CreatedAt"],
		"Filter":{
			"Name":"linux",
			"IDs":[1234567890123456789,2],
			"Generation":200,
			"CPU>=":1234567890123456789,
			"CPU<=":8,
			"MemoryMB>":1024,
			"MemoryMB<":[1,2]
		},
		"Include":["ID","Name"],
		"Exclude":["Description"]
	}`)
	require.NoError(t, err)

	want := &iaas.FindCondition{
		Count:   50,
		From:    10,
		Include: []string{"ID", "Name"},
		Exclude: []string{"Description"},
		Sort: search.SortKeys{
			search.SortKeyAsc("Name"),
			search.SortKeyDesc("CreatedAt"),
		},
		Filter: search.Filter{
			// 文字列は部分一致、配列は OR 条件、それ以外の値は 1 要素の OR 条件です
			search.Key("Name"):       search.AndEqual("linux"),
			search.Key("IDs"):        search.OrEqual("1234567890123456789", "2"),
			search.Key("Generation"): search.OrEqual("200"),
			// 比較演算子付きのキーは、数値を文字列表記にするだけで値の形を変えません
			search.KeyWithOp("CPU", search.OpGreaterEqual):     "1234567890123456789",
			search.KeyWithOp("CPU", search.OpLessEqual):        "8",
			search.KeyWithOp("MemoryMB", search.OpGreaterThan): "1024",
			search.KeyWithOp("MemoryMB", search.OpLessThan):    []any{"1", "2"},
		},
	}
	require.Equal(t, want, request.FindCondition())
	require.Equal(t, want, zoneRequest.FindCondition())
}

func TestFindConditionAcceptsValuesSetWithoutJSON(t *testing.T) {
	request := &Request{Filter: map[string]any{
		"StorageClass": []string{"ssd", "hdd"},
		"Size>=":       20,
		"Nested>":      map[string]any{"Value": json.Number("1")},
	}}
	require.Equal(t, search.Filter{
		search.Key("StorageClass"):                       search.OrEqual("ssd", "hdd"),
		search.KeyWithOp("Size", search.OpGreaterEqual):  20,
		search.KeyWithOp("Nested", search.OpGreaterThan): map[string]any{"Value": "1"},
	}, request.FindCondition().Filter)
}

func TestFindConditionWithoutFilter(t *testing.T) {
	require.Equal(t, &iaas.FindCondition{}, (&Request{}).FindCondition())
	require.Equal(t, &iaas.FindCondition{}, (&ZoneRequest{Zone: "is1b"}).FindCondition())
}

// --request の厳密なデコードを通しても、Filter の任意のキーを受け付けて数値の桁を保ち、
// 型にないフィールドを拒否することを確認します。
func TestStrictRequestDecodeKeepsFilterAndRejectsUnknownFields(t *testing.T) {
	input := `{"Count":2,"Filter":{"ID":1234567890123456789,"IDs":[1234567890123456789,1234567890123456790],"CPU>=":4,"Name":"plan"}}`
	wantFilter := map[string]any{
		"ID":    json.Number("1234567890123456789"),
		"IDs":   []any{json.Number("1234567890123456789"), json.Number("1234567890123456790")},
		"CPU>=": json.Number("4"),
		"Name":  "plan",
	}
	wantCondition := search.Filter{
		search.Key("ID"):  search.OrEqual("1234567890123456789"),
		search.Key("IDs"): search.OrEqual("1234567890123456789", "1234567890123456790"),
		search.KeyWithOp("CPU", search.OpGreaterEqual): "4",
		search.Key("Name"): search.AndEqual("plan"),
	}

	var request Request
	require.NoError(t, core.DecodeStrictRequest(input, &request))
	require.Equal(t, 2, request.Count)
	require.Equal(t, wantFilter, request.Filter)
	require.Equal(t, wantCondition, request.FindCondition().Filter)

	var zoneRequest ZoneRequest
	require.NoError(t, core.DecodeStrictRequest(`{"Zone":"is1b",`+input[1:], &zoneRequest))
	require.Equal(t, "is1b", zoneRequest.Zone)
	require.Equal(t, wantFilter, zoneRequest.Filter)
	require.Equal(t, wantCondition, zoneRequest.FindCondition().Filter)

	// Zone を持たない Request では、Zone も型にないフィールドです
	require.ErrorContains(t, core.DecodeStrictRequest(`{"Zone":"is1b"}`, &Request{}), "Zone")
	require.ErrorContains(t, core.DecodeStrictRequest(`{"Zone":"is1b","Unknown":"value"}`, &ZoneRequest{}), "Unknown")
	require.Error(t, core.DecodeStrictRequest(`{"Zone":"is1b"} {}`, &ZoneRequest{}))
}
