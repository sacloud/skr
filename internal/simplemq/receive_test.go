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
	"testing"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
	"github.com/stretchr/testify/require"
)

func encoded(id, text string) message.Message {
	return message.Message{
		ID:                  message.MessageId(id),
		Content:             message.MessageContent(base64.StdEncoding.EncodeToString([]byte(text))),
		CreatedAt:           1764679348501,
		UpdatedAt:           1764679355018,
		ExpiresAt:           1765024948501,
		AcquiredAt:          1764679355018,
		VisibilityTimeoutAt: 1764679385018,
	}
}

// fakeClock は sleep した時間だけ進む時計です。
type fakeClock struct {
	current time.Time
	sleeps  []time.Duration
	err     error
}

func (c *fakeClock) now() time.Time { return c.current }

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	if c.err != nil {
		return c.err
	}
	c.sleeps = append(c.sleeps, d)
	c.current = c.current.Add(d)
	return nil
}

func ids(messages []ReceivedMessage) []string {
	result := make([]string, 0, len(messages))
	for _, m := range messages {
		result = append(result, m.ID)
	}
	return result
}

func TestReceiveDecodesMessage(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "こんにちは世界")}}}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 1, Interval: time.Second})
	require.NoError(t, err)
	require.Len(t, received, 1)
	got := received[0]
	require.Equal(t, "m1", got.ID)
	require.Equal(t, "こんにちは世界", got.Content)
	require.True(t, got.Decoded)
	require.False(t, got.Deleted)
	require.True(t, got.CreatedAt.Equal(time.UnixMilli(1764679348501)))
	require.True(t, got.UpdatedAt.Equal(time.UnixMilli(1764679355018)))
	require.True(t, got.ExpiresAt.Equal(time.UnixMilli(1765024948501)))
	require.True(t, got.AcquiredAt.Equal(time.UnixMilli(1764679355018)))
	require.True(t, got.VisibilityTimeoutAt.Equal(time.UnixMilli(1764679385018)))
	require.Empty(t, api.deleted)
}

func TestDecodeContent(t *testing.T) {
	for _, test := range []struct {
		name        string
		content     string
		wantContent string
		wantDecoded bool
	}{
		{name: "base64 text", content: "aGVsbG8=", wantContent: "hello", wantDecoded: true},
		{name: "empty", content: "", wantContent: "", wantDecoded: true},
		{name: "not base64", content: "abc", wantContent: "abc", wantDecoded: false},
		{name: "base64 of non UTF-8 bytes", content: "AP8=", wantContent: "AP8=", wantDecoded: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			content, decoded := decodeContent(test.content)
			require.Equal(t, test.wantContent, content)
			require.Equal(t, test.wantDecoded, decoded)
		})
	}
}

func TestReceiveStopsWhenQueueIsEmpty(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}, {encoded("m2", "b")}}}
	clock := &fakeClock{}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 5, Interval: time.Second, now: clock.now, sleep: clock.sleep})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, ids(received))
	require.Equal(t, 3, api.receiveN, "空の応答で終了します")
	require.Empty(t, clock.sleeps, "--wait なしでは待ちません")
}

func TestReceiveReturnsEmptyListWhenNoMessages(t *testing.T) {
	received, err := Receive(t.Context(), &fakeAPI{}, ReceiveOptions{Count: 1, Interval: time.Second})
	require.NoError(t, err)
	require.NotNil(t, received, "JSON の [] として出力するため nil にしません")
	require.Empty(t, received)
}

func TestReceiveStopsAtCount(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}, {encoded("m2", "b")}, {encoded("m3", "c")}}}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 2, Interval: time.Second})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, ids(received))
	require.Equal(t, 2, api.receiveN)
}

// TestReceiveKeepsAllMessagesInResponse は、1 回の応答に Count を超えるメッセージが
// 含まれていても、受信済みのメッセージを捨てないことを確認します。
func TestReceiveKeepsAllMessagesInResponse(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a"), encoded("m2", "b")}}}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 1, Interval: time.Second, Delete: true})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, ids(received))
	require.Equal(t, []string{"m1", "m2"}, api.deleted)
	require.Equal(t, 1, api.receiveN)
}

func TestReceiveWaitsForMessages(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{nil, nil, {encoded("m1", "a")}, nil, {encoded("m2", "b")}}}
	clock := &fakeClock{}
	received, err := Receive(t.Context(), api, ReceiveOptions{
		Count: 2, Wait: true, Interval: 3 * time.Second, now: clock.now, sleep: clock.sleep,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, ids(received))
	require.Equal(t, []time.Duration{3 * time.Second, 3 * time.Second, 3 * time.Second}, clock.sleeps)
}

