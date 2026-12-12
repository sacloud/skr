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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// PlainRequestFlag は、秘密情報を含まない API リクエストを JSON で受け取る --request フラグです。
// JSON の直接指定を受け付けます。埋め込むことで、この操作のリクエストに秘密情報 (パスワード、
// トークン、秘密鍵など) を含められないことを宣言します。含められる操作には ProtectedRequestFlag を使います。
//
// コマンドごとの補足 (必須のフィールドや例) は、埋め込むフィールドのタグに
// set:"request_help=..." を付けると、ヘルプの末尾に追加されます。
type PlainRequestFlag struct {
	Request            *string `name:"request" help:"API リクエストの JSON を直接、@path (ファイル)、- (標準入力) のいずれかで指定します。リクエストの内容を指定する個別フラグとは併用できません。API リクエストにないフィールドを含む JSON はエラーにします。${request_help=}"`
	AllowUnknownFields bool    `name:"allow-unknown-fields" help:"--request の JSON に含まれる、API リクエストにないフィールドを無視します。read の出力を編集して渡す場合などに指定します。"`
}

// DecodeRequest は、--request が指定されていれば destination へデコードして true を返します。
// 指定されていなければ何もせず false を返し、呼び出し側が個別フラグからリクエストを組み立てます。
// flagsSet には個別フラグが 1 つでも指定されたかを渡します。--request と併用された場合はエラーにします。
//
// destination の型にないフィールドは、項目名の誤りを黙って無視しないようにエラーにします。
// --allow-unknown-fields を指定した場合は無視します。
func (r PlainRequestFlag) DecodeRequest(destination any, flagsSet bool) (bool, error) {
	return decodeRequestFlag(r.Request, r.AllowUnknownFields, nil, destination, flagsSet)
}

// DecodeAdjustedRequest は DecodeRequest と同じ判定をし、デコードの前に adjust で入力を加工します。
// adjust は --request の値 (JSON、@path、-) を受け取り、加工後の JSON を返します。
// フラグの値を API の必須項目として JSON に設定する場合などに使います。
func (r PlainRequestFlag) DecodeAdjustedRequest(adjust func(input string) (string, error), destination any, flagsSet bool) (bool, error) {
	return decodeRequestFlag(r.Request, r.AllowUnknownFields, adjust, destination, flagsSet)
}

// ProtectedRequestFlag は、秘密情報を含められる API リクエストを JSON で受け取る --request フラグです。
// 秘密情報をコマンドの引数に残さないため、JSON の直接指定を受け付けず、@path (ファイル) と - (標準入力) に限ります。
// それ以外の扱いは PlainRequestFlag と同じです。
type ProtectedRequestFlag struct {
	Request            *string `name:"request" help:"API リクエストの JSON を @path (ファイル) または - (標準入力) で指定します。秘密情報を含められるため、JSON を直接は指定できません。リクエストの内容を指定する個別フラグとは併用できません。API リクエストにないフィールドを含む JSON はエラーにします。${request_help=}"`
	AllowUnknownFields bool    `name:"allow-unknown-fields" help:"--request の JSON に含まれる、API リクエストにないフィールドを無視します。read の出力を編集して渡す場合などに指定します。"`
}

// DecodeRequest は PlainRequestFlag.DecodeRequest と同じ判定をします。JSON が直接指定された場合はエラーにします。
func (r ProtectedRequestFlag) DecodeRequest(destination any, flagsSet bool) (bool, error) {
	if err := r.requireProtectedSource(); err != nil {
		return false, err
	}
	return decodeRequestFlag(r.Request, r.AllowUnknownFields, nil, destination, flagsSet)
}

// DecodeAdjustedRequest は PlainRequestFlag.DecodeAdjustedRequest と同じ処理をします。
// JSON が直接指定された場合は、adjust を呼ぶ前にエラーにします。
func (r ProtectedRequestFlag) DecodeAdjustedRequest(adjust func(input string) (string, error), destination any, flagsSet bool) (bool, error) {
	if err := r.requireProtectedSource(); err != nil {
		return false, err
	}
	return decodeRequestFlag(r.Request, r.AllowUnknownFields, adjust, destination, flagsSet)
}

