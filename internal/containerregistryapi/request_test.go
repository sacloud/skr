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

package containerregistryapi

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPasswordFileTrimsOneLineEnding(t *testing.T) {
	for _, test := range []struct{ content, want string }{
		{"secret-password\n", "secret-password"},
		{"secret-password\r\n", "secret-password"},
		{"secret-password\n\n", "secret-password\n"},
		{" secret-password \n", " secret-password "},
		{"secret-password", "secret-password"},
		// 長さの上限と改行の分だけを読み込み、残りは読み捨てます。
		{strings.Repeat("a", 70), strings.Repeat("a", 66)},
	} {
		got, err := passwordFile.Read("-", strings.NewReader(test.content))
		require.NoError(t, err)
		require.Equal(t, test.want, string(got))
	}
}

func TestValidateRegistryName(t *testing.T) {
	for _, name := range []string{"a", "registry-01", "z9"} {
		require.NoError(t, validateRegistryName(name), "name %q", name)
	}
	for _, name := range []string{"", "Uppercase", "-registry", "registry-", "registry_name"} {
		require.Error(t, validateRegistryName(name), "name %q", name)
	}
}
