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

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
	simplemqmock "github.com/sacloud/sakumock/simplemq"
	"github.com/stretchr/testify/require"
)

func TestRunSimpleMQHelp(t *testing.T) {
	for _, test := range []struct {
		args []string
		want []string
	}{
		{
			args: []string{"simplemq", "--help"},
			want: []string{"send", "receive", "simplemq-api", "Base64", "manual.sakura.ad.jp/cloud/appliance/simplemq/index.html"},
		},
		{
			args: []string{"simplemq", "send", "--help"},
			want: []string{"--queue-name", "--api-key-file", "--content-file", "--each-line", "--each-json", "<content>", "標準入力", "Base64"},
		},
		{
			args: []string{"simplemq", "receive", "--help"},
			want: []string{"--queue-name", "--api-key-file", "--count", "--wait", "--wait-timeout", "--interval", "--delete", "可視性タイムアウト"},
		},
	} {
		t.Run(strings.Join(test.args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, run(test.args, &stdout, &stderr), "stderr: %s", stderr.String())
			help := strings.Join(strings.Fields(stdout.String()), " ")
			for _, text := range test.want {
				require.Contains(t, help, text, "help output does not contain %q", text)
			}
		})
	}
}

func TestRunSimpleMQRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "send without queue", args: []string{"simplemq", "send", "--api-key-file", "k", "hello"}, want: "--queue-name"},
		{name: "send without content", args: []string{"simplemq", "send", "--queue-name", "q", "--api-key-file", "k"}, want: "メッセージ本文を"},
		{name: "send with missing key file", args: []string{"simplemq", "send", "--queue-name", "q", "--api-key-file", "missing-key-file", "hello"}, want: "missing-key-file"},
		{name: "receive with invalid count", args: []string{"simplemq", "receive", "--queue-name", "q", "--api-key-file", "k", "--count", "0"}, want: "--count"},
		{name: "receive with invalid query", args: []string{"simplemq", "receive", "--queue-name", "q", "--api-key-file", "k", "--query", "["}, want: "query"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 1, run(test.args, &stdout, &stderr))
			require.Contains(t, stderr.String(), test.want)
			require.Empty(t, stdout.String())
		})
	}
}

// simpleMQMockQueue は sakumock にキューを作成し、キュー名、キュー ID、API キーのファイルを返します。
func simpleMQMockQueue(t *testing.T, run func(args ...string) []byte) (string, string, string) {
	t.Helper()
	const queueName = "mock-queue"
	var created struct {
		ID string
	}
	require.NoError(t, json.Unmarshal(run("simplemq-api", "create-queue", "--name", queueName, "--query", "{ID}"), &created))
	require.NotEmpty(t, created.ID)
	var rotated struct {
		APIKey string
	}
	require.NoError(t, json.Unmarshal(run("simplemq-api", "rotate-api-key", created.ID), &rotated))
	require.NotEmpty(t, rotated.APIKey)
	apiKeyPath := filepath.Join(t.TempDir(), "simplemq.key")
	require.NoError(t, os.WriteFile(apiKeyPath, []byte(rotated.APIKey+"\n"), 0o600))
	return queueName, created.ID, apiKeyPath
}

// simpleMQReceived は skr simplemq receive の出力 1 件分です。
type simpleMQReceived struct {
	ID                  string
	Content             string
	Decoded             bool
	Deleted             bool
	CreatedAt           time.Time
	ExpiresAt           time.Time
	AcquiredAt          time.Time
	VisibilityTimeoutAt time.Time
}