func (r ProtectedRequestFlag) requireProtectedSource() error {
	if r.Request != nil && *r.Request != "-" && !strings.HasPrefix(*r.Request, "@") {
		return fmt.Errorf("秘密情報を含む可能性があるため、--request は @path (ファイル) または - (標準入力) で指定してください")
	}
	return nil
}

// PlainCustomRequestFlag は、API リクエストの JSON を独自の処理でデコードする操作の --request フラグです。
// JSON の項目名が SDK の型と異なるなど、共通のデコードを使えない操作に限って使います。
// 未知のフィールドの扱いはデコードする処理が決めるため、--allow-unknown-fields は持ちません。
type PlainCustomRequestFlag struct {
	Request *string `name:"request" help:"API リクエストの JSON を直接または @path (ファイル) で指定します。リクエストの内容を指定する個別フラグとは併用できません。${request_help=}"`
}

// DecodeRequest は、--request が指定されていれば decode で destination へデコードして true を返します。
// --request の有無と個別フラグとの排他の判定は PlainRequestFlag.DecodeRequest と同じです。
func (r PlainCustomRequestFlag) DecodeRequest(decode func(input string, destination any) error, destination any, flagsSet bool) (bool, error) {
	if r.Request == nil {
		return false, nil
	}
	if flagsSet {
		return false, fmt.Errorf("--request と個別フラグは併用できません")
	}
	if err := decode(*r.Request, destination); err != nil {
		return false, err
	}
	return true, nil
}

// ProtectedCustomRequestFlag は、秘密情報を含められる API リクエストを独自の処理でデコードする操作の
// --request フラグです。PlainCustomRequestFlag と同じくデコードは指定した処理に任せ、JSON の直接指定を拒否します。
type ProtectedCustomRequestFlag struct {
	Request *string `name:"request" help:"API リクエストの JSON を @path (ファイル) または - (標準入力) で指定します。秘密情報を含められるため、JSON を直接は指定できません。リクエストの内容を指定する個別フラグとは併用できません。${request_help=}"`
}

// DecodeRequest は PlainCustomRequestFlag.DecodeRequest と同じ処理をします。
// JSON が直接指定された場合は、入力の値を含まないエラーを返します。
func (r ProtectedCustomRequestFlag) DecodeRequest(decode func(input string, destination any) error, destination any, flagsSet bool) (bool, error) {
	if err := (ProtectedRequestFlag{Request: r.Request}).requireProtectedSource(); err != nil {
		return false, err
	}
	return PlainCustomRequestFlag(r).DecodeRequest(decode, destination, flagsSet)
}

// DecodeAdjustedRequest は PlainCustomRequestFlag.DecodeAdjustedRequest と同じ処理をします。
// JSON が直接指定された場合は、adjust を呼ぶ前にエラーにします。
func (r ProtectedCustomRequestFlag) DecodeAdjustedRequest(adjust func(input string) (string, error), decode func(input string, destination any) error, destination any, flagsSet bool) (bool, error) {
	if err := (ProtectedRequestFlag{Request: r.Request}).requireProtectedSource(); err != nil {
		return false, err
	}
	return PlainCustomRequestFlag(r).DecodeAdjustedRequest(adjust, decode, destination, flagsSet)
}

// DecodeAdjustedRequest は DecodeRequest と同じ判定をし、デコードの前に adjust で入力を加工します。
func (r PlainCustomRequestFlag) DecodeAdjustedRequest(adjust func(input string) (string, error), decode func(input string, destination any) error, destination any, flagsSet bool) (bool, error) {
	if r.Request == nil {
		return false, nil
	}
	if flagsSet {
		return false, fmt.Errorf("--request と個別フラグは併用できません")
	}
	adjusted, err := adjust(*r.Request)
	if err != nil {
		return false, err
	}
	if err := decode(adjusted, destination); err != nil {
		return false, err
	}
	return true, nil
}

