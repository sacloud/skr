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

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/skr/test/e2e/internal/helper"
	"github.com/stretchr/testify/require"
)

const (
	// sendReceiveQueueNamePrefix は今回の実行が作成するキュー名の接頭辞です。
	sendReceiveQueueNamePrefix = "skr-e2e-sqs-"
	// sendReceiveMessageBody は高レベルコマンドで送受信を確認するメッセージ本文です。
	// Base64 の文字以外 (空白、記号、マルチバイト文字) を含みます。
	sendReceiveMessageBody = "こんにちは、SimpleMQ! {\"key\": \"value\"}"
	// sendReceiveLine1 と sendReceiveLine2 は --each-line で送信する各行の本文です。
	sendReceiveLine1 = "skr e2e line 1"
	sendReceiveLine2 = "skr e2e line 2"
)

// sentMessage は skr simplemq send の出力 1 件分です。
type sentMessage struct {
	ID string `json:"ID"`
}

// decodeSentMessages は、send が 1 件ずつ出力した JSON オブジェクトの列を解釈します。
func decodeSentMessages(t *testing.T, data []byte) []sentMessage {
	t.Helper()

	var sent []sentMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	for decoder.More() {
		var message sentMessage
		err := decoder.Decode(&message)
		require.NoError(t, err, "decode sent message: %v", err)
		sent = append(sent, message)
	}
	return sent
}

// receivedMessage は skr simplemq receive の出力 1 件分です。
type receivedMessage struct {
	ID      string `json:"ID"`
	Content string `json:"Content"`
	Decoded bool   `json:"Decoded"`
	Deleted bool   `json:"Deleted"`
}

// TestScenarioSimpleMQSendReceive は高レベルコマンド skr simplemq の send と receive のライブ E2E です。
// 専用のキューを作成して API キーを発行し、Base64 の文字以外を含む本文の送受信、
// ファイルの各行の送信、複数件の受信と削除を検証します。後片付けでキュー内の
// メッセージとキューを削除します。
func TestScenarioSimpleMQSendReceive(t *testing.T) {
	h := helper.New(t, "simplemq",
		"SimpleMQ の高レベルコマンドで、メッセージ本文の Base64 エンコード・デコードを伴う送信と受信、受信後の削除が正しく動作することを確認する")

	suffix := helper.RandomSuffix(t)
	name := sendReceiveQueueNamePrefix + suffix
	description := queueDescriptionPrefix + suffix

	// 作成前に同名キューが存在しないことを確認する
	before := listQueues(t, h, "作成前に同名キューが存在しないことを確認する")
	for _, item := range before {
		require.NotEqual(t, name, item.Name, "queue name %q already exists; refusing to modify it", name)
	}

	// キューを作成する
	data := h.Call(t, "SimpleMQ キューを作成する",
		"simplemq-api", "create-queue", "--name", name, "--description", description)
	created := parseQueue(t, data)
	id := queueIDString(t, created)
	require.Equal(t, name, created.Name, "created queue name should match the requested name")
	require.Equal(t, description, created.Description.Value, "created queue description should match the requested description")

	// 後片付け: 保持した ID のキューが今回作成したものであることを再確認してから、
	// キュー内のメッセージとキューを削除し、一覧に残っていないことを確認する
	defer func() {
		current := parseQueue(t, h.Call(t, "後片付け前にキューの所有を再確認する", "simplemq-api", "read-queue", id))
		requireQueueIdentity(t, current, created.ID, name, description)
		_ = h.Call(t, "キュー内のメッセージをすべて削除する", "simplemq-api", "clear-queue", id)
		_ = h.Call(t, "作成したキューを削除する", "simplemq-api", "delete-queue", id)
		remaining := listQueues(t, h, "削除後にキューが一覧に残っていないことを確認する")
		for _, item := range remaining {
			require.NotEqual(t, name, item.Name, "queue %q should not remain after deletion", name)
		}
	}()

	// キューの API キーを発行する
	// 応答には秘密情報が含まれるため、実行記録に stdout を残さない
	apiKey, err := parseAPIKey(h.CallHidingStdout(t, "SimpleMQ キューの API キーを発行する",
		"simplemq-api", "rotate-api-key", id))
	require.NoError(t, err, "decode rotated SimpleMQ API key: %v", err)
	keyFile := writeKeyFile(t, apiKey)

	// Base64 の文字以外を含む本文を送信する
	data = h.Call(t, "メッセージを送信する",
		"simplemq", "send", "--queue-name", name, "--api-key-file", keyFile, sendReceiveMessageBody)
	sent := decodeSentMessages(t, data)
	require.Len(t, sent, 1, "send should report the message sent by this run")
	require.NotEmpty(t, sent[0].ID, "send output should contain the message ID")

	// 送信したメッセージを受信して削除し、本文がデコードされていることを確認する
	data = h.Call(t, "メッセージを受信して削除する",
		"simplemq", "receive", "--queue-name", name, "--api-key-file", keyFile,
		"--wait", "--wait-timeout", "30s", "--delete")
	var received []receivedMessage
	err = json.Unmarshal(data, &received)
	require.NoError(t, err, "decode received messages: %v", err)
	require.Len(t, received, 1, "receive should return the message sent by this run")
	require.Equal(t, sent[0].ID, received[0].ID, "received message ID should match the message sent by this run")
	require.Equal(t, sendReceiveMessageBody, received[0].Content, "received content should be the decoded message body")
	require.True(t, received[0].Decoded, "received content should be reported as decoded")
	require.True(t, received[0].Deleted, "received message should be reported as deleted")

	// ファイルの 1 行を 1 件のメッセージとして送信する
	linesFile := filepath.Join(t.TempDir(), "messages.txt")
	err = os.WriteFile(linesFile, []byte(sendReceiveLine1+"\n\n"+sendReceiveLine2+"\n"), 0o600)
	require.NoError(t, err, "write message lines file: %v", err)
	data = h.Call(t, "ファイルの各行をメッセージとして送信する",
		"simplemq", "send", "--queue-name", name, "--api-key-file", keyFile,
		"--content-file", linesFile, "--each-line")
	sent = decodeSentMessages(t, data)
	require.Len(t, sent, 2, "send should report one message per non-empty line")

	// 複数のメッセージをまとめて受信して削除する。配信順は保証されないため、本文の集合で照合する
	data = h.Call(t, "複数のメッセージを受信して削除する",
		"simplemq", "receive", "--queue-name", name, "--api-key-file", keyFile,
		"--count", "2", "--wait", "--wait-timeout", "30s", "--delete")
	received = nil
	err = json.Unmarshal(data, &received)
	require.NoError(t, err, "decode received messages: %v", err)
	require.Len(t, received, 2, "receive should return both messages sent by this run")
	contents := make([]string, 0, len(received))
	for _, item := range received {
		require.True(t, item.Deleted, "received message %s should be reported as deleted", item.ID)
		contents = append(contents, item.Content)
	}
	require.ElementsMatch(t, []string{sendReceiveLine1, sendReceiveLine2}, contents,
		"received contents should match the lines sent by this run")

	// 受信・削除したあと、キュー内のメッセージ数が 0 であることを確認する
	data = h.Call(t, "キュー内のメッセージ数を取得する", "simplemq-api", "read-message-count", id)
	var count struct {
		Count int `json:"Count"`
	}
	err = json.Unmarshal(data, &count)
	require.NoError(t, err, "decode message count: %v", err)
	require.Equal(t, 0, count.Count, "queue should have no messages after receiving with --delete")
}