// TestSimpleMQSendReceiveWithSakumock は、sakumock と実際の SDK を通して、高レベルの
// send と receive がメッセージ本文を Base64 で送受信することを確認します。
// Base64 の文字以外を含む本文は送信前の検証で拒否されるため、エンコードの欠落を検出できます。
func TestSimpleMQSendReceiveWithSakumock(t *testing.T) {
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	server := simplemqmock.NewTestServer(simplemqmock.Config{Strict: true})
	t.Cleanup(server.Close)
	t.Setenv("SAKURA_ENDPOINTS_SIMPLE_MQ_QUEUE", server.TestURL())
	t.Setenv("SAKURA_ENDPOINTS_SIMPLE_MQ_MESSAGE", server.TestURL())

	runCommand := func(args ...string) []byte {
		t.Helper()
		var stdout, stderr bytes.Buffer
		require.Equal(t, 0, run(args, &stdout, &stderr), "stderr: %s", stderr.String())
		require.Empty(t, stderr.String(), "run(%v) stderr = %q", args, stderr.String())
		return stdout.Bytes()
	}
	queueName, queueID, apiKeyPath := simpleMQMockQueue(t, runCommand)
	queueArgs := []string{"--queue-name", queueName, "--api-key-file", apiKeyPath}
	send := func(args ...string) []map[string]any {
		t.Helper()
		// send は 1 件を送信するたびに JSON オブジェクトを出力します。
		var sent []map[string]any
		decoder := json.NewDecoder(bytes.NewReader(runCommand(append(append([]string{"simplemq", "send"}, queueArgs...), args...)...)))
		for decoder.More() {
			var message map[string]any
			require.NoError(t, decoder.Decode(&message))
			sent = append(sent, message)
		}
		return sent
	}
	receive := func(args ...string) []simpleMQReceived {
		t.Helper()
		var received []simpleMQReceived
		require.NoError(t, json.Unmarshal(runCommand(append(append([]string{"simplemq", "receive"}, queueArgs...), args...)...), &received))
		return received
	}
	messageCount := func() int {
		t.Helper()
		var count struct {
			Count int
		}
		require.NoError(t, json.Unmarshal(runCommand("simplemq-api", "read-message-count", queueID), &count))
		return count.Count
	}

	// メッセージがないキューの受信は、空の配列を出力して正常終了します。
	require.Empty(t, receive())

	// Base64 の文字以外を含む本文を送信し、受信でデコードされた本文が一致すること。
	const text = "こんにちは、SimpleMQ! {\"key\": \"value\"}\n"
	sent := send(text)
	require.Len(t, sent, 1)
	require.NotEmpty(t, sent[0]["ID"])
	require.NotContains(t, sent[0], "Content")

	received := receive()
	require.Len(t, received, 1)
	require.Equal(t, sent[0]["ID"], received[0].ID)
	require.Equal(t, text, received[0].Content)
	require.True(t, received[0].Decoded)
	require.False(t, received[0].Deleted)
	require.False(t, received[0].CreatedAt.IsZero())
	require.True(t, received[0].ExpiresAt.After(received[0].CreatedAt))
	require.True(t, received[0].VisibilityTimeoutAt.After(received[0].AcquiredAt))

	// 削除していないメッセージは、可視性タイムアウトまで再配信されません。低レベルの API で削除します。
	require.Empty(t, receive())
	require.Equal(t, 1, messageCount())
	runCommand(append([]string{"simplemq-api", "delete-message"}, append(queueArgs, received[0].ID)...)...)
	require.Zero(t, messageCount())

	// ファイルの 1 行を 1 件として送信し、--count と --delete でまとめて受信・削除します。
	linesFile := filepath.Join(t.TempDir(), "lines.txt")
	require.NoError(t, os.WriteFile(linesFile, []byte("line 1\n\nline 2\nline 3\n"), 0o600))
	require.Len(t, send("--content-file", linesFile, "--each-line"), 3)
	require.Equal(t, 3, messageCount())
	received = receive("--count", "2", "--delete")
	require.Len(t, received, 2)
	require.Equal(t, []string{"line 1", "line 2"}, []string{received[0].Content, received[1].Content})
	require.True(t, received[0].Deleted)
	require.True(t, received[1].Deleted)
	require.Equal(t, 1, messageCount())

	// --count がキューの件数より多い場合は、ある分だけ受信して終了します。
	received = receive("--count", "5", "--delete")
	require.Len(t, received, 1)
	require.Equal(t, "line 3", received[0].Content)
	require.Zero(t, messageCount())

	// JSON 値ごとに送信します。
	jsonFile := filepath.Join(t.TempDir(), "values.json")
	require.NoError(t, os.WriteFile(jsonFile, []byte("{\"a\":1}\n{\"b\":[2,3]}\n"), 0o600))
	require.Len(t, send("--content-file", jsonFile, "--each-json"), 2)
	received = receive("--count", "2", "--delete")
	require.Len(t, received, 2)
	require.JSONEq(t, `{"a":1}`, received[0].Content)
	require.JSONEq(t, `{"b":[2,3]}`, received[1].Content)

	// --query は高レベルの出力フィールドに適用されます。
	send("for query")
	require.Equal(t, "for query\n", string(runCommand(append(append([]string{"simplemq", "receive"}, queueArgs...), "--delete", "--query-raw", ".[0].Content")...)))

	// 低レベルの API で送信した Base64 の本文も、高レベルの受信でデコードされます。
	runCommand(append(append([]string{"simplemq-api", "send-message"}, queueArgs...), "--content", "aGVsbG8=")...)
	received = receive("--delete")
	require.Len(t, received, 1)
	require.Equal(t, "hello", received[0].Content)
	require.True(t, received[0].Decoded)

	// 高レベルで送信した本文は、低レベルの API では Base64 のまま受信します。
	send("raw check")
	var lowLevel []message.Message
	require.NoError(t, json.Unmarshal(runCommand(append([]string{"simplemq-api", "receive-message"}, queueArgs...)...), &lowLevel))
	require.Len(t, lowLevel, 1)
	require.Equal(t, "cmF3IGNoZWNr", string(lowLevel[0].Content))

	// --wait と --wait-timeout: メッセージがなければ上限まで待ち、空の配列を出力して正常終了します。
	// 上限が既定の間隔 (1 秒) より短くても、上限まで待ちます。
	runCommand("simplemq-api", "clear-queue", queueID)
	start := time.Now()
	require.Empty(t, receive("--wait", "--wait-timeout", "300ms"))
	require.GreaterOrEqual(t, time.Since(start), 300*time.Millisecond)

	// 誤った API キーでは送信に失敗し、エラーを返します。
	badKeyPath := filepath.Join(t.TempDir(), "bad.key")
	require.NoError(t, os.WriteFile(badKeyPath, []byte("invalid-api-key"), 0o600))
	var stdout, stderr bytes.Buffer
	require.Equal(t, 1, run([]string{"simplemq", "send", "--queue-name", queueName, "--api-key-file", badKeyPath, "hello"}, &stdout, &stderr))
	require.Contains(t, stderr.String(), "1 件目のメッセージの送信に失敗しました")
	require.Empty(t, stdout.String())
}
