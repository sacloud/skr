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
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

// testOperation は、Command の呼び出し順を確認するための入力です。
type testOperation struct {
	NoRequestJSON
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

func TestCommandRunWritesRawOutputWithoutFormatting(t *testing.T) {
	var calls []string
	var stdout bytes.Buffer
	raw := RawOutput("plain\x00bytes\n")
	require.NoError(t, newTestCommand(testOperation{result: raw}, &calls).Run(&kong.Context{Kong: &kong.Kong{Stdout: &stdout}}))
	// 整形の処理を通さず、受け取ったバイト列をそのまま標準出力へ書き出します
	require.Equal(t, []byte(raw), stdout.Bytes())
	require.NotContains(t, calls, "write:plain\x00bytes\n")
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
		decoded, err := PlainRequestFlag{}.DecodeRequest(&got, true)
		require.NoError(t, err)
		require.False(t, decoded)
	})
	t.Run("JSON をデコードする", func(t *testing.T) {
		var got request
		decoded, err := PlainRequestFlag{Request: new(`{"Name":"x"}`)}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "x", got.Name)
	})
	t.Run("@path はファイルから読み込む", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "request.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"Name":"file"}`), 0o600))
		var got request
		decoded, err := PlainRequestFlag{Request: new("@" + path)}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "file", got.Name)
	})
	t.Run("個別フラグとの併用はエラー", func(t *testing.T) {
		var got request
		_, err := PlainRequestFlag{Request: new(`{}`)}.DecodeRequest(&got, true)
		require.ErrorContains(t, err, "併用できません")
	})
	t.Run("API リクエストにないフィールドはエラー", func(t *testing.T) {
		var got request
		_, err := PlainRequestFlag{Request: new(`{"Name":"x","Unknown":"value"}`)}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, `"Unknown"`)
		// 回避方法をエラーメッセージで案内します
		require.ErrorContains(t, err, "--allow-unknown-fields")
	})
	t.Run("--allow-unknown-fields を指定すると無視する", func(t *testing.T) {
		var got request
		decoded, err := PlainRequestFlag{Request: new(`{"Name":"x","ID":1}`), AllowUnknownFields: true}.DecodeRequest(&got, false)
		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "x", got.Name)
	})
	t.Run("--allow-unknown-fields だけの指定はエラー", func(t *testing.T) {
		var got request
		_, err := PlainRequestFlag{AllowUnknownFields: true}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "--request と併せて")
	})
	t.Run("JSON の後ろの余分なデータはエラー", func(t *testing.T) {
		var got request
		_, err := PlainRequestFlag{Request: new(`{"Name":"x"} {"Name":"y"}`)}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "余分なデータ")
	})
	t.Run("読み込めないファイルと不正な JSON はエラー", func(t *testing.T) {
		var got request
		_, err := PlainRequestFlag{Request: new("@/nonexistent/request.json")}.DecodeRequest(&got, false)
		require.ErrorContains(t, err, "read request file")
		_, err = PlainRequestFlag{Request: new("{")}.DecodeRequest(&got, false)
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

func TestBindWithInputPassesInputToFactory(t *testing.T) {
	var calls []string
	command := &Command[string, string, testOperation]{Input: testOperation{result: "out", calls: &calls}}
	BindWithInput(command, Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
	}, func(input testOperation) (string, error) {
		return "api-for-" + input.result.(string), nil
	})

	require.NoError(t, command.Run(&kong.Context{}))

	require.Equal(t, []string{"request", "call:api-for-out:req"}, calls)
}

func TestBindLeavesFactoryUnsetWhenNil(t *testing.T) {
	var calls []string
	command := &Command[string, string, testOperation]{Input: testOperation{calls: &calls}}
	Bind(command, Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
	}, nil)

	err := command.Run(&kong.Context{})

	require.ErrorContains(t, err, "API クライアントが設定されていません")
}

func TestRequestFlagDecodeAdjustedRequest(t *testing.T) {
	input := `{"Name":"example"}`
	adjust := func(value string) (string, error) {
		require.Equal(t, input, value)
		return `{"Name":"adjusted"}`, nil
	}

	t.Run("加工後の JSON をデコードする", func(t *testing.T) {
		var destination struct{ Name string }

		decoded, err := PlainRequestFlag{Request: &input}.DecodeAdjustedRequest(adjust, &destination, false)

		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "adjusted", destination.Name)
	})

	t.Run("加工のエラーを返す", func(t *testing.T) {
		failure := errors.New("adjust failed")
		var destination struct{ Name string }

		_, err := PlainRequestFlag{Request: &input}.DecodeAdjustedRequest(func(string) (string, error) { return "", failure }, &destination, false)

		require.ErrorIs(t, err, failure)
	})

	t.Run("--request がなければ加工しない", func(t *testing.T) {
		var destination struct{ Name string }

		decoded, err := PlainRequestFlag{}.DecodeAdjustedRequest(func(string) (string, error) {
			t.Fatal("adjust が呼ばれました")
			return "", nil
		}, &destination, true)

		require.NoError(t, err)
		require.False(t, decoded)
	})
}

func TestProtectedRequestFlagRejectsInlineJSONBeforeAdjust(t *testing.T) {
	input := `{"Name":"example"}`
	var destination struct{ Name string }

	_, err := ProtectedRequestFlag{Request: &input}.DecodeAdjustedRequest(func(string) (string, error) {
		t.Fatal("adjust が呼ばれました")
		return "", nil
	}, &destination, false)

	require.ErrorContains(t, err, "@path")
	require.NotContains(t, err.Error(), "example")
}

