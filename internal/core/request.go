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

// RequestFlag は、API リクエストを JSON で受け取る --request フラグです。
// --request を受け付ける入力の構造体に埋め込みます。
type RequestFlag struct {
	Request            *string `name:"request" help:"API リクエストの JSON を直接、@path (ファイル)、- (標準入力) のいずれかで指定します。個別フラグと併用できません。API リクエストにないフィールドを含む JSON はエラーにします。"`
	AllowUnknownFields bool    `name:"allow-unknown-fields" help:"--request の JSON に含まれる、API リクエストにないフィールドを無視します。read の出力を編集して渡す場合などに指定します。"`
}

// DecodeRequest は、--request が指定されていれば destination へデコードして true を返します。
// 指定されていなければ何もせず false を返し、呼び出し側が個別フラグからリクエストを組み立てます。
// flagsSet には個別フラグが 1 つでも指定されたかを渡します。--request と併用された場合はエラーにします。
//
// destination の型にないフィールドは、項目名の誤りを黙って無視しないようにエラーにします。
// --allow-unknown-fields を指定した場合は無視します。
func (r RequestFlag) DecodeRequest(destination any, flagsSet bool) (bool, error) {
	if r.Request == nil {
		if r.AllowUnknownFields {
			return false, fmt.Errorf("--allow-unknown-fields は --request と併せて指定します")
		}
		return false, nil
	}
	if flagsSet {
		return false, fmt.Errorf("--request と個別フラグは併用できません")
	}
	if r.AllowUnknownFields {
		return true, DecodeRequest(*r.Request, destination)
	}
	if err := DecodeStrictRequest(*r.Request, destination); err != nil {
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
