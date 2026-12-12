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
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

// testOperation は、Command の呼び出し順を確認するための入力です。
type testOperation struct {
	requestErr error
	callErr    error
	result     any
	calls      *[]string
}

func (op testOperation) Request() (string, error) {
	*op.calls = append(*op.calls, "request")
	return "req", op.requestErr
}

func (op testOperation) Call(_ context.Context, api string, request string) (any, error) {
	*op.calls = append(*op.calls, "call:"+api+":"+request)
	return op.result, op.callErr
}

func newTestCommand(op testOperation, calls *[]string) *Command[string, string, testOperation] {
	op.calls = calls
	command := &Command[string, string, testOperation]{Input: op}
	Bind(command, Runtime{
		ValidateOutput: func(*kong.Context) error { *calls = append(*calls, "validate"); return nil },
		WriteOutput: func(_ *kong.Context, value any) error {
			*calls = append(*calls, "write:"+value.(string))
			return nil
		},
	}, func() (string, error) { *calls = append(*calls, "factory"); return "api", nil })
	return command
}

func TestCommandRunOrder(t *testing.T) {
	var calls []string
	require.NoError(t, newTestCommand(testOperation{result: "out"}, &calls).Run(&kong.Context{}))
	// 入力の検証、出力指定の検証、API クライアントの構築、API 呼び出し、出力の順に実行します
	require.Equal(t, []string{"request", "validate", "factory", "call:api:req", "write:out"}, calls)
}

func TestCommandRunStopsBeforeFactoryOnInvalidInput(t *testing.T) {
	var calls []string
	wantErr := errors.New("invalid input")
	err := newTestCommand(testOperation{requestErr: wantErr}, &calls).Run(&kong.Context{})
	require.ErrorIs(t, err, wantErr)
	// 入力の誤りは、認証情報を必要とする API クライアントの構築より先に報告します
	require.Equal(t, []string{"request"}, calls)
}

func TestCommandRunSkipsOutputWhenResultIsNil(t *testing.T) {
	var calls []string
	require.NoError(t, newTestCommand(testOperation{}, &calls).Run(&kong.Context{}))
	require.Equal(t, []string{"request", "validate", "factory", "call:api:req"}, calls)
}

func TestCommandRunReturnsAPIErrorWithoutOutput(t *testing.T) {
	var calls []string
	wantErr := errors.New("api failed")
	err := newTestCommand(testOperation{callErr: wantErr, result: "out"}, &calls).Run(&kong.Context{})
	require.ErrorIs(t, err, wantErr)
	require.NotContains(t, calls, "write:out")
}

func TestRequestFlagDecodeRequest(t *testing.T) {
	type request struct{ Name string }

	t.Run("未指定なら何もしない", func(t *testing.T) {
		var got request
		decoded, err := RequestFlag{}.DecodeRequest(&got, true)
		require.NoError(t, err)
		require.False(t, decoded)
	})
	t.Run("JSON をデコードする", func(t *testing.T) {
		var got request
		decoded, err := RequestFlag{Request: new(`{"Name":"x"}`)}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "x", got.Name)
	})
	t.Run("@path はファイルから読み込む", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "request.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"Name":"file"}`), 0o600))
		var got request
		decoded, err := RequestFlag{Request: new("@" + path)}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "file", got.Name)
	})
	t.Run("個別フラグとの併用はエラー", func(t *testing.T) {
		var got request
		_, err := RequestFlag{Request: new(`{}`)}.DecodeRequest(&got, true)
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("API リクエストにないフィールドはエラー", func(t *testing.T) {
		var got request
		_, err := RequestFlag{Request: new(`{"Name":"x","Unknown":"value"}`)}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, `"Unknown"`)
		// 回避方法をエラーメッセージで案内します
		require.ErrorContains(t, err, "--allow-unknown-fields")
	})
	t.Run("--allow-unknown-fields を指定すると無視する", func(t *testing.T) {
		var got request
		decoded, err := RequestFlag{Request: new(`{"Name":"x","ID":1}`), AllowUnknownFields: true}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "x", got.Name)
	})
	t.Run("--allow-unknown-fields だけの指定はエラー", func(t *testing.T) {
		var got request
		_, err := RequestFlag{AllowUnknownFields: true}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "--request と併せて")
	})
	t.Run("JSON の後ろの余分なデータはエラー", func(t *testing.T) {
		var got request
		_, err := RequestFlag{Request: new(`{"Name":"x"} {"Name":"y"}`)}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "余分なデータ")
	})
	t.Run("読み込めないファイルと不正な JSON はエラー", func(t *testing.T) {
		var got request
		_, err := RequestFlag{Request: new("@/nonexistent/request.json")}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "read request file")
		_, err = RequestFlag{Request: new("{")}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "decode request JSON")
	})
}

func TestProtectedRequestFlagRejectsInlineJSON(t *testing.T) {
	type request struct{ Name string }

	var got request
	_, err := ProtectedRequestFlag{Request: new(`{"Name":"x"}`)}.DecodeRequest(&got, false)
	require.ErrorContains(t, err, "@path (ファイル) または - (標準入力)")
	// 秘密情報を含みうる入力の値は、エラーメッセージに出しません
	require.NotContains(t, err.Error(), `"x"`)

	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"Name":"file"}`), 0o600))
	decoded, err := ProtectedRequestFlag{Request: new("@" + path)}.DecodeRequest(&got, false)
	require.NoError(t, err)
	require.True(t, decoded)
	require.Equal(t, "file", got.Name)

	_, err = ProtectedRequestFlag{Request: new("@" + path)}.DecodeRequest(&got, true)
	require.ErrorContains(t, err, "併用できません")
}