func TestCustomRequestFlagDecodeRequest(t *testing.T) {
	input := "input"
	decode := func(value string, destination any) error {
		*destination.(*string) = "decoded:" + value
		return nil
	}

	t.Run("指定した処理でデコードする", func(t *testing.T) {
		var destination string

		decoded, err := PlainCustomRequestFlag{Request: &input}.DecodeRequest(decode, &destination, false)

		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "decoded:input", destination)
	})

	t.Run("加工してからデコードする", func(t *testing.T) {
		var destination string
		adjust := func(value string) (string, error) { return "adjusted:" + value, nil }

		decoded, err := PlainCustomRequestFlag{Request: &input}.DecodeAdjustedRequest(adjust, decode, &destination, false)

		require.NoError(t, err)
		require.True(t, decoded)
		require.Equal(t, "decoded:adjusted:input", destination)
	})

	t.Run("個別フラグとの併用を拒否する", func(t *testing.T) {
		var destination string

		_, err := PlainCustomRequestFlag{Request: &input}.DecodeRequest(decode, &destination, true)
		require.ErrorContains(t, err, "併用できません")

		_, err = PlainCustomRequestFlag{Request: &input}.DecodeAdjustedRequest(nil, decode, &destination, true)
		require.ErrorContains(t, err, "併用できません")
		require.Empty(t, destination)
	})

	t.Run("--request がなければデコードしない", func(t *testing.T) {
		var destination string

		decoded, err := PlainCustomRequestFlag{}.DecodeRequest(decode, &destination, true)

		require.NoError(t, err)
		require.False(t, decoded)
	})
}

func TestProtectedCustomRequestFlagRejectsInlineJSON(t *testing.T) {
	decode := func(string, any) error {
		t.Fatal("decode が呼ばれました")
		return nil
	}
	input := `{"Name":"example"}`
	var destination string

	_, err := ProtectedCustomRequestFlag{Request: &input}.DecodeRequest(decode, &destination, false)
	require.ErrorContains(t, err, "@path")
	require.NotContains(t, err.Error(), "example")

	_, err = ProtectedCustomRequestFlag{Request: &input}.DecodeAdjustedRequest(func(string) (string, error) {
		t.Fatal("adjust が呼ばれました")
		return "", nil
	}, decode, &destination, false)
	require.ErrorContains(t, err, "@path")
}

// consoleOperation は、Console を使う操作です。確認を読み、案内を書き、結果を 1 件ずつ出力します。
type consoleOperation struct {
	NoRequestJSON
	TextOutput
}

func (consoleOperation) Request() (NoRequest, error) { return NoRequest{}, nil }

func (consoleOperation) Call(ctx context.Context, _ string, _ NoRequest) (any, error) {
	console := ConsoleFrom(ctx)
	answer, err := io.ReadAll(console.Stdin)
	if err != nil {
		return nil, err
	}
	_, _ = fmt.Fprint(console.Stderr, "notice")
	_, _ = fmt.Fprint(console.Stdout, "streamed")
	if err := console.Emit("first:" + string(answer)); err != nil {
		return nil, err
	}
	if err := console.Emit("second"); err != nil {
		return nil, err
	}
	return nil, errors.New("failed after emit")
}

func TestCommandRunProvidesConsole(t *testing.T) {
	var emitted []any
	var stdout, stderr bytes.Buffer
	var command Command[string, NoRequest, consoleOperation]
	Bind(&command, Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(_ *kong.Context, value any) error { emitted = append(emitted, value); return nil },
		Stdin:          strings.NewReader("y"),
	}, func() (string, error) { return "api", nil })
	err := command.Run(&kong.Context{Kong: &kong.Kong{Stdout: &stdout, Stderr: &stderr}})
	// 途中で失敗しても、それまでに Emit した結果は出力済みです
	require.ErrorContains(t, err, "failed after emit")
	require.Equal(t, []any{"first:y", "second"}, emitted)
	// Stdout へ書き出した内容は、整形を通さずに標準出力へ届き、失敗しても出力済みです
	require.Equal(t, "streamed", stdout.String())
	require.Equal(t, "notice", stderr.String())
}

func TestCommandRunRejectsQueryForTextOutput(t *testing.T) {
	wantErr := errors.New("query is not supported")
	var command Command[string, NoRequest, consoleOperation]
	called := false
	Bind(&command, Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
		RejectQuery:    func(*kong.Context) error { return wantErr },
	}, func() (string, error) { called = true; return "api", nil })
	require.ErrorIs(t, command.Run(&kong.Context{}), wantErr)
	require.False(t, called, "API クライアントを構築する前に拒否します")
}

func TestConsoleFromDefaultsAreInert(t *testing.T) {
	console := ConsoleFrom(t.Context())
	data, err := io.ReadAll(console.Stdin)
	require.NoError(t, err)
	require.Empty(t, data)
	_, err = console.Stderr.Write([]byte("x"))
	require.NoError(t, err)
	_, err = console.Stdout.Write([]byte("x"))
	require.NoError(t, err)
	require.NoError(t, console.Emit("x"))
	require.False(t, console.StdinIsTerminal)
}

func TestCancelableReaderStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	blocked, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	reader := newCancelableReader(ctx, blocked)
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	// 入力が届かないまま待っていても、キャンセルで読み込みを打ち切ります
	_, err := reader.Read(make([]byte, 8))
	require.ErrorIs(t, err, context.Canceled)
}

func TestCancelableReaderReadsThrough(t *testing.T) {
	data, err := io.ReadAll(newCancelableReader(t.Context(), strings.NewReader("hello world")))
	require.NoError(t, err)
	require.Equal(t, "hello world", string(data))
}
