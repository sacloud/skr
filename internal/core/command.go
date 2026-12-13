// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package core

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/alecthomas/kong"
)

// Operation は、API を呼び出す 1 つのコマンドの入力です。
// kong のタグを付けたフラグと引数だけを持つ構造体が実装します。
// 実装は kong にも出力処理にも依存せず、テストから直接呼び出せます。
//
// A は API のインターフェース、Req は API へ渡すリクエストの型です。
type Operation[A, Req any] interface {
	// Request は、入力を検証して API リクエストを組み立てます。
	// API を呼び出す前に実行されるため、入力の誤りは認証や通信より先に報告されます。
	Request() (Req, error)
	// Call は API を呼び出し、出力する値を返します。出力しない操作は nil を返します。
	// 整形せずに書き出す値は RawOutput で返します。
	Call(ctx context.Context, api A, request Req) (any, error)
	// 入力の型は、--request の扱いの宣言を 1 つ埋め込みます。
	requestInputDeclaration
}

// Command は、Operation を kong のコマンドとして実行する共通の実装です。
// コマンドごとに Run を書かず、入力の型 Op を指定して使います。
type Command[A, Req any, Op Operation[A, Req]] struct {
	Input Op `embed:""`

	runtime Runtime
	factory func(Op) (A, error)
}

// ErrAPIFactoryNotSet は、API クライアントの構築関数が設定されていないコマンドを実行したときのエラーです。
var ErrAPIFactoryNotSet = errors.New("API クライアントが設定されていません")

// NoRequest は、API へ渡すリクエストを持たない操作の Req です。
type NoRequest struct{}

// RawOutput は、出力の整形を通さずに標準出力へそのまま書き出す値です。
// 復号した平文や、シェルに読み込ませるテキストのように、内容を加工してはならない出力を Call が返すときに使います。
// --output や --query などの出力オプションは適用されません。
type RawOutput []byte

// Bind は、コマンドに CLI の共通処理と API クライアントの構築関数を設定します。
func Bind[A, Req any, Op Operation[A, Req]](command *Command[A, Req, Op], runtime Runtime, factory func() (A, error)) {
	command.runtime = runtime
	if factory != nil {
		command.factory = func(Op) (A, error) { return factory() }
	}
}

// BindWithInput は Bind と同じ設定をします。API クライアントの構築に入力の値を使う場合に使います。
// 対象のキュー名のように、入力で API の接続先が決まる操作が該当します。
func BindWithInput[A, Req any, Op Operation[A, Req]](command *Command[A, Req, Op], runtime Runtime, factory func(Op) (A, error)) {
	command.runtime = runtime
	command.factory = factory
}

// Run は、入力からリクエストを組み立て、API を呼び出し、結果を出力します。
func (c *Command[A, Req, Op]) Run(ctx *kong.Context) error {
	// 標準入力を読み込んだ項目の記録は、コマンドの実行ごとに始めます。
	resetStdinClaims()
	request, err := c.Input.Request()
	if err != nil {
		return err
	}
	if _, ok := any(c.Input).(interface{ textOutput() }); ok && c.runtime.RejectQuery != nil {
		if err := c.runtime.RejectQuery(ctx); err != nil {
			return err
		}
	}
	if err := c.runtime.PrepareOutput(ctx); err != nil {
		return err
	}
	if c.factory == nil {
		return ErrAPIFactoryNotSet
	}
	api, err := c.factory(c.Input)
	if err != nil {
		return err
	}
	// 割り込みシグナルで context をキャンセルし、API 呼び出しや反映待ちを中断できるようにします
	callCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// キャンセル後はシグナルの既定の動作に戻し、2 回目の割り込みでプロセスを終了できるようにします
	context.AfterFunc(callCtx, stop)
	result, err := c.Input.Call(WithConsole(callCtx, c.console(callCtx, ctx)), api, request)
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	if raw, ok := result.(RawOutput); ok {
		_, err := ctx.Stdout.Write(raw)
		return err
	}
	return c.runtime.Output(ctx, result)
}

// console は、Call に渡す Console を組み立てます。
func (c *Command[A, Req, Op]) console(callCtx context.Context, ctx *kong.Context) Console {
	stdin := c.runtime.Stdin
	stdinIsTerminal := false
	if stdin == nil {
		stdin = Stdin
		stdinIsTerminal = isTerminal(os.Stdin)
	}
	stdoutIsTerminal := false
	var stdout, stderr io.Writer = io.Discard, io.Discard
	if ctx.Kong != nil {
		if file, ok := ctx.Stdout.(*os.File); ok && file == os.Stdout {
			stdoutIsTerminal = isTerminal(os.Stdout)
		}
		stdout = ctx.Stdout
		stderr = ctx.Stderr
	}
	return Console{
		Stdin:            newCancelableReader(callCtx, stdin),
		Stdout:           stdout,
		Stderr:           stderr,
		StdinIsTerminal:  stdinIsTerminal,
		StdoutIsTerminal: stdoutIsTerminal,
		Emit:             func(value any) error { return c.runtime.Output(ctx, value) },
	}
}
