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
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sacloud/skr/internal/core"
)

// MessageAPIFactory はキュー名と API キーのファイルから MessageAPI を構築します。
type MessageAPIFactory func(queueName, apiKeyFile string) (MessageAPI, error)

// Commands は skr simplemq 配下のコマンド群です。
type Commands struct {
	Send    core.Command[MessageAPI, sendRequest, SendInput]       `cmd:"" name:"send" help:"キューへメッセージを送信します。本文は Base64 にエンコードして送信するため、任意の文字列やバイト列を指定できます。本文は位置引数、または --content-file (ファイルまたは標準入力) で指定します。--each-line と --each-json は入力を 1 件読み取るたびに送信するため、パイプから流れてくる入力を逐次送信できます。1 件を送信するたびに、メッセージの ID と時刻を JSON オブジェクトで出力します。送信できない本文や送信の失敗があると、その時点でエラー終了し、残りは送信しません。例: skr simplemq send --queue-name my-queue --api-key-file simplemq.key 'Hello, SimpleMQ'"`
	Receive core.Command[MessageAPI, ReceiveOptions, ReceiveInput] `cmd:"" name:"receive" help:"キューからメッセージを受信します。本文の Base64 をデコードし、時刻を日時の形式にして JSON 配列で出力します。--count で受信する件数、--wait でメッセージが届くまで待つ動作、--delete で受信後の削除を指定します。受信したメッセージは、削除しない限り可視性タイムアウトの経過後に再び配信されます。例: skr simplemq receive --queue-name my-queue --api-key-file simplemq.key --delete"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory MessageAPIFactory) Commands {
	var commands Commands
	core.BindWithInput(&commands.Send, runtime, func(in SendInput) (MessageAPI, error) {
		return newAPI(factory, in.queueFlags)
	})
	core.BindWithInput(&commands.Receive, runtime, func(in ReceiveInput) (MessageAPI, error) {
		return newAPI(factory, in.queueFlags)
	})
	return commands
}

// queueFlags は send と receive に共通するフラグです。
type queueFlags struct {
	QueueName  string `flag:"" name:"queue-name" required:"" placeholder:"NAME" help:"必須: 対象のキュー名。"`
	APIKeyFile string `flag:"" name:"api-key-file" required:"" placeholder:"FILE|-" help:"必須: キューの API キーのファイル。- の場合は標準入力から読み込みます。キーを直接引数に指定することはできません。"`
}

func newAPI(factory MessageAPIFactory, flags queueFlags) (MessageAPI, error) {
	if factory == nil {
		return nil, core.ErrAPIFactoryNotSet
	}
	return factory(flags.QueueName, flags.APIKeyFile)
}

// SendInput はメッセージを送信する入力です。
type SendInput struct {
	core.NoRequestJSON
	queueFlags
	ContentFile string `flag:"" name:"content-file" placeholder:"FILE|-" help:"メッセージ本文のファイル。- の場合は標準入力から読み込みます。位置引数の CONTENT とは併用できません。内容は前後の空白や改行を含めてそのまま送信します。"`
	EachLine    bool   `flag:"" name:"each-line" help:"--content-file の 1 行を 1 件のメッセージとして、読み取るたびに送信します。空行は送信しません。--each-json とは併用できません。"`
	EachJSON    bool   `flag:"" name:"each-json" help:"--content-file に並んだ JSON 値を、1 値ごとに 1 件のメッセージとして、読み取るたびに送信します。--each-line とは併用できません。"`
	Content     string `arg:"" name:"content" optional:"" help:"メッセージ本文。--content-file とは併用できません。"`
}

// sendRequest は、メッセージ本文の入力元と分割方法です。
type sendRequest struct {
	// content は位置引数で指定した本文です。contentFile が空のときに使います。
	content string
	// contentFile は本文のファイルです。- の場合は標準入力から読み込みます。
	contentFile string
	mode        SplitMode
}

// Request は入力の指定を検証し、メッセージ本文の入力元と分割方法を返します。
func (in SendInput) Request() (sendRequest, error) {
	request := sendRequest{content: in.Content, contentFile: in.ContentFile}
	switch {
	case in.EachLine && in.EachJSON:
		return sendRequest{}, fmt.Errorf("--each-line と --each-json は併用できません")
	case in.EachLine:
		request.mode = SplitLines
	case in.EachJSON:
		request.mode = SplitJSON
	}
	if in.ContentFile == "" {
		if request.mode != SplitNone {
			return sendRequest{}, fmt.Errorf("--each-line と --each-json は --content-file と組み合わせて指定してください")
		}
		if in.Content == "" {
			return sendRequest{}, fmt.Errorf("メッセージ本文を位置引数または --content-file で指定してください")
		}
		return request, nil
	}
	if in.Content != "" {
		return sendRequest{}, fmt.Errorf("位置引数のメッセージ本文と --content-file は併用できません")
	}
	if in.ContentFile == "-" && in.APIKeyFile == "-" {
		return sendRequest{}, fmt.Errorf("--api-key-file と --content-file の両方に標準入力 (-) は指定できません")
	}
	return request, nil
}

// Call は本文を読み取りながら送信し、1 件を送信するたびに結果を出力します。
// 途中で失敗した場合も、それまでに送信した分は出力済みです。
func (in SendInput) Call(ctx context.Context, api MessageAPI, request sendRequest) (any, error) {
	console := core.ConsoleFrom(ctx)
	var input io.Reader
	switch request.contentFile {
	case "":
		input = strings.NewReader(request.content)
	case "-":
		if err := core.ClaimStdin(console.Stdin, "--content-file"); err != nil {
			return nil, err
		}
		input = console.Stdin
	default:
		file, err := os.Open(request.contentFile)
		if err != nil {
			return nil, fmt.Errorf("メッセージ本文のファイルを読み込めません: %w", err)
		}
		defer func() { _ = file.Close() }()
		// FIFO やプロセス置換のパイプでは、入力が届くまで読み込みが戻りません。
		// 割り込みで打ち切れるよう、context に連動させます。
		input = core.CancelableReader(ctx, file)
	}
	return nil, Send(ctx, api, Contents(input, request.mode), func(sent SentMessage) error {
		return console.Emit(sent)
	})
}

// ReceiveInput はメッセージを受信する入力です。
type ReceiveInput struct {
	core.NoRequestJSON
	queueFlags
	Count       int           `flag:"" name:"count" default:"1" help:"受信するメッセージの件数。この件数に達すると終了します。--wait を指定しない場合は、メッセージがなくなった時点でも終了します。"`
	Wait        bool          `flag:"" name:"wait" help:"メッセージがないときに、--count の件数に達するまで受信を繰り返します。省略時は、メッセージがなければすぐに終了します。"`
	WaitTimeout time.Duration `flag:"" name:"wait-timeout" placeholder:"DURATION" help:"--wait で待つ時間の上限 (例: 30s、5m)。上限を過ぎると、それまでに受信したメッセージを出力して終了します。進行中の受信と削除は上限で打ち切りません。省略時は上限なしで待ちます。"`
	Interval    time.Duration `flag:"" name:"interval" default:"1s" placeholder:"DURATION" help:"--wait でメッセージがないときに、次の受信まで空ける時間。"`
	Delete      bool          `flag:"" name:"delete" help:"受信したメッセージをキューから削除します。省略時は削除せず、可視性タイムアウトの経過後に再び配信されます。"`
}

// Request は入力を検証し、受信の条件を返します。
func (c ReceiveInput) Request() (ReceiveOptions, error) {
	if c.Count < 1 {
		return ReceiveOptions{}, fmt.Errorf("--count は 1 以上で指定してください")
	}
	if c.Interval <= 0 {
		return ReceiveOptions{}, fmt.Errorf("--interval は 0 より大きい時間で指定してください")
	}
	if c.WaitTimeout < 0 {
		return ReceiveOptions{}, fmt.Errorf("--wait-timeout は 0 以上の時間で指定してください")
	}
	if c.WaitTimeout > 0 && !c.Wait {
		return ReceiveOptions{}, fmt.Errorf("--wait-timeout は --wait と組み合わせて指定してください")
	}
	return ReceiveOptions{
		Count:       c.Count,
		Wait:        c.Wait,
		WaitTimeout: c.WaitTimeout,
		Interval:    c.Interval,
		Delete:      c.Delete,
	}, nil
}

// Call はメッセージを受信して出力します。
// 途中で失敗した場合も、受信済みのメッセージを出力してからエラーを返します。
// 出力しないと、受信済みのメッセージが可視性タイムアウトまで処理されなくなるためです。
func (c ReceiveInput) Call(ctx context.Context, api MessageAPI, opts ReceiveOptions) (any, error) {
	received, receiveErr := Receive(ctx, api, opts)
	if receiveErr == nil || len(received) > 0 {
		if err := core.ConsoleFrom(ctx).Emit(received); err != nil && receiveErr == nil {
			return nil, err
		}
	}
	return nil, receiveErr
}
