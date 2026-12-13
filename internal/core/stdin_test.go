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
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaimStdin(t *testing.T) {
	t.Run("同じ読み込み元の 2 回目を拒否する", func(t *testing.T) {
		stdin := strings.NewReader("content")
		require.NoError(t, claimStdin(stdin, "--first"))
		err := claimStdin(stdin, "--second")
		require.ErrorContains(t, err, "--second: 標準入力は --first がすでに読み込んでいます")
	})

	t.Run("別の読み込み元は拒否しない", func(t *testing.T) {
		require.NoError(t, claimStdin(strings.NewReader("a"), "--first"))
		require.NoError(t, claimStdin(strings.NewReader("b"), "--second"))
	})

	t.Run("Console の Stdin と元の読み込み元を同じものとして扱う", func(t *testing.T) {
		stdin := strings.NewReader("content")
		require.NoError(t, claimStdin(newCancelableReader(context.Background(), stdin), "--first"))
		require.Error(t, claimStdin(stdin, "--second"))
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

func replaceOSStdin(t *testing.T, content string) {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	_, err = writer.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	original := os.Stdin
	os.Stdin = reader
	t.Cleanup(func() {
		os.Stdin = original
		require.NoError(t, reader.Close())
	})
}

func TestStdinRejectsReadAfterEOF(t *testing.T) {
	replaceOSStdin(t, "content")
	data, err := io.ReadAll(Stdin)
	require.NoError(t, err)
	require.Equal(t, "content", string(data))

	_, err = io.ReadAll(Stdin)
	require.ErrorIs(t, err, ErrStdinConsumed)
}

func TestStdinAllowsReadsBeforeEOF(t *testing.T) {
	replaceOSStdin(t, "y\nrest")
	buffer := make([]byte, 2)
	_, err := io.ReadFull(Stdin, buffer)
	require.NoError(t, err)
	rest, err := io.ReadAll(Stdin)
	require.NoError(t, err)
	require.Equal(t, "rest", string(rest))
}

func TestRequestAndSecretFileShareStdin(t *testing.T) {
	replaceOSStdin(t, `{"Name":"stdin"}`)
	var request struct{ Name string }
	require.NoError(t, DecodeRequest("-", &request))
	_, err := SecretFile{Flag: "--value-file"}.Read("-", Stdin)
	require.ErrorContains(t, err, "--value-file: 標準入力は --request がすでに読み込んでいます")
}

type sliceReader []byte

func (r sliceReader) Read([]byte) (int, error) { return 0, io.EOF }

type wrappedReader struct{ io.Reader }

func TestClaimStdinIgnoresIncomparableReader(t *testing.T) {
	stdin := wrappedReader{Reader: sliceReader("content")}
	require.NoError(t, claimStdin(stdin, "--first"))
	require.NoError(t, claimStdin(stdin, "--second"))
}

func TestResetStdinClaims(t *testing.T) {
	stdin := strings.NewReader("content")
	require.NoError(t, claimStdin(stdin, "--first"))
	resetStdinClaims()
	require.NoError(t, claimStdin(stdin, "--first"))
}
