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
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTransformCreateRequestDecodesExpressions(t *testing.T) {
	request := &CreateRequest{}
	command := &CreateInput{Expression: []string{`[{"Protocol":"tcp","DestinationPort":"443","Action":"allow"}]`}}
	require.NoError(t, TransformCreateRequest(command, request))
	require.Len(t, request.Expression, 1)
}

func TestTransformUpdateRequestDecodesExpressions(t *testing.T) {
	request := &UpdateRequest{}
	command := &UpdateInput{Expression: []string{`[{"Protocol":"udp","DestinationPort":"53","Action":"allow"}]`}}
	require.NoError(t, TransformUpdateRequest(command, request))
	require.Len(t, request.Expression, 1)
}

func TestDecodeExpressions(t *testing.T) {
	path := t.TempDir() + "/rules.json"
	fileContent := `[{"Protocol":"udp","DestinationPort":"53","Action":"allow"}]`
	err := os.WriteFile(path, []byte(fileContent), 0o600)
	require.NoError(t, err)
	for _, input := range []string{
		`[{"Protocol":"tcp","DestinationPort":"443","Action":"allow"}]`,
		"@" + path,
	} {
		expressions, err := decodeExpressions([]string{input})
		require.NoError(t, err, "decodeExpressions(%q)", input)
		require.Len(t, expressions, 1, "decoded %q to %d expressions, want 1", input, len(expressions))
	}
	for _, inputs := range [][]string{
		{"{"},
		{`{"Protocol":"tcp"}`},
		{"[]", "[]"},
	} {
		_, err := decodeExpressions(inputs)
		require.Error(t, err, "decodeExpressions(%q) succeeded, want error", inputs)
	}
}

func TestDecodeExpressionsRejectsNonArray(t *testing.T) {
	_, err := decodeExpressions([]string{`{"Protocol":"tcp"}`})
	require.Error(t, err)
}

// TestTransformRequestsKeepExpressionWhenOmitted は、--expressions を省略した場合に
// API リクエストの Expression を変更しないことを確認します。
func TestTransformRequestsKeepExpressionWhenOmitted(t *testing.T) {
	createRequest := &CreateRequest{}
	require.NoError(t, TransformCreateRequest(&CreateInput{}, createRequest))
	require.Nil(t, createRequest.Expression)

	updateRequest := &UpdateRequest{}
	require.NoError(t, TransformUpdateRequest(&UpdateInput{}, updateRequest))
	require.Nil(t, updateRequest.Expression)
}

// TestTransformUpdateRequestKeepsEmptyExpressions は、空の JSON 配列を「ルールをすべて消す」指定として
// 省略 (nil) と区別して API リクエストへ設定することを確認します。
func TestTransformUpdateRequestKeepsEmptyExpressions(t *testing.T) {
	request := &UpdateRequest{}
	require.NoError(t, TransformUpdateRequest(&UpdateInput{Expression: []string{`[]`}}, request))
	require.NotNil(t, request.Expression)
	require.Empty(t, request.Expression)
}

func TestTransformRequestsReturnDecodeErrors(t *testing.T) {
	require.Error(t, TransformCreateRequest(&CreateInput{Expression: []string{"{"}}, &CreateRequest{}))
	require.Error(t, TransformUpdateRequest(&UpdateInput{Expression: []string{"{"}}, &UpdateRequest{}))
}

// TestUpdateInputRequestWithFlags は、個別フラグから組み立てた更新リクエストが、省略した項目を補完せず、
// --expressions のルールと --original-expression-hash を含むことを確認します。
func TestUpdateInputRequestWithFlags(t *testing.T) {
	request, err := UpdateInput{Zone: new("is1b"), ID: new(int64(123))}.Request()
	require.NoError(t, err)
	require.Equal(t, &UpdateRequest{Zone: "is1b", ID: 123}, request)

	request, err = UpdateInput{
		Zone: new("is1b"), ID: new(int64(123)), OriginalExpressionHash: new("hash"),
		Expression: []string{`[{"Protocol":"tcp","DestinationPort":"8443","Action":"allow"}]`},
	}.Request()
	require.NoError(t, err)
	require.Equal(t, "hash", request.OriginalExpressionHash)
	require.Len(t, request.Expression, 1)
	require.Equal(t, "8443", string(request.Expression[0].DestinationPort))
}
