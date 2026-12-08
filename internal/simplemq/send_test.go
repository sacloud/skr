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
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
	"github.com/stretchr/testify/require"
)

// fakeAPI は送信内容と削除した ID を記録し、receives の応答を順に返します。
type fakeAPI struct {
	sent         []string
	sendErrAt    int // 1 始まり。0 は失敗なし
	receives     [][]message.Message
	receiveN     int
	receiveErrAt int // 1 始まり。0 は失敗なし
	deleted      []string
	deleteErrID  string
}

var errFake = errors.New("fake api error")

func (f *fakeAPI) Send(_ context.Context, content string) (*message.NewMessage, error) {
	if f.sendErrAt == len(f.sent)+1 {
		return nil, errFake
	}
	f.sent = append(f.sent, content)
	return &message.NewMessage{
		ID:        message.MessageId(fmt.Sprintf("id-%d", len(f.sent))),
		Content:   message.MessageContent(content),
		CreatedAt: 1764679348501,
		UpdatedAt: 1764679348502,
		ExpiresAt: 1765024948501,
	}, nil
}

func (f *fakeAPI) Receive(context.Context) ([]message.Message, error) {
	f.receiveN++
	if f.receiveErrAt == f.receiveN {
		return nil, errFake
	}
	if f.receiveN > len(f.receives) {
		return nil, nil
	}
	return f.receives[f.receiveN-1], nil
}

func (f *fakeAPI) Delete(_ context.Context, id string) error {
	if id == f.deleteErrID {
		return errFake
	}
	f.deleted = append(f.deleted, id)
	return nil
}

// splitAll は Contents が返す本文をすべて集めます。エラーが返った時点で終了します。
func splitAll(r io.Reader, mode SplitMode) ([][]byte, error) {
	var contents [][]byte
	for content, err := range Contents(r, mode) {
		if err != nil {
			return contents, err
		}
		contents = append(contents, content)
	}
	return contents, nil
}

// sendAll は contents を順に送信し、emit で受け取った結果を集めます。
func sendAll(t *testing.T, api MessageAPI, contents [][]byte) ([]SentMessage, error) {
	t.Helper()
	var sent []SentMessage
	err := Send(t.Context(), api, func(yield func([]byte, error) bool) {
		for _, content := range contents {
			if !yield(content, nil) {
				return
			}
		}
	}, func(message SentMessage) error {
		sent = append(sent, message)
		return nil
	})
	return sent, err
}

func texts(contents [][]byte) []string {
	result := make([]string, 0, len(contents))
	for _, content := range contents {
		result = append(result, string(content))
	}
	return result
}

func TestContents(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		mode  SplitMode
		want  []string
	}{
		{name: "whole input keeps whitespace", input: " hello\nworld \n", mode: SplitNone, want: []string{" hello\nworld \n"}},
		{name: "lines skip empty lines", input: "msg1\n\nmsg2\r\n msg3 ", mode: SplitLines, want: []string{"msg1", "msg2", " msg3 "}},
		{name: "json values", input: "{\"a\":1} [1, 2]\n\"s\" 3 null", mode: SplitJSON, want: []string{`{"a":1}`, `[1, 2]`, `"s"`, "3", "null"}},
		{name: "multi-line json value keeps its text", input: "{\n  \"a\": 1\n}\n", mode: SplitJSON, want: []string{"{\n  \"a\": 1\n}"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			contents, err := splitAll(strings.NewReader(test.input), test.mode)
			require.NoError(t, err)
			require.Equal(t, test.want, texts(contents))
		})
	}
}

func TestContentsErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		mode  SplitMode
		want  string
	}{
		{name: "empty input", input: "", mode: SplitNone, want: "本文が空です"},
		{name: "only empty lines", input: "\n\n", mode: SplitLines, want: "本文が空です"},
		{name: "no json values", input: " \n", mode: SplitJSON, want: "本文が空です"},
		{name: "invalid json", input: `{"a":1} {do-not-print`, mode: SplitJSON, want: "2 件目の JSON 値を解析できません"},
		{name: "truncated json", input: `{"a":"do-not-print`, mode: SplitJSON, want: "1 件目の JSON 値を解析できません"},
		{name: "line too long", input: strings.Repeat("x", maxLineBytes+1), mode: SplitLines, want: "1 件目の行が長すぎます"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := splitAll(strings.NewReader(test.input), test.mode)
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "do-not-print")
		})
	}
}

func TestContentsReadError(t *testing.T) {
	readErr := errors.New("read failure")
	for _, mode := range []SplitMode{SplitNone, SplitLines, SplitJSON} {
		_, err := splitAll(iotest.ErrReader(readErr), mode)
		require.ErrorIs(t, err, readErr)
	}
}

