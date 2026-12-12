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

package cli

import (
	"github.com/alecthomas/kong"
	"github.com/sacloud/skr/internal/core"
)

// apiRuntime は、コマンド package に渡す共通処理を返します。
// 生成した配線、手書きの配線、テストのすべてが、この関数で Runtime を組み立てます。
func apiRuntime() core.Runtime {
	return core.Runtime{
		DecodeRequest:  decodeRequest,
		ValidateOutput: validateOutput,
		WriteOutput:    writeOutput,
		RejectQuery:    rejectQuery,
	}
}

// rawOutputRuntime は、結果を整形せずに書き出すコマンド (http、config) に渡す共通処理を返します。
// これらのコマンドは --query と --query-raw を受け付けますが、出力には適用しません。
// 指定された式も検証せず、従来どおり無視します。
func rawOutputRuntime() core.Runtime {
	runtime := apiRuntime()
	runtime.ValidateOutput = func(*kong.Context) error { return nil }
	return runtime
}
