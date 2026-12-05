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
	"iter"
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

// Contents は入力を mode に従って分割し、メッセージ本文を 1 件ずつ返します。
// SplitLines と SplitJSON では、入力を最後まで読まずに 1 件を読み取るたびに返すため、
// パイプから流れてくる入力を逐次処理できます。読み取りや解析に失敗した場合、および
// 入力を最後まで読んで本文が 1 件もなかった場合は、エラーを返して終了します。
// エラーメッセージには入力の内容を含めません。
func Contents(r io.Reader, mode SplitMode) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		count := 0
		emit := func(content []byte) bool {
			count++
			return yield(content, nil)
		}
		switch mode {
		case SplitLines:
			scanner := bufio.NewScanner(r)
			scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
			for scanner.Scan() {
				line := scanner.Bytes()
				if len(line) == 0 {
					continue
				}
				if !emit(append([]byte(nil), line...)) {
					return
				}
			}
			if err := scanner.Err(); err != nil {
				if errors.Is(err, bufio.ErrTooLong) {
					yield(nil, fmt.Errorf("%d 件目の行が長すぎます", count+1))
					return
				}
				yield(nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err))
				return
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
						yield(nil, fmt.Errorf("%d 件目の JSON 値を解析できません", count+1))
						return
					}
					yield(nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err))
					return
				}
				if !emit([]byte(raw)) {
					return
				}
			}
		default:
			data, err := io.ReadAll(r)
			if err != nil {
				yield(nil, fmt.Errorf("メッセージ本文の読み込みに失敗しました: %w", err))
				return
			}
			if len(data) > 0 && !emit(data) {
				return
			}
		}
		if count == 0 {
			yield(nil, fmt.Errorf("送信するメッセージ本文が空です"))
		}
	}
}

// Send は contents から本文を 1 件ずつ取り出し、Base64 にエンコードして送信します。
// 1 件を送信するたびに emit を呼びます。本文の取り出し、検証、送信、emit のいずれかに
// 失敗した時点でエラーを返して終了し、残りの本文は処理しません。それまでに送信した
// メッセージは送信済みのままです。
// エンコードした本文は、送信の前に API の定義 (長さの上限など) に照らして検証します。
// エラーメッセージには本文を含めません。
func Send(ctx context.Context, api MessageAPI, contents iter.Seq2[[]byte, error], emit func(SentMessage) error) error {
	index := 0
	for content, err := range contents {
		if err != nil {
			return err
		}
		index++
		if err := ctx.Err(); err != nil {
			return err
		}
		text := base64.StdEncoding.EncodeToString(content)
		// Base64 の本文は文字種の制約を満たすため、ここで失敗するのは長さの超過です。
		if err := message.MessageContent(text).Validate(); err != nil {
			return fmt.Errorf("%d 件目のメッセージ本文が長すぎます (Base64 にエンコードした後の長さ: %d 文字)", index, len(text))
		}
		result, err := api.Send(ctx, text)
		if err != nil {
			return fmt.Errorf("%d 件目のメッセージの送信に失敗しました: %w", index, err)
		}
		if result == nil {
			return fmt.Errorf("%d 件目のメッセージの送信結果が空です", index)
		}
		if err := emit(SentMessage{
			ID:        string(result.ID),
			CreatedAt: time.UnixMilli(result.CreatedAt),
			UpdatedAt: time.UnixMilli(result.UpdatedAt),
			ExpiresAt: time.UnixMilli(result.ExpiresAt),
		}); err != nil {
			return err
		}
	}
	return nil
}
