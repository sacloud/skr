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
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

// nfs の実行テストは internal/nfs で service 層 (fake NoteFinder) とあわせて
// 行います。sakumock の IaaS モックは Note (sys-nfs) を含まないため、internal/cli
// では CLI 登録とヘルプの文言を確認します。

func TestRunNFSPlansZoneRequired(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.NotEqual(t, 0, run([]string{"nfs", "plans"}, &stdout, &stderr),
		"skr nfs plans without --zone should fail")
	require.Contains(t, stderr.String(), "--zone", "stderr: %s", stderr.String())
}
