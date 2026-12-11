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
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// factoryCall は factory が受け取った引数の記録です。
type factoryCall struct {
	queueName  string
	apiKeyFile string
	called     bool
}

// runCommands は Commands を kong で解析して実行し、標準出力とエラーを返します。
func runCommands(t *testing.T, api MessageAPI, call *factoryCall, stdin string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	runtime := core.Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput: func(_ *kong.Context, value any) error {
			return json.NewEncoder(&stdout).Encode(value)
		},
	}
	commands := NewCommands(runtime, func(queueName, apiKeyFile string) (MessageAPI, error) {
		*call = factoryCall{queueName: queueName, apiKeyFile: apiKeyFile, called: true}
		return api, nil
	})
	commands.Send.stdin = strings.NewReader(stdin)
	parser, err := kong.New(&commands, kong.Writers(&stdout, &stdout), kong.Exit(func(int) {}))
	require.NoError(t, err)
	ctx, err := parser.Parse(args)
	if err != nil {
		return stdout.String(), err
	}
	err = ctx.Run()
	return stdout.String(), err
}

// decodeStream は、1 件ずつ出力された JSON 値の列を解釈します。
func decodeStream(t *testing.T, output string) []map[string]any {
	t.Helper()
	var values []map[string]any
	decoder := json.NewDecoder(strings.NewReader(output))
	for decoder.More() {
		var value map[string]any
		require.NoError(t, decoder.Decode(&value))
		values = append(values, value)
	}
	return values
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

func TestSendCommandInputs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "messages.txt")
	require.NoError(t, os.WriteFile(file, []byte("line1\n\nline2\n"), 0o600))
	jsonFile := filepath.Join(dir, "messages.json")
	require.NoError(t, os.WriteFile(jsonFile, []byte(`{"a":1} {"b":2}`), 0o600))

	for _, test := range []struct {
		name  string
		stdin string
		args  []string
		want  []string
	}{
		{name: "positional content", args: []string{"Hello, SimpleMQ"}, want: []string{"Hello, SimpleMQ"}},
		{name: "content starting with dash after separator", args: []string{"--", "--not-a-flag"}, want: []string{"--not-a-flag"}},
		{name: "file as one message", args: []string{"--content-file", file}, want: []string{"line1\n\nline2\n"}},
		{name: "file each line", args: []string{"--content-file", file, "--each-line"}, want: []string{"line1", "line2"}},
		{name: "file each json", args: []string{"--content-file", jsonFile, "--each-json"}, want: []string{`{"a":1}`, `{"b":2}`}},
		{name: "stdin as one message", stdin: "from stdin\n", args: []string{"--content-file", "-"}, want: []string{"from stdin\n"}},
		{name: "stdin each line", stdin: "a\nb\n", args: []string{"--content-file", "-", "--each-line"}, want: []string{"a", "b"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{}
			var call factoryCall
			args := append([]string{"send", "--queue-name", "my-queue", "--api-key-file", "key.txt"}, test.args...)
			stdout, err := runCommands(t, api, &call, test.stdin, args...)
			require.NoError(t, err)
			require.Equal(t, test.want, decodeSent(t, api))
			require.Equal(t, factoryCall{queueName: "my-queue", apiKeyFile: "key.txt", called: true}, call)

			output := decodeStream(t, stdout)
			require.Len(t, output, len(test.want), "1 件ごとに JSON オブジェクトを出力します")
			require.Equal(t, "id-1", output[0]["ID"])
			for _, key := range []string{"CreatedAt", "UpdatedAt", "ExpiresAt"} {
				require.Contains(t, output[0], key)
			}
			require.NotContains(t, output[0], "Content", "送信結果に本文は含めません")
		})
	}
}

func TestSendCommandErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		stdin string
		args  []string
		want  string
		// readsInput は、入力の内容を読み取ってから判明するエラーです。API キーの読み込み後に起きます。
		readsInput bool
	}{
		{name: "no content", args: nil, want: "メッセージ本文を位置引数または --content-file で指定してください"},
		{name: "content and file", args: []string{"--content-file", "f.txt", "hello"}, want: "併用できません"},
		{name: "each-line without file", args: []string{"--each-line", "hello"}, want: "--content-file と組み合わせて"},
		{name: "each-json without file", args: []string{"--each-json", "hello"}, want: "--content-file と組み合わせて"},
		{name: "each-line and each-json", args: []string{"--content-file", "-", "--each-line", "--each-json"}, want: "--each-line と --each-json は併用できません"},
		{name: "missing file", args: []string{"--content-file", "/nonexistent/skr-test-file"}, want: "メッセージ本文のファイルを読み込めません"},
		{name: "empty stdin", stdin: "", args: []string{"--content-file", "-"}, want: "本文が空です", readsInput: true},
		{name: "invalid json", stdin: "{do-not-print", args: []string{"--content-file", "-", "--each-json"}, want: "JSON 値を解析できません", readsInput: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{}
			var call factoryCall
			args := append([]string{"send", "--queue-name", "my-queue", "--api-key-file", "key.txt"}, test.args...)
			stdout, err := runCommands(t, api, &call, test.stdin, args...)
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "do-not-print")
			require.Empty(t, api.sent)
			require.Empty(t, stdout)
			require.Equal(t, test.readsInput, call.called, "入力の指定の誤りでは API キーを読み込みません")
		})
	}
}

func TestSendCommandRejectsStdinForBothInputs(t *testing.T) {
	api := &fakeAPI{}
	var call factoryCall
	_, err := runCommands(t, api, &call, "body", "send", "--queue-name", "q", "--api-key-file", "-", "--content-file", "-")
	require.ErrorContains(t, err, "両方に標準入力")
	require.False(t, call.called)
}

