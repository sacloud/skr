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

package apigen

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// conversion を指定したフラグは、値を変換してからリクエストへ代入します。
// 省略可能なフィールド (pointer) では、変換した値のポインタを代入します。
func TestGenerateConversionFlag(t *testing.T) {
	config := Config{
		Package: "exampleapi", Resource: "Example",
		Operations: []Operation{{
			Name: "Update", Help: "更新します。",
			Method: "Update", RequestType: "UpdateRequest", RequestInput: "plain",
			Flags: []Flag{
				{Name: "id", Field: "ID", Type: "int64", Help: "ID です。", Required: true, Conversion: "types.ID"},
				{Name: "tags", Field: "Tags", Type: "[]string", Help: "タグです。", Conversion: "types.Tags", Separator: ",", Pointer: true},
			},
		}},
	}
	source, err := Generate(config, ModeIaaS)
	require.NoError(t, err)
	generated := string(source)
	require.Regexp(t, `value := types\.ID\(\*in\.ID\)\s+request\.ID = value\n`, generated)
	require.Regexp(t, `value := types\.Tags\(\*in\.Tags\)\s+request\.Tags = &value\n`, generated)
}
