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
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
)

// ReceivedMessage は受信したメッセージ 1 件分の出力です。
type ReceivedMessage struct {
	ID string
	// Content はメッセージ本文です。Decoded が true の場合は Base64 をデコードした本文、
	// false の場合は API が返した本文そのままです。
	Content string
	// Decoded は Content が Base64 をデコードした本文かどうかです。
	Decoded bool
	// Deleted は受信後にメッセージを削除したかどうかです。
	Deleted             bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
	ExpiresAt           time.Time
	AcquiredAt          time.Time
	VisibilityTimeoutAt time.Time
}

// decodeContent は Base64 の本文をデコードします。Base64 として解釈できない本文と、
// デコード結果が UTF-8 の文字列でない本文は、デコードせずそのまま返します。
func decodeContent(content string) (string, bool) {
	decoded, err := base64.StdEncoding.DecodeString(content)
	if err != nil || !utf8.Valid(decoded) {
		return content, false
	}
	return string(decoded), true
}

func convertMessage(msg message.Message) ReceivedMessage {
	content, decoded := decodeContent(string(msg.Content))
	return ReceivedMessage{
		ID:                  string(msg.ID),
		Content:             content,
		Decoded:             decoded,
		CreatedAt:           time.UnixMilli(msg.CreatedAt),
		UpdatedAt:           time.UnixMilli(msg.UpdatedAt),
		ExpiresAt:           time.UnixMilli(msg.ExpiresAt),
		AcquiredAt:          time.UnixMilli(msg.AcquiredAt),
		VisibilityTimeoutAt: time.UnixMilli(msg.VisibilityTimeoutAt),
	}
}

// ReceiveOptions は Receive の動作を指定します。
type ReceiveOptions struct {
	// Count は受信するメッセージの件数です。この件数に達すると受信を終了します。
	Count int
	// Wait が true の場合、メッセージがないときに Interval を空けて受信を繰り返します。
	Wait bool
	// WaitTimeout は Wait が true の場合に待つ時間の上限です。0 は上限なしです。
	WaitTimeout time.Duration
	// Interval はメッセージがないときに次の受信まで空ける時間です。
	Interval time.Duration
	// Delete が true の場合、受信したメッセージを削除します。
	Delete bool

	// now と sleep はテストで差し替えます。nil の場合は実時間を使います。
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Receive はメッセージを受信します。受信したメッセージが Count 件に達するか、
// メッセージがなくなると終了します。Wait が true の場合は、メッセージがなくても
// Count 件に達するか WaitTimeout が過ぎるまで受信を繰り返します。WaitTimeout が過ぎた場合は、
// エラーにせず受信済みのメッセージを返します。
// 途中で失敗した場合は、それまでに受信したメッセージとエラーを返します。
// 受信済みのメッセージは可視性タイムアウトまで再配信されないため、呼び出し元は
// エラーの場合も返されたメッセージを出力してください。
func Receive(ctx context.Context, api MessageAPI, opts ReceiveOptions) ([]ReceivedMessage, error) {
	now, sleep := opts.now, opts.sleep
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = sleepContext
	}
	var deadline time.Time
	if opts.Wait && opts.WaitTimeout > 0 {
		deadline = now().Add(opts.WaitTimeout)
	}

	// expired は、メッセージを受信できた後に期限を過ぎているかを判定します。
	// 進行中の受信と削除は期限で打ち切りません。応答を受け取る前に通信を打ち切ると、
	// 配信済みのメッセージを出力できないまま可視性タイムアウトに入るためです。
	expired := func() bool {
		return !deadline.IsZero() && !now().Before(deadline)
	}

	received := []ReceivedMessage{}
	for len(received) < opts.Count {
		if err := ctx.Err(); err != nil {
			return received, err
		}
		messages, err := api.Receive(ctx)
		if err != nil {
			return received, fmt.Errorf("メッセージの受信に失敗しました: %w", err)
		}
		if len(messages) == 0 {
			if !opts.Wait {
				break
			}
			// 期限がある場合は残り時間までしか待たず、期限の時点でもう一度だけ受信します。
			wait := opts.Interval
			if !deadline.IsZero() {
				remaining := deadline.Sub(now())
				if remaining <= 0 {
					break
				}
				wait = min(wait, remaining)
			}
			if err := sleep(ctx, wait); err != nil {
				return received, err
			}
			continue
		}
		// 1 回の応答に含まれるメッセージは、Count を超えてもすべて結果に含めます。
		// 受信済みのメッセージを捨てると、可視性タイムアウトまで誰も処理できなくなるためです。
		first := len(received)
		for _, msg := range messages {
			received = append(received, convertMessage(msg))
		}
		for i := first; opts.Delete && i < len(received); i++ {
			if err := api.Delete(ctx, received[i].ID); err != nil {
				return received, fmt.Errorf("メッセージ %s の削除に失敗しました: %w", received[i].ID, err)
			}
			received[i].Deleted = true
		}
		if expired() {
			break
		}
	}
	return received, nil
}
