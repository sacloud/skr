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
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// RequestFlag は、API リクエストを JSON で受け取る --request フラグです。
// --request を受け付ける入力の構造体に埋め込みます。
type RequestFlag struct {
	Request *string `name:"request" help:"API リクエストの JSON を直接、@path (ファイル)、- (標準入力) のいずれかで指定します。個別フラグと併用できません。"`
}

// DecodeRequest は、--request が指定されていれば destination へデコードして true を返します。
// 指定されていなければ何もせず false を返し、呼び出し側が個別フラグからリクエストを組み立てます。
// flagsSet には個別フラグが 1 つでも指定されたかを渡します。--request と併用された場合はエラーにします。
func (r RequestFlag) DecodeRequest(destination any, flagsSet bool) (bool, error) {
	if r.Request == nil {
		return false, nil
	}
	if flagsSet {
		return false, fmt.Errorf("--request と個別フラグは併用できません")
	}
	if err := DecodeRequest(*r.Request, destination); err != nil {
		return false, err
	}
	return true, nil
}

// DecodeRequest は、--request の値を読み込んで destination へデコードします。
// 値は JSON そのもの、@path (ファイル)、- (標準入力) のいずれかです。
// 内容の検証は行いません。受け入れる項目と値は、各コマンドが決めます。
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
