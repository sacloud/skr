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
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Console は、コマンドが利用者とやり取りする経路です。
// 確認プロンプト、標準エラーへの案内、結果の逐次出力のように、
// 「結果を 1 つ返して終わる」形に収まらない操作が Call の中で使います。
//
// 入力の型は標準入力・標準出力・標準エラーを直接参照しません。
// ConsoleFrom で取り出した Console を通すことで、テストから差し替えられます。
type Console struct {
	// Stdin は、確認への応答やメッセージ本文の読み込み元です。
	// 割り込みシグナルを受けると、読み込みは context のエラーを返します。
	Stdin io.Reader
	// Stdout は、出力の整形を通さずに標準出力へ逐次書き出す出力先です。
	// 応答本文を読み込みながら書き出す操作のように、結果を RawOutput にまとめて返せない操作が使います。
	// --output や --query などの出力オプションは適用されません。
	Stdout io.Writer
	// Stderr は、案内や確認プロンプトの表示先です。コマンドの結果は書き込みません。
	Stderr io.Writer
	// StdinIsTerminal は、標準入力が端末かどうかです。確認への応答を読めるかの判定に使います。
	StdinIsTerminal bool
	// StdoutIsTerminal は、標準出力が端末かどうかです。色付けの判定に使います。
	StdoutIsTerminal bool
	// Emit は、値を 1 件ずつ出力します。出力の整形 (--output、--query) が適用されます。
	// 処理の途中で結果を出力する操作と、失敗しても途中までの結果を出力する操作が使います。
	// Emit で出力した操作は、Call の結果として nil を返します。
	Emit func(value any) error
}

type consoleKey struct{}

// WithConsole は、Console を設定した context を返します。
// 共通の実行処理が Call に渡す context に設定します。テストでは、差し替えた Console を設定します。
func WithConsole(ctx context.Context, console Console) context.Context {
	return context.WithValue(ctx, consoleKey{}, console)
}

// ConsoleFrom は、context に設定された Console を返します。
// 設定されていない項目は、何も読めない入力、書き込みを捨てる出力として扱います。
func ConsoleFrom(ctx context.Context) Console {
	console, _ := ctx.Value(consoleKey{}).(Console)
	if console.Stdin == nil {
		console.Stdin = strings.NewReader("")
	}
	if console.Stdout == nil {
		console.Stdout = io.Discard
	}
	if console.Stderr == nil {
		console.Stderr = io.Discard
	}
	if console.Emit == nil {
		console.Emit = func(any) error { return nil }
	}
	return console
}

// TextOutput は、結果を JSON ではないテキストで出力する操作の宣言です。入力の型に埋め込みます。
// 宣言した操作では、--query と --query-raw の指定をエラーにします。
// 指定を黙って無視すると、利用者の意図と異なる出力になるためです。
type TextOutput struct{}

func (TextOutput) textOutput() {}

// isTerminal は、ファイルが端末かどうかを返します。
// /dev/null のような端末でないキャラクタデバイスを、端末と誤って判定しません。
func isTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}

// CancelableReader は、context がキャンセルされると読み込みを打ち切る Reader を返します。
// パイプや FIFO のように、入力が届くまで読み込みが戻らない入力元に使います。
// Console の Stdin には適用済みです。
func CancelableReader(ctx context.Context, reader io.Reader) io.Reader {
	return newCancelableReader(ctx, reader)
}

// cancelableReader は、context がキャンセルされると読み込みを打ち切る Reader です。
// 標準入力の読み込みは途中で中断できないため、読み込みを別の goroutine で行い、
// キャンセルされたら結果を待たずにエラーを返します。
type cancelableReader struct {
	ctx     context.Context
	reader  io.Reader
	results chan readResult
	pending bool
}

type readResult struct {
	data []byte
	err  error
}

func newCancelableReader(ctx context.Context, reader io.Reader) *cancelableReader {
	return &cancelableReader{ctx: ctx, reader: reader, results: make(chan readResult, 1)}
}

func (r *cancelableReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if !r.pending {
		r.pending = true
		size := len(p)
		go func() {
			buffer := make([]byte, size)
			n, err := r.reader.Read(buffer)
			r.results <- readResult{data: buffer[:n], err: err}
		}()
	}
	select {
	case result := <-r.results:
		r.pending = false
		return copy(p, result.data), result.err
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	}
}
