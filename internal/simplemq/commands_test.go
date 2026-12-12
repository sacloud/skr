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

package simplemq

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// queue は、テストで使うキューの指定です。
var queue = queueFlags{QueueName: "my-queue", APIKeyFile: "key.txt"}

// callSend は、SendInput の Request と Call を呼び出し、逐次出力された値とエラーを返します。
// kong を使わず、入力の型に値を設定して確認します。
func callSend(t *testing.T, api MessageAPI, stdin string, input SendInput) ([]any, error) {
	t.Helper()
	request, err := input.Request()
	if err != nil {
		return nil, err
	}
	var emitted []any
	ctx := core.WithConsole(t.Context(), core.Console{
		Stdin: strings.NewReader(stdin),
		Emit:  func(value any) error { emitted = append(emitted, value); return nil },
	})
	result, err := input.Call(ctx, api, request)
	require.Nil(t, result, "結果は逐次出力するため、Call は値を返しません")
	return emitted, err
}

// callReceive は、ReceiveInput の Request と Call を呼び出し、出力された値とエラーを返します。
func callReceive(t *testing.T, api MessageAPI, input ReceiveInput) ([]any, error) {
	t.Helper()
	request, err := input.Request()
	if err != nil {
		return nil, err
	}
	var emitted []any
	ctx := core.WithConsole(t.Context(), core.Console{
		Emit: func(value any) error { emitted = append(emitted, value); return nil },
	})
	result, err := input.Call(ctx, api, request)
	require.Nil(t, result)
	return emitted, err
}

func decodeSent(t *testing.T, api *fakeAPI) []string {
	t.Helper()
	result := make([]string, 0, len(api.sent))
	for _, content := range api.sent {
		decoded, err := base64.StdEncoding.DecodeString(content)
		require.NoError(t, err)
		result = append(result, string(decoded))
	}
	return result
}

func TestSendInputSendsContents(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "messages.txt")
	require.NoError(t, os.WriteFile(file, []byte("line1\n\nline2\n"), 0o600))
	jsonFile := filepath.Join(dir, "messages.json")
	require.NoError(t, os.WriteFile(jsonFile, []byte(`{"a":1} {"b":2}`), 0o600))

	for _, test := range []struct {
		name  string
		stdin string
		input SendInput
		want  []string
	}{
		{name: "positional content", input: SendInput{Content: "Hello, SimpleMQ"}, want: []string{"Hello, SimpleMQ"}},
		{name: "file as one message", input: SendInput{ContentFile: file}, want: []string{"line1\n\nline2\n"}},
		{name: "file each line", input: SendInput{ContentFile: file, EachLine: true}, want: []string{"line1", "line2"}},
		{name: "file each json", input: SendInput{ContentFile: jsonFile, EachJSON: true}, want: []string{`{"a":1}`, `{"b":2}`}},
		{name: "stdin as one message", stdin: "from stdin\n", input: SendInput{ContentFile: "-"}, want: []string{"from stdin\n"}},
		{name: "stdin each line", stdin: "a\nb\n", input: SendInput{ContentFile: "-", EachLine: true}, want: []string{"a", "b"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{}
			test.input.queueFlags = queue
			emitted, err := callSend(t, api, test.stdin, test.input)
			require.NoError(t, err)
			require.Equal(t, test.want, decodeSent(t, api))
			require.Len(t, emitted, len(test.want), "1 件を送信するたびに結果を出力します")
			sent, ok := emitted[0].(SentMessage)
			require.True(t, ok)
			require.Equal(t, "id-1", sent.ID)
		})
	}
}

func TestSendInputRequestErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		input SendInput
		want  string
	}{
		{name: "no content", input: SendInput{}, want: "メッセージ本文を位置引数または --content-file で指定してください"},
		{name: "content and file", input: SendInput{ContentFile: "f.txt", Content: "hello"}, want: "併用できません"},
		{name: "each-line without file", input: SendInput{EachLine: true, Content: "hello"}, want: "--content-file と組み合わせて"},
		{name: "each-json without file", input: SendInput{EachJSON: true, Content: "hello"}, want: "--content-file と組み合わせて"},
		{name: "each-line and each-json", input: SendInput{ContentFile: "-", EachLine: true, EachJSON: true}, want: "--each-line と --each-json は併用できません"},
		{name: "stdin for both inputs", input: SendInput{queueFlags: queueFlags{QueueName: "q", APIKeyFile: "-"}, ContentFile: "-"}, want: "両方に標準入力"},
	} {
		t.Run(test.name, func(t *testing.T) {
			// 入力の指定の誤りは Request で報告するため、API キーを読み込む前に判明します
			_, err := test.input.Request()
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestSendInputCallErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		stdin string
		input SendInput
		want  string
	}{
		{name: "missing file", input: SendInput{ContentFile: "/nonexistent/skr-test-file"}, want: "メッセージ本文のファイルを読み込めません"},
		{name: "empty stdin", input: SendInput{ContentFile: "-"}, want: "本文が空です"},
		{name: "invalid json", stdin: "{do-not-print", input: SendInput{ContentFile: "-", EachJSON: true}, want: "JSON 値を解析できません"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{}
			test.input.queueFlags = queue
			emitted, err := callSend(t, api, test.stdin, test.input)
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "do-not-print")
			require.Empty(t, api.sent)
			require.Empty(t, emitted)
		})
	}
}

func TestSendInputEmitsSentMessagesOnFailure(t *testing.T) {
	api := &fakeAPI{sendErrAt: 2}
	emitted, err := callSend(t, api, "a\nb\nc\n", SendInput{queueFlags: queue, ContentFile: "-", EachLine: true})
	require.ErrorIs(t, err, errFake)
	require.Len(t, emitted, 1, "送信済みのメッセージは出力済みです")

	// 1 件も送信できなかった場合は何も出力しません。
	emitted, err = callSend(t, &fakeAPI{sendErrAt: 1}, "", SendInput{queueFlags: queue, Content: "hello"})
	require.ErrorIs(t, err, errFake)
	require.Empty(t, emitted)
}

func TestReceiveInput(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "こんにちは")}, {encoded("m2", "b")}}}
	emitted, err := callReceive(t, api, ReceiveInput{queueFlags: queue, Count: 2, Interval: 1, Delete: true})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, api.deleted)
	require.Len(t, emitted, 1, "受信したメッセージは 1 つの配列で出力します")
	received, ok := emitted[0].([]ReceivedMessage)
	require.True(t, ok)
	require.Len(t, received, 2)
	require.Equal(t, "m1", received[0].ID)
	require.Equal(t, "こんにちは", received[0].Content)
	require.True(t, received[0].Deleted)

	// メッセージがない場合は空の配列を出力して正常終了します。
	emitted, err = callReceive(t, &fakeAPI{}, ReceiveInput{queueFlags: queue, Count: 1, Interval: 1})
	require.NoError(t, err)
	require.Len(t, emitted, 1)
	require.Empty(t, emitted[0])
}

func TestReceiveInputRequestErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		input ReceiveInput
		want  string
	}{
		{name: "count zero", input: ReceiveInput{Count: 0, Interval: 1}, want: "--count は 1 以上"},
		{name: "interval zero", input: ReceiveInput{Count: 1}, want: "--interval は 0 より大きい"},
		{name: "negative wait timeout", input: ReceiveInput{Count: 1, Interval: 1, Wait: true, WaitTimeout: -1}, want: "--wait-timeout は 0 以上"},
		{name: "wait timeout without wait", input: ReceiveInput{Count: 1, Interval: 1, WaitTimeout: 5}, want: "--wait と組み合わせて"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.input.Request()
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestReceiveInputEmitsMessagesOnFailure(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}, deleteErrID: "m1"}
	emitted, err := callReceive(t, api, ReceiveInput{queueFlags: queue, Count: 1, Interval: 1, Delete: true})
	require.ErrorIs(t, err, errFake)
	// 出力しないと、受信済みのメッセージが可視性タイムアウトまで処理されなくなります
	require.Len(t, emitted, 1, "受信済みのメッセージを出力します")
	received, ok := emitted[0].([]ReceivedMessage)
	require.True(t, ok)
	require.Len(t, received, 1)
	require.False(t, received[0].Deleted)

	// 1 件も受信できなかった場合は何も出力しません。
	emitted, err = callReceive(t, &fakeAPI{receiveErrAt: 1}, ReceiveInput{queueFlags: queue, Count: 1, Interval: 1})
	require.ErrorIs(t, err, errFake)
	require.Empty(t, emitted)
}
