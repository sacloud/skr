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

// Package core は、ドメインごとのコマンド package と internal/cli が共有する型を定義します。
// コマンド package は internal/cli に依存せず、この package の型を通じて CLI の共通処理を受け取ります。
package core

import (
	"fmt"

	"github.com/alecthomas/kong"
)

// Runtime は、コマンドが CLI から受け取る共通処理です。
// すべてのコマンド package が同じ型を使い、internal/cli が値を 1 か所で組み立てます。
type Runtime struct {
	// DecodeRequest は --request の値 (インライン JSON、@path、-) を destination へデコードします。
	DecodeRequest func(input string, destination any) error
	// DecodeProtectedRequest は秘密情報を含む可能性があるリクエストをデコードします。
	// @path または - (標準入力) だけを受け付け、インラインの値を拒否します。
	DecodeProtectedRequest func(input string, destination any) error
	// ValidateOutput は API を呼び出す前に、出力の指定 (--query など) を検証します。
	ValidateOutput func(ctx *kong.Context) error
	// WriteOutput は結果を出力します。
	WriteOutput func(ctx *kong.Context, value any) error
}

// WithDecodeRequest は、DecodeRequest をドメイン固有の decoder に差し替えた Runtime を返します。
func (r Runtime) WithDecodeRequest(decode func(input string, destination any) error) Runtime {
	r.DecodeRequest = decode
	return r
}

// Decode は --request の値を destination へデコードします。
func (r Runtime) Decode(input string, destination any) error {
	if r.DecodeRequest == nil {
		return fmt.Errorf("API リクエスト処理が設定されていません")
	}
	return r.DecodeRequest(input, destination)
}

// PrepareOutput は API を呼び出す前に出力の指定を検証します。
// 結果を出力するコマンドは、API を呼び出す前にこのメソッドを呼び出します。
// API を呼び出したあとで出力できない事態を避けるため、WriteOutput が未設定の場合もここでエラーにします。
func (r Runtime) PrepareOutput(ctx *kong.Context) error {
	if r.ValidateOutput == nil || r.WriteOutput == nil {
		return fmt.Errorf("API 出力処理が設定されていません")
	}
	return r.ValidateOutput(ctx)
}

// Output は結果を出力します。
func (r Runtime) Output(ctx *kong.Context, value any) error {
	if r.WriteOutput == nil {
		return fmt.Errorf("API 出力処理が設定されていません")
	}
	return r.WriteOutput(ctx, value)
}