func TestSendCommandRequiredFlags(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{args: []string{"send", "--api-key-file", "k", "hello"}, want: "--queue-name"},
		{args: []string{"send", "--queue-name", "q", "hello"}, want: "--api-key-file"},
		{args: []string{"receive", "--api-key-file", "k"}, want: "--queue-name"},
		{args: []string{"receive", "--queue-name", "q"}, want: "--api-key-file"},
	} {
		var call factoryCall
		_, err := runCommands(t, &fakeAPI{}, &call, "", test.args...)
		require.ErrorContains(t, err, test.want)
		require.False(t, call.called)
	}
}

func TestSendCommandOutputsSentMessagesOnFailure(t *testing.T) {
	api := &fakeAPI{sendErrAt: 2}
	var call factoryCall
	stdout, err := runCommands(t, api, &call, "a\nb\nc\n", "send", "--queue-name", "q", "--api-key-file", "k", "--content-file", "-", "--each-line")
	require.ErrorIs(t, err, errFake)
	require.Len(t, decodeStream(t, stdout), 1, "送信済みのメッセージは出力済みです")

	// 1 件も送信できなかった場合は何も出力しません。
	api = &fakeAPI{sendErrAt: 1}
	stdout, err = runCommands(t, api, &call, "", "send", "--queue-name", "q", "--api-key-file", "k", "hello")
	require.ErrorIs(t, err, errFake)
	require.Empty(t, stdout)
}

func TestReceiveCommand(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "こんにちは")}, {encoded("m2", "b")}}}
	var call factoryCall
	stdout, err := runCommands(t, api, &call, "", "receive", "--queue-name", "my-queue", "--api-key-file", "key.txt", "--count", "2", "--delete")
	require.NoError(t, err)
	require.Equal(t, factoryCall{queueName: "my-queue", apiKeyFile: "key.txt", called: true}, call)
	require.Equal(t, []string{"m1", "m2"}, api.deleted)

	var output []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &output))
	require.Len(t, output, 2)
	require.Equal(t, "m1", output[0]["ID"])
	require.Equal(t, "こんにちは", output[0]["Content"])
	require.Equal(t, true, output[0]["Decoded"])
	require.Equal(t, true, output[0]["Deleted"])
	for _, key := range []string{"CreatedAt", "UpdatedAt", "ExpiresAt", "AcquiredAt", "VisibilityTimeoutAt"} {
		require.Contains(t, output[0], key)
	}
}

func TestReceiveCommandDefaults(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}, {encoded("m2", "b")}}}
	var call factoryCall
	stdout, err := runCommands(t, api, &call, "", "receive", "--queue-name", "q", "--api-key-file", "k")
	require.NoError(t, err)
	var output []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &output))
	require.Len(t, output, 1, "省略時は 1 件だけ受信します")
	require.Equal(t, false, output[0]["Deleted"])
	require.Empty(t, api.deleted, "省略時は削除しません")

	// メッセージがない場合は空の配列を出力して正常終了します。
	stdout, err = runCommands(t, &fakeAPI{}, &call, "", "receive", "--queue-name", "q", "--api-key-file", "k")
	require.NoError(t, err)
	require.JSONEq(t, "[]", stdout)
}

func TestReceiveCommandErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "count zero", args: []string{"--count", "0"}, want: "--count は 1 以上"},
		{name: "interval zero", args: []string{"--interval", "0s"}, want: "--interval は 0 より大きい"},
		{name: "negative wait timeout", args: []string{"--wait", "--wait-timeout=-1s"}, want: "--wait-timeout は 0 以上"},
		{name: "wait timeout without wait", args: []string{"--wait-timeout", "5s"}, want: "--wait と組み合わせて"},
		{name: "positional argument", args: []string{"extra"}, want: "unexpected argument"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}}
			var call factoryCall
			args := append([]string{"receive", "--queue-name", "q", "--api-key-file", "k"}, test.args...)
			_, err := runCommands(t, api, &call, "", args...)
			require.ErrorContains(t, err, test.want)
			require.Zero(t, api.receiveN)
			require.False(t, call.called)
		})
	}
}

func TestReceiveCommandOutputsMessagesOnFailure(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}, deleteErrID: "m1"}
	var call factoryCall
	stdout, err := runCommands(t, api, &call, "", "receive", "--queue-name", "q", "--api-key-file", "k", "--delete")
	require.ErrorIs(t, err, errFake)
	var output []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &output), "受信済みのメッセージを出力します")
	require.Len(t, output, 1)
	require.Equal(t, false, output[0]["Deleted"])

	// 1 件も受信できなかった場合は何も出力しません。
	api = &fakeAPI{receiveErrAt: 1}
	stdout, err = runCommands(t, api, &call, "", "receive", "--queue-name", "q", "--api-key-file", "k")
	require.ErrorIs(t, err, errFake)
	require.Empty(t, stdout)
}

func TestCommandsPropagateFactoryErrors(t *testing.T) {
	factoryErr := errors.New("factory failure")
	runtime := core.Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
	}
	commands := NewCommands(runtime, func(string, string) (MessageAPI, error) { return nil, factoryErr })
	commands.Send.Content = "hello"
	require.ErrorIs(t, commands.Send.Run(nil), factoryErr)
	commands.Receive.Count = 1
	commands.Receive.Interval = 1
	require.ErrorIs(t, commands.Receive.Run(nil), factoryErr)

	commands = NewCommands(runtime, nil)
	commands.Send.Content = "hello"
	require.ErrorContains(t, commands.Send.Run(nil), "API クライアントが設定されていません")

	commands = NewCommands(core.Runtime{}, nil)
	require.ErrorContains(t, commands.Send.Run(nil), "API 出力処理が設定されていません")
	require.ErrorContains(t, commands.Receive.Run(nil), "API 出力処理が設定されていません")
}
