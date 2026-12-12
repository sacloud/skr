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
package core

import (
	"encoding/json"
	"testing"

	monitoringsuite "github.com/sacloud/sacloud-sdk-go/api/monitoring-suite"
	"github.com/stretchr/testify/require"
)

// skipper は、型にないフィールドを読み飛ばす独自の JSON デコードを実装します。
// ogen が生成する SDK の型と同じ振る舞いです。
type skipper struct {
	Name  string
	Items []skipper
}

func (s *skipper) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if raw, ok := fields["name"]; ok {
		if err := json.Unmarshal(raw, &s.Name); err != nil {
			return err
		}
	}
	if raw, ok := fields["items"]; ok {
		return json.Unmarshal(raw, &s.Items)
	}
	return nil
}

func (s skipper) MarshalJSON() ([]byte, error) {
	fields := map[string]any{"name": s.Name}
	if s.Items != nil {
		fields["items"] = s.Items
	}
	return json.Marshal(fields)
}

// wrapper は、独自のデコードを実装する型を含む通常の構造体です。
type wrapper struct {
	ID      int                `json:"id,omitempty"`
	Body    skipper            `json:"body"`
	Pointer *skipper           `json:"pointer,omitempty"`
	List    []skipper          `json:"list,omitempty"`
	ByName  map[string]skipper `json:"byName,omitempty"`
}

func TestDecodeStrictRequestDetectsFieldsSkippedByCustomDecoder(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "直下", input: `{"body":{"name":"x","extra":1}}`, want: "body.extra"},
		{name: "ポインター", input: `{"body":{"name":"x"},"pointer":{"name":"y","extra":1}}`, want: "pointer.extra"},
		{name: "配列の要素", input: `{"body":{"name":"x"},"list":[{"name":"a"},{"name":"b","extra":1}]}`, want: "list[1].extra"},
		{name: "マップの値", input: `{"body":{"name":"x"},"byName":{"k":{"name":"a","extra":1}}}`, want: "byName.k.extra"},
		{name: "独自デコードの内側のネスト", input: `{"body":{"name":"x","items":[{"name":"y","extra":1}]}}`, want: "body.items[0].extra"},
		{name: "複数", input: `{"body":{"name":"x","b":1,"a":1}}`, want: "body.a, body.b"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got wrapper
			err := DecodeStrictRequest(test.input, &got)
			require.ErrorContains(t, err, "API リクエストにないフィールド "+test.want+" が")
		})
	}
}

func TestDecodeStrictRequestAcceptsValidInput(t *testing.T) {
	for _, input := range []string{
		// omitempty で書き出されないゼロ値は、未知のフィールドと誤検出しません
		`{"id":0,"body":{"name":""}}`,
		// null は省略と区別できないため報告しません
		`{"body":{"name":"x","items":null},"pointer":null}`,
		`{"body":{"name":"x","items":[]},"list":[],"byName":{}}`,
		// フィールド名の大文字と小文字は区別しません
		`{"ID":1,"Body":{"name":"x"}}`,
	} {
		var got wrapper
		require.NoError(t, DecodeStrictRequest(input, &got), input)
	}
}

// SDK のサービス層の型は、通常の構造体の中に ogen が生成した型を持ちます。
// 実際の型で、正しい入力を受け入れることと、どちらの層の未知のフィールドも拒否することを確認します。
func TestDecodeStrictRequestWithSDKType(t *testing.T) {
	valid := `{"Name":"storage","Description":"desc","IsSystem":false,"KmsKeyID":123,"ServicePrincipalID":null}`
	var request monitoringsuite.LogStorageCreateParams
	require.NoError(t, DecodeStrictRequest(valid, &request))
	require.Equal(t, "storage", request.Name)

	err := DecodeStrictRequest(`{"Name":"storage","Unknown2":"x"}`, &monitoringsuite.LogStorageCreateParams{})
	require.ErrorContains(t, err, `"Unknown2"`)
}

// unmarshalOnlyRequest は、デコードだけを独自に実装するリクエスト型です。
type unmarshalOnlyRequest struct {
	Name   string
	Nested struct{ Value string }
}

func (r *unmarshalOnlyRequest) UnmarshalJSON(data []byte) error {
	type plain unmarshalOnlyRequest
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = unmarshalOnlyRequest(decoded)
	return nil
}

func TestDecodeStrictRequestDetectsUnknownFieldsOfUnmarshalOnlyStruct(t *testing.T) {
	t.Run("型にないフィールドを拒否する", func(t *testing.T) {
		var request unmarshalOnlyRequest

		err := DecodeStrictRequest(`{"Name":"example","Unknown":"value"}`, &request)

		require.ErrorContains(t, err, "Unknown")
	})

	t.Run("型にあるフィールドだけなら受け付ける", func(t *testing.T) {
		var request unmarshalOnlyRequest

		err := DecodeStrictRequest(`{"name":"example","Nested":{"Value":"v"}}`, &request)

		require.NoError(t, err)
		require.Equal(t, "example", request.Name)
		require.Equal(t, "v", request.Nested.Value)
	})
}

func TestSetJSONObjectField(t *testing.T) {
	// 他のキーは残します
	got, err := SetJSONObjectField(json.RawMessage(`{"Class":"old","Other":1}`), "Class", "new")
	require.NoError(t, err)
	require.JSONEq(t, `{"Class":"new","Other":1}`, string(got))

	// 未指定、null、オブジェクト以外は、キーだけを持つオブジェクトにします
	for _, object := range []string{"", "null", `"text"`, "[1]"} {
		got, err := SetJSONObjectField(json.RawMessage(object), "Class", "new")
		require.NoError(t, err)
		require.JSONEq(t, `{"Class":"new"}`, string(got))
	}
}
