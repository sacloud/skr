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

package apprundedicated

import (
	"io"

	"github.com/sacloud/skr/internal/core"
	apprundedicatedservice "github.com/sacloud/skr/service/apprun-dedicated-service-go"
)

// loadDefinition は --app の指定から定義を読み込みます。
//
// "-" は標準入力から EOF まで読み込み、それ以外はパスとして扱います。空文字列は
// エラーにします。値をインラインで指定する経路は設けません。定義には秘密情報
// (registryPassword、secret=true の環境変数の値) を含められるためです。
// 解釈は service 層の ParseDefinition を使い、未知のフィールドと末尾の余分な
// データを拒否したうえで、識別子として必要なフィールドを検証します。
func loadDefinition(stdin io.Reader, input string) (*apprundedicatedservice.ApplicationDefinition, error) {
	// --app の値と OS のエラー (指定された値を含む) をエラーに含めません。
	// 利用者が誤って秘密情報を含む値をインラインで指定した場合に、
	// それがエラーメッセージへ漏れないようにするためです。
	data, err := core.SecretFile{Flag: "--app", HidePath: true}.Read(input, stdin)
	if err != nil {
		return nil, err
	}
	def, err := apprundedicatedservice.ParseDefinition(data)
	if err != nil {
		return nil, err
	}
	if err := def.Validate(); err != nil {
		return nil, err
	}
	return def, nil
}
