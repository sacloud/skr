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
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
)

// Runtime は CLI 側から注入する出力処理の集合です。
type Runtime struct {
	ValidateOutput func(*kong.Context) error
	WriteOutput    func(*kong.Context, any) error
}

// MessageAPIFactory はキュー名と API キーのファイルから MessageAPI を構築します。
type MessageAPIFactory func(queueName, apiKeyFile string) (MessageAPI, error)

func (r Runtime) validateOutput(kongCtx *kong.Context) error {
	if r.ValidateOutput == nil {
		return fmt.Errorf("API 出力処理が設定されていません")
	}
	return r.ValidateOutput(kongCtx)
}

func (r Runtime) writeOutput(kongCtx *kong.Context, value any) error {
	if r.WriteOutput == nil {
		return fmt.Errorf("API 出力処理が設定されていません")
	}
	return r.WriteOutput(kongCtx, value)
}

// commandContext はコマンド専用の実行境界を作ります。割り込みシグナルで
// context がキャンセルされるため、受信の繰り返しを中断できます。
func commandContext() (context.Context, func()) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Commands は skr simplemq 配下のコマンド群です。
type Commands struct {
	Send    SendCommand    `cmd:"" name:"send" help:"キューへメッセージを送信します。本文は Base64 にエンコードして送信するため、任意の文字列やバイト列を指定できます。本文は位置引数、または --content-file (ファイルまたは標準入力) で指定します。--each-line と --each-json は入力を 1 件読み取るたびに送信するため、パイプから流れてくる入力を逐次送信できます。1 件を送信するたびに、メッセージの ID と時刻を JSON オブジェクトで出力します。送信できない本文や送信の失敗があると、その時点でエラー終了し、残りは送信しません。例: skr simplemq send --queue-name my-queue --api-key-file simplemq.key 'Hello, SimpleMQ'"`
	Receive ReceiveCommand `cmd:"" name:"receive" help:"キューからメッセージを受信します。本文の Base64 をデコードし、時刻を日時の形式にして JSON 配列で出力します。--count で受信する件数、--wait でメッセージが届くまで待つ動作、--delete で受信後の削除を指定します。受信したメッセージは、削除しない限り可視性タイムアウトの経過後に再び配信されます。例: skr simplemq receive --queue-name my-queue --api-key-file simplemq.key --delete"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime Runtime, factory MessageAPIFactory) Commands {
	return Commands{
		Send:    SendCommand{factory: factory, runtime: runtime, stdin: os.Stdin},
		Receive: ReceiveCommand{factory: factory, runtime: runtime},
	}
}

// queueFlags は send と receive に共通するフラグです。
type queueFlags struct {
	QueueName  string `flag:"" name:"queue-name" required:"" placeholder:"NAME" help:"必須: 対象のキュー名。"`
	APIKeyFile string `flag:"" name:"api-key-file" required:"" placeholder:"FILE|-" help:"必須: キューの API キーのファイル。- の場合は標準入力から読み込みます。キーを直接引数に指定することはできません。"`
}

func newAPI(factory MessageAPIFactory, flags queueFlags) (MessageAPI, error) {
	if factory == nil {
		return nil, fmt.Errorf("API クライアントが設定されていません")
	}
	return factory(flags.QueueName, flags.APIKeyFile)
}

// SendCommand はメッセージを送信します。
type SendCommand struct {
	queueFlags
	ContentFile string `flag:"" name:"content-file" placeholder:"FILE|-" help:"メッセージ本文のファイル。- の場合は標準入力から読み込みます。位置引数の CONTENT とは併用できません。内容は前後の空白や改行を含めてそのまま送信します。"`
	EachLine    bool   `flag:"" name:"each-line" help:"--content-file の 1 行を 1 件のメッセージとして、読み取るたびに送信します。空行は送信しません。--each-json とは併用できません。"`
	EachJSON    bool   `flag:"" name:"each-json" help:"--content-file に並んだ JSON 値を、1 値ごとに 1 件のメッセージとして、読み取るたびに送信します。--each-line とは併用できません。"`
	Content     string `arg:"" name:"content" optional:"" help:"メッセージ本文。--content-file とは併用できません。"`

	factory MessageAPIFactory
	runtime Runtime
	stdin   io.Reader
}

// input は入力の指定を検証し、メッセージ本文の入力と分割方法を返します。
// 返された close は、入力を使い終えたあとに呼び出します。
func (c *SendCommand) input() (r io.Reader, mode SplitMode, closeInput func(), err error) {
	closeInput = func() {}
	switch {
	case c.EachLine && c.EachJSON:
		return nil, mode, closeInput, fmt.Errorf("--each-line と --each-json は併用できません")
	case c.EachLine:
		mode = SplitLines
	case c.EachJSON:
		mode = SplitJSON
	}
	if c.ContentFile == "" {
		if mode != SplitNone {
			return nil, mode, closeInput, fmt.Errorf("--each-line と --each-json は --content-file と組み合わせて指定してください")
		}
		if c.Content == "" {
			return nil, mode, closeInput, fmt.Errorf("メッセージ本文を位置引数または --content-file で指定してください")
		}
		return strings.NewReader(c.Content), mode, closeInput, nil
	}
	if c.Content != "" {
		return nil, mode, closeInput, fmt.Errorf("位置引数のメッセージ本文と --content-file は併用できません")
	}
	if c.ContentFile != "-" {
		file, err := os.Open(c.ContentFile)
		if err != nil {
			return nil, mode, closeInput, fmt.Errorf("メッセージ本文のファイルを読み込めません: %w", err)
		}
		return file, mode, func() { _ = file.Close() }, nil
	}
	if c.APIKeyFile == "-" {
		return nil, mode, closeInput, fmt.Errorf("--api-key-file と --content-file の両方に標準入力 (-) は指定できません")
	}
	return c.stdin, mode, closeInput, nil
}

func (c *SendCommand) Run(kongCtx *kong.Context) error {
	if err := c.runtime.validateOutput(kongCtx); err != nil {
		return err
	}
	input, mode, closeInput, err := c.input()
	if err != nil {
		return err
	}
	defer closeInput()
	api, err := newAPI(c.factory, c.queueFlags)
	if err != nil {
		return err
	}
	// 割り込みシグナルは捕捉しません。標準入力の読み取りを待っているあいだは context の
	// キャンセルで中断できないため、シグナルの既定の動作でプロセスを終了させます。
	// 1 件を送信するたびに結果を出力するため、中断までに送信した分は出力済みです。
	return Send(context.Background(), api, Contents(input, mode), func(sent SentMessage) error {
		return c.runtime.writeOutput(kongCtx, sent)
	})
}

// ReceiveCommand はメッセージを受信します。
type ReceiveCommand struct {
	queueFlags
	Count       int           `flag:"" name:"count" default:"1" help:"受信するメッセージの件数。この件数に達すると終了します。--wait を指定しない場合は、メッセージがなくなった時点でも終了します。"`
	Wait        bool          `flag:"" name:"wait" help:"メッセージがないときに、--count の件数に達するまで受信を繰り返します。省略時は、メッセージがなければすぐに終了します。"`
	WaitTimeout time.Duration `flag:"" name:"wait-timeout" placeholder:"DURATION" help:"--wait で待つ時間の上限 (例: 30s、5m)。上限を過ぎると、それまでに受信したメッセージを出力して終了します。進行中の受信と削除は上限で打ち切りません。省略時は上限なしで待ちます。"`
	Interval    time.Duration `flag:"" name:"interval" default:"1s" placeholder:"DURATION" help:"--wait でメッセージがないときに、次の受信まで空ける時間。"`
	Delete      bool          `flag:"" name:"delete" help:"受信したメッセージをキューから削除します。省略時は削除せず、可視性タイムアウトの経過後に再び配信されます。"`

	factory MessageAPIFactory
	runtime Runtime
}

func (c *ReceiveCommand) options() (ReceiveOptions, error) {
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

func (c *ReceiveCommand) Run(kongCtx *kong.Context) error {
	if err := c.runtime.validateOutput(kongCtx); err != nil {
		return err
	}
	opts, err := c.options()
	if err != nil {
		return err
	}
	api, err := newAPI(c.factory, c.queueFlags)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext()
	defer cancel()
	received, receiveErr := Receive(ctx, api, opts)
	// 途中で失敗した場合も、受信済みのメッセージを出力してからエラーを返します。
	if receiveErr == nil || len(received) > 0 {
		if err := c.runtime.writeOutput(kongCtx, received); err != nil && receiveErr == nil {
			return err
		}
	}
	return receiveErr
}
