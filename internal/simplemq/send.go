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

// Package simplemq は SimpleMQ の高レベルコマンド (skr simplemq) を提供します。
package simplemq

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/message"
)

// MessageAPI はキューのメッセージを操作する API です。
type MessageAPI interface {
	Send(ctx context.Context, content string) (*message.NewMessage, error)
	Receive(ctx context.Context) ([]message.Message, error)
	Delete(ctx context.Context, messageID string) error
}

// SentMessage は送信したメッセージ 1 件分の出力です。
type SentMessage struct {
	ID        string
	CreatedAt time.Time
	UpdatedAt time.Time
	ExpiresAt time.Time
}

// SplitMode は入力を複数のメッセージに分割する方法です。
type SplitMode int

const (
	// SplitNone は入力全体を 1 件のメッセージにします。
	SplitNone SplitMode = iota
	// SplitLines は 1 行を 1 件のメッセージにします。空行は送信しません。
	SplitLines
	// SplitJSON は連続した JSON 値を 1 値ごとに 1 件のメッセージにします。
	SplitJSON
)

// maxLineBytes は SplitLines で扱える 1 行の最大バイト数です。
const maxLineBytes = 1024 * 1024

// SplitContents は入力を mode に従ってメッセージ本文の列に分割します。
// 分割結果が 0 件、または本文が空の場合はエラーにします。
// エラーメッセージには入力の内容を含めません。
func SplitContents(r io.Reader, mode SplitMode) ([][]byte, error) {
	var contents [][]byte
	switch mode {
	case SplitLines:
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
		for scanner.Scan() {
			line := scanner.Bytes()
			if len(line) == 0 {
				continue
			}
			contents = append(contents, append([]byte(nil), line...))
		}
		if err := scanner.Err(); err != nil {
			if errors.Is(err, bufio.ErrTooLong) {
				return nil, fmt.Errorf("1 行が長すぎます")
			}
			return nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err)
		}
	case SplitJSON:
		decoder := json.NewDecoder(r)
		for {
			var raw json.RawMessage
			err := decoder.Decode(&raw)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				var syntaxErr *json.SyntaxError
				if errors.As(err, &syntaxErr) || errors.Is(err, io.ErrUnexpectedEOF) {
					return nil, fmt.Errorf("%d 件目の JSON 値を解析できません", len(contents)+1)
				}
				return nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err)
			}
			contents = append(contents, []byte(raw))
		}
	default:
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err)
		}
		if len(data) > 0 {
			contents = append(contents, data)
		}
	}
	if len(contents) == 0 {
		return nil, fmt.Errorf("送信するメッセージ本文が空です")
	}
	return contents, nil
}

// Send は contents を Base64 にエンコードして順に送信します。
// 送信を始める前に、エンコードした本文すべてを API の定義 (長さの上限など) に照らして
// 検証します。検証に失敗した場合は 1 件も送信しません。
// 途中で送信に失敗した場合は、それまでに送信できたメッセージとエラーを返します。
// エラーメッセージには本文を含めません。
func Send(ctx context.Context, api MessageAPI, contents [][]byte) ([]SentMessage, error) {
	encoded := make([]string, 0, len(contents))
	for i, content := range contents {
		text := base64.StdEncoding.EncodeToString(content)
		// Base64 の本文は文字種の制約を満たすため、ここで失敗するのは長さの超過です。
		if err := message.MessageContent(text).Validate(); err != nil {
			return nil, fmt.Errorf("%d 件目のメッセージ本文が長すぎます (Base64 にエンコードした後の長さ: %d 文字)", i+1, len(text))
		}
		encoded = append(encoded, text)
	}
	sent := make([]SentMessage, 0, len(contents))
	for i, text := range encoded {
		result, err := api.Send(ctx, text)
		if err != nil {
			return sent, fmt.Errorf("%d 件目のメッセージの送信に失敗しました: %w", i+1, err)
		}
		if result == nil {
			return sent, fmt.Errorf("%d 件目のメッセージの送信結果が空です", i+1)
		}
		sent = append(sent, SentMessage{
			ID:        string(result.ID),
			CreatedAt: time.UnixMilli(result.CreatedAt),
			UpdatedAt: time.UnixMilli(result.UpdatedAt),
			ExpiresAt: time.UnixMilli(result.ExpiresAt),
		})
	}
	return sent, nil
}
