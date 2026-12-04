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

//go:build unix

package secretmanager

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReplaceProcess はテストバイナリを子プロセスとして起動し、その中で
// replaceProcess がプロセスを置き換え、引数・環境変数・終了コードが実行した
// コマンドのものになることを確認します。
func TestReplaceProcess(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh が見つかりません")
	}
	if os.Getenv("SKR_TEST_REPLACE_PROCESS") == "1" {
		err := replaceProcess(sh,
			[]string{"sh", "-c", `printf '%s|%s' "$SKR_TEST_SECRET" "$1"; exit 7`, "sh", "arg 1"},
			[]string{"SKR_TEST_SECRET=va lue"})
		// 置き換えに成功した場合はここへ戻りません。
		t.Fatalf("replaceProcess returned: %v", err)
	}
	//nolint:gosec // 実行するのはテストバイナリ自身です。
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestReplaceProcess$")
	cmd.Env = append(os.Environ(), "SKR_TEST_REPLACE_PROCESS=1")
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, 7, exitErr.ExitCode())
	require.Equal(t, "va lue|arg 1", string(out))
}