func TestSend(t *testing.T) {
	api := &fakeAPI{}
	sent, err := sendAll(t, api, [][]byte{[]byte("こんにちは世界"), {0x00, 0xff}})
	require.NoError(t, err)
	require.Equal(t, []string{
		base64.StdEncoding.EncodeToString([]byte("こんにちは世界")),
		"AP8=",
	}, api.sent)
	require.Len(t, sent, 2)
	require.Equal(t, "id-1", sent[0].ID)
	require.Equal(t, "id-2", sent[1].ID)
	require.True(t, sent[0].CreatedAt.Equal(time.UnixMilli(1764679348501)))
	require.True(t, sent[0].UpdatedAt.Equal(time.UnixMilli(1764679348502)))
	require.True(t, sent[0].ExpiresAt.Equal(time.UnixMilli(1765024948501)))
}

func TestSendReturnsSentMessagesOnFailure(t *testing.T) {
	api := &fakeAPI{sendErrAt: 2}
	sent, err := sendAll(t, api, [][]byte{[]byte("a"), []byte("b"), []byte("c")})
	require.ErrorIs(t, err, errFake)
	require.ErrorContains(t, err, "2 件目のメッセージの送信に失敗しました")
	require.Len(t, sent, 1)
	require.Equal(t, "id-1", sent[0].ID)
	require.Len(t, api.sent, 1, "失敗した後は送信を続けません")
}

// TestSendStopsAtTooLongContent は、長すぎる本文に当たった時点でエラー終了し、
// それより後の本文を送信しないことを確認します。上限は SDK の検証に従います。
func TestSendStopsAtTooLongContent(t *testing.T) {
	// 生成された検証が受け付ける最大長を、Base64 の 4 文字単位で二分探索します。
	const searchLimit = 4 * 1024 * 1024
	rejected := sort.Search(searchLimit, func(blocks int) bool {
		return message.MessageContent(strings.Repeat("A", blocks*4)).Validate() != nil
	})
	require.Less(t, rejected, searchLimit, "本文の長さの上限が検証されていません")
	maxEncoded := (rejected - 1) * 4
	require.Positive(t, maxEncoded)
	fits := []byte(strings.Repeat("x", maxEncoded/4*3))
	tooLong := []byte("do-not-print" + strings.Repeat("x", maxEncoded/4*3))

	api := &fakeAPI{}
	sent, err := sendAll(t, api, [][]byte{[]byte("a"), tooLong, []byte("c")})
	require.ErrorContains(t, err, "2 件目のメッセージ本文が長すぎます")
	require.NotContains(t, err.Error(), "do-not-print")
	require.Len(t, sent, 1, "それまでに送信した分は送信済みです")
	require.Len(t, api.sent, 1, "長すぎる本文とそれより後の本文は送信しません")

	api = &fakeAPI{}
	sent, err = sendAll(t, api, [][]byte{fits})
	require.NoError(t, err, "上限ちょうどの本文は送信できます")
	require.Len(t, sent, 1)
	require.Len(t, api.sent[0], maxEncoded)
}

// TestSendStreamsEachLine は、入力が閉じる前に、読み取った行を送信することを確認します。
func TestSendStreamsEachLine(t *testing.T) {
	reader, writer := io.Pipe()
	api := &fakeAPI{}
	emitted := make(chan SentMessage)
	done := make(chan error, 1)
	go func() {
		done <- Send(t.Context(), api, Contents(reader, SplitLines), func(message SentMessage) error {
			emitted <- message
			return nil
		})
	}()

	_, err := writer.Write([]byte("first\n"))
	require.NoError(t, err)
	require.Equal(t, "id-1", (<-emitted).ID, "入力が閉じる前に 1 件目を送信します")

	_, err = writer.Write([]byte("second\n"))
	require.NoError(t, err)
	require.Equal(t, "id-2", (<-emitted).ID)

	require.NoError(t, writer.Close())
	require.NoError(t, <-done)
	require.Len(t, api.sent, 2)
}

func TestSendStopsOnEmitFailure(t *testing.T) {
	api := &fakeAPI{}
	emitErr := errors.New("emit failure")
	err := Send(t.Context(), api, Contents(strings.NewReader("a\nb\n"), SplitLines), func(SentMessage) error { return emitErr })
	require.ErrorIs(t, err, emitErr)
	require.Len(t, api.sent, 1, "出力に失敗した後は送信を続けません")
}

func TestSendStopsOnInvalidInput(t *testing.T) {
	api := &fakeAPI{}
	var sent []SentMessage
	err := Send(t.Context(), api, Contents(strings.NewReader(`{"a":1} {do-not-print`), SplitJSON), func(message SentMessage) error {
		sent = append(sent, message)
		return nil
	})
	require.ErrorContains(t, err, "2 件目の JSON 値を解析できません")
	require.NotContains(t, err.Error(), "do-not-print")
	require.Len(t, sent, 1, "解析できない値より前の分は送信済みです")
}