func decodeRequestFlag(request *string, allowUnknownFields bool, adjust func(string) (string, error), destination any, flagsSet bool) (bool, error) {
	if request == nil {
		if allowUnknownFields {
			return false, fmt.Errorf("--allow-unknown-fields は --request と併せて指定します")
		}
		return false, nil
	}
	if flagsSet {
		return false, fmt.Errorf("--request と個別フラグは併用できません")
	}
	input := *request
	if adjust != nil {
		adjusted, err := adjust(input)
		if err != nil {
			return false, err
		}
		input = adjusted
	}
	if allowUnknownFields {
		if err := DecodeRequest(input, destination); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := DecodeStrictRequest(input, destination); err != nil {
		return false, err
	}
	return true, nil
}

// DecodeRequest は、--request の値を読み込んで destination へデコードします。
// 値は JSON そのもの、@path (ファイル)、- (標準入力) のいずれかです。
// destination の型にないフィールドは無視します。
func DecodeRequest(input string, destination any) error {
	data, err := readRequest(input)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return fmt.Errorf("decode request JSON: %w", err)
	}
	return nil
}

// DecodeStrictRequest は DecodeRequest と同じ形式の値を読み込み、
// destination の型にないフィールドをエラーにします。
// 独自の JSON デコードを実装する型の内側は、デコードした値を書き出し直して入力と比べることで検査します。
func DecodeStrictRequest(input string, destination any) error {
	data, err := readRequest(input)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return fmt.Errorf("decode request JSON: API リクエストにないフィールド %s が含まれています。無視する場合は --allow-unknown-fields を指定してください", field)
		}
		return fmt.Errorf("decode request JSON: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode request JSON: JSON の後ろに余分なデータがあります")
	}
	unknown, err := unknownFields(data, destination)
	if err != nil {
		return fmt.Errorf("decode request JSON: %w", err)
	}
	if len(unknown) > 0 {
		return fmt.Errorf("decode request JSON: API リクエストにないフィールド %s が含まれています。無視する場合は --allow-unknown-fields を指定してください", strings.Join(unknown, ", "))
	}
	return nil
}

func readRequest(input string) ([]byte, error) {
	if input == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read request from standard input: %w", err)
		}
		return data, nil
	}
	if path, ok := strings.CutPrefix(input, "@"); ok {
		data, err := os.ReadFile(path) // #nosec G304 -- 利用者が --request に明示したファイルです。
		if err != nil {
			return nil, fmt.Errorf("read request file: %w", err)
		}
		return data, nil
	}
	return []byte(input), nil
}

// requestInputDeclaration は、--request の扱いの宣言です。
// 入力の型は、PlainRequestFlag、ProtectedRequestFlag、PlainCustomRequestFlag、ProtectedCustomRequestFlag、
// NoRequestJSON のいずれか 1 つを埋め込んで実装します。メソッドが非公開のため、ほかの方法では実装できません。
// 宣言のない入力の型と、複数を埋め込んだ入力の型は、コマンドとしてコンパイルできません。
type requestInputDeclaration interface {
	requestInput()
}

var (
	_ requestInputDeclaration = NoRequestJSON{}
	_ requestInputDeclaration = PlainRequestFlag{}
	_ requestInputDeclaration = ProtectedRequestFlag{}
	_ requestInputDeclaration = PlainCustomRequestFlag{}
	_ requestInputDeclaration = ProtectedCustomRequestFlag{}
)

// NoRequestJSON は、--request を持たない操作の宣言です。
// 引数と個別フラグだけから入力を受け取る操作の入力の型に埋め込みます。
type NoRequestJSON struct{}

func (NoRequestJSON) requestInput()              {}
func (PlainRequestFlag) requestInput()           {}
func (ProtectedRequestFlag) requestInput()       {}
func (PlainCustomRequestFlag) requestInput()     {}
func (ProtectedCustomRequestFlag) requestInput() {}
