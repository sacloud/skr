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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// regenerateHint は、生成物が設定と一致しないときに案内する再生成の手順です。
const regenerateHint = "リポジトリルートで make generate を実行し、生成結果をコミットしてください"

// TestRepositoryGeneratedFilesAreUpToDate は、api/commands のすべての設定について、
// コミット済みのコマンドと配線の生成ファイルが再生成結果と一致することを確認します。
// 対象は設定ディレクトリの走査で決まるため、設定を追加してもこのテストへの登録は不要です。
func TestRepositoryGeneratedFilesAreUpToDate(t *testing.T) {
	root := filepath.Join("..", "..")
	outputs, err := GenerateProject(root)
	require.NoError(t, err)
	require.NotEmpty(t, outputs)

	// 生成ファイルの全文を比較結果に出すと原因を読み取りにくいため、一致しないファイル名だけを報告します
	var missing, outdated []string
	for _, output := range sortedKeys(outputs) {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(output))) // #nosec G304 -- リポジトリ内の生成ファイルを読み込みます。
		if os.IsNotExist(err) {
			missing = append(missing, output)
			continue
		}
		require.NoError(t, err)
		if string(got) != string(outputs[output]) {
			outdated = append(outdated, output)
		}
	}
	require.Empty(t, missing, "生成ファイルがありません。%s", regenerateHint)
	require.Empty(t, outdated, "生成ファイルが設定と一致しません。生成ファイルを直接編集した場合は、設定または手書きコードを修正してください。%s", regenerateHint)

	stale, err := StaleGeneratedFiles(root, outputs)
	require.NoError(t, err)
	require.Empty(t, stale, "対応する設定がない生成ファイルが残っています。%s", regenerateHint)
}