func TestReceiveWaitTimeout(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}}
	clock := &fakeClock{current: time.Unix(1000, 0)}
	received, err := Receive(t.Context(), api, ReceiveOptions{
		Count: 2, Wait: true, WaitTimeout: 5 * time.Second, Interval: 2 * time.Second, now: clock.now, sleep: clock.sleep,
	})
	require.NoError(t, err, "上限を過ぎた場合はエラーにせず、受信済みのメッセージを返します")
	require.Equal(t, []string{"m1"}, ids(received))
	// 0 秒に受信、空の応答のたびに 2 秒待ちます。最後は残りの 1 秒だけ待ち、期限の時点でもう一度受信して終了します。
	require.Equal(t, []time.Duration{2 * time.Second, 2 * time.Second, time.Second}, clock.sleeps)
	require.Equal(t, 5, api.receiveN)
}

// TestReceiveWaitTimeoutShorterThanInterval は、上限が間隔より短くても上限まで待つことを確認します。
func TestReceiveWaitTimeoutShorterThanInterval(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{nil, {encoded("m1", "a")}}}
	clock := &fakeClock{current: time.Unix(1000, 0)}
	received, err := Receive(t.Context(), api, ReceiveOptions{
		Count: 1, Wait: true, WaitTimeout: 500 * time.Millisecond, Interval: time.Second, now: clock.now, sleep: clock.sleep,
	})
	require.NoError(t, err)
	require.Equal(t, []time.Duration{500 * time.Millisecond}, clock.sleeps)
	require.Equal(t, []string{"m1"}, ids(received), "期限の時点で届いていたメッセージを受信します")
}

// TestReceiveWaitTimeoutStopsWhileMessagesKeepArriving は、メッセージが届き続けていても
// 上限を過ぎたら受信を続けないことを確認します。
func TestReceiveWaitTimeoutStopsWhileMessagesKeepArriving(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{nil, {encoded("m1", "a")}, {encoded("m2", "b")}, {encoded("m3", "c")}}}
	clock := &fakeClock{current: time.Unix(1000, 0)}
	received, err := Receive(t.Context(), api, ReceiveOptions{
		Count: 5, Wait: true, WaitTimeout: time.Second, Interval: time.Second, Delete: true, now: clock.now, sleep: clock.sleep,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"m1"}, ids(received))
	require.Equal(t, []string{"m1"}, api.deleted, "受信済みのメッセージは期限を過ぎていても削除します")
	require.Equal(t, 2, api.receiveN)
}

func TestReceiveDeletesMessages(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}, {encoded("m2", "b")}}}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 2, Interval: time.Second, Delete: true})
	require.NoError(t, err)
	require.Equal(t, []string{"m1", "m2"}, api.deleted)
	require.True(t, received[0].Deleted)
	require.True(t, received[1].Deleted)
}

func TestReceiveReturnsMessagesOnDeleteFailure(t *testing.T) {
	api := &fakeAPI{
		receives:    [][]message.Message{{encoded("m1", "a")}, {encoded("m2", "b")}, {encoded("m3", "c")}},
		deleteErrID: "m2",
	}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 3, Interval: time.Second, Delete: true})
	require.ErrorIs(t, err, errFake)
	require.ErrorContains(t, err, "メッセージ m2 の削除に失敗しました")
	require.Equal(t, []string{"m1", "m2"}, ids(received), "受信済みのメッセージは失敗時も返します")
	require.True(t, received[0].Deleted)
	require.False(t, received[1].Deleted)
	require.Equal(t, 2, api.receiveN, "失敗した後は受信を続けません")
}

func TestReceiveReturnsMessagesOnReceiveFailure(t *testing.T) {
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}, receiveErrAt: 2}
	received, err := Receive(t.Context(), api, ReceiveOptions{Count: 2, Interval: time.Second})
	require.ErrorIs(t, err, errFake)
	require.ErrorContains(t, err, "メッセージの受信に失敗しました")
	require.Equal(t, []string{"m1"}, ids(received))
}

func TestReceiveStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	api := &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}}
	received, err := Receive(ctx, api, ReceiveOptions{Count: 1, Interval: time.Second})
	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, received)
	require.Zero(t, api.receiveN)

	// 待機中のキャンセルでは、受信済みのメッセージとエラーを返します。
	api = &fakeAPI{receives: [][]message.Message{{encoded("m1", "a")}}}
	clock := &fakeClock{err: context.Canceled}
	received, err = Receive(t.Context(), api, ReceiveOptions{Count: 2, Wait: true, Interval: time.Second, now: clock.now, sleep: clock.sleep})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"m1"}, ids(received))
}

func TestSleepContext(t *testing.T) {
	require.NoError(t, sleepContext(t.Context(), time.Millisecond))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, sleepContext(ctx, time.Hour), context.Canceled)
}
