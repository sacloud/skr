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

package core

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaimStdin(t *testing.T) {
	t.Run("同じ読み込み元の 2 回目を拒否する", func(t *testing.T) {
		stdin := strings.NewReader("content")
		require.NoError(t, ClaimStdin(stdin, "--first"))
		err := ClaimStdin(stdin, "--second")
		require.ErrorContains(t, err, "--second: 標準入力は --first がすでに読み込んでいます")
	})

	t.Run("別の読み込み元は拒否しない", func(t *testing.T) {
		require.NoError(t, ClaimStdin(strings.NewReader("a"), "--first"))
		require.NoError(t, ClaimStdin(strings.NewReader("b"), "--second"))
	})

	t.Run("Console の Stdin と元の読み込み元を同じものとして扱う", func(t *testing.T) {
		stdin := strings.NewReader("content")
		require.NoError(t, ClaimStdin(newCancelableReader(context.Background(), stdin), "--first"))
		require.Error(t, ClaimStdin(stdin, "--second"))
	})
}

func TestSecretFileRejectsSecondStdinRead(t *testing.T) {
	stdin := strings.NewReader("secret-value")
	data, err := SecretFile{Flag: "--first-file"}.Read("-", stdin)
	require.NoError(t, err)
	require.Equal(t, "secret-value", string(data))

	_, err = SecretFile{Flag: "--second-file"}.Read("-", stdin)
	require.ErrorContains(t, err, "--second-file: 標準入力は --first-file がすでに読み込んでいます")
	require.NotContains(t, err.Error(), "secret-value")
}
