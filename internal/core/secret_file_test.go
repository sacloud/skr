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
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func writeSecretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestSecretFileReadsPathAndStdin(t *testing.T) {
	secret := SecretFile{Flag: "--secret-file"}

	t.Run("ファイルの内容をそのまま返します", func(t *testing.T) {
		data, err := secret.Read(writeSecretFile(t, " value\r\n"), strings.NewReader("unused"))
		require.NoError(t, err)
		require.Equal(t, " value\r\n", string(data))
	})

	t.Run("- は標準入力を読み込みます", func(t *testing.T) {
		data, err := secret.Read("-", strings.NewReader("from-stdin\n"))
		require.NoError(t, err)
		require.Equal(t, "from-stdin\n", string(data))
	})

	t.Run("標準入力が渡されていない場合は空として扱います", func(t *testing.T) {
		data, err := secret.Read("-", nil)
		require.NoError(t, err)
		require.Empty(t, data)
	})

	t.Run("@ で始まる指定もパスとして扱います", func(t *testing.T) {
		// AtPath が false のときは @ を接頭辞として解釈しないため、@ で始まる名前の
		// ファイルをそのパスで読み込めます。Windows では @ を絶対パスの前に付けると
		// 不正なパスになるため、相対パスで確認します。
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "@secret.txt"), []byte("value"), 0o600))
		t.Chdir(dir)

		data, err := secret.Read("@secret.txt", nil)
		require.NoError(t, err)
		require.Equal(t, "value", string(data))
	})

	t.Run("空のファイルは空の内容を返します", func(t *testing.T) {
		data, err := secret.Read(writeSecretFile(t, ""), nil)
		require.NoError(t, err)
		require.Empty(t, data)
	})
}

func TestSecretFileReadsAtPath(t *testing.T) {
	secret := SecretFile{Flag: "--password", AtPath: true}

	t.Run("@path はファイルを読み込みます", func(t *testing.T) {
		data, err := secret.Read("@"+writeSecretFile(t, "value\n"), nil)
		require.NoError(t, err)
		require.Equal(t, "value\n", string(data))
	})

	t.Run("- は標準入力を読み込みます", func(t *testing.T) {
		data, err := secret.Read("-", strings.NewReader("from-stdin"))
		require.NoError(t, err)
		require.Equal(t, "from-stdin", string(data))
	})

	t.Run("値の直接指定を拒否し、値をエラーに含めません", func(t *testing.T) {
		_, err := secret.Read("INLINE-SECRET", nil)
		require.ErrorContains(t, err, "--password には @path または - (標準入力) を指定してください")
		require.NotContains(t, err.Error(), "INLINE-SECRET")
	})

	t.Run("未指定を拒否します", func(t *testing.T) {
		_, err := secret.Read("", nil)
		require.ErrorContains(t, err, "--password には @path または - (標準入力) を指定してください")
	})

	t.Run("@ だけの指定を拒否します", func(t *testing.T) {
		_, err := secret.Read("@", nil)
		require.ErrorContains(t, err, "--password: @ の後ろにファイルのパスを指定してください")
	})
}

func TestSecretFileTrim(t *testing.T) {
	const content = " \tvalue \r\n\r\n"
	tests := []struct {
		name    string
		trim    SecretTrim
		content string
		want    string
	}{
		{name: "除去しません", trim: SecretTrimNone, content: content, want: content},
		{name: "前後の空白を除去します", trim: SecretTrimSpace, content: content, want: "value"},
		{name: "末尾の改行をすべて除去します", trim: SecretTrimLineEndings, content: content, want: " \tvalue "},
		{name: "末尾の CRLF を 1 個だけ除去します", trim: SecretTrimOneLineEnding, content: content, want: " \tvalue \r\n"},
		{name: "末尾の LF を 1 個だけ除去します", trim: SecretTrimOneLineEnding, content: "value\n\n", want: "value\n"},
		{name: "改行のない内容はそのまま返します", trim: SecretTrimOneLineEnding, content: "value ", want: "value "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			secret := SecretFile{Flag: "--secret-file", Trim: test.trim}

			fromFile, err := secret.Read(writeSecretFile(t, test.content), nil)
			require.NoError(t, err)
			require.Equal(t, test.want, string(fromFile))

			fromStdin, err := secret.Read("-", strings.NewReader(test.content))
			require.NoError(t, err)
			require.Equal(t, test.want, string(fromStdin))
		})
	}
}

func TestSecretFileRejectBlank(t *testing.T) {
	secret := SecretFile{Flag: "--secret-file", RejectBlank: true}

	for _, content := range []string{"", " \r\n\t"} {
		_, err := secret.Read(writeSecretFile(t, content), nil)
		require.EqualError(t, err, "--secret-file: 内容が空です")

		_, err = secret.Read("-", strings.NewReader(content))
		require.EqualError(t, err, "--secret-file: 内容が空です")
	}

	t.Run("空でない内容は除去せずに返します", func(t *testing.T) {
		data, err := secret.Read("-", strings.NewReader(" value\n"))
		require.NoError(t, err)
		require.Equal(t, " value\n", string(data))
	})
}

func TestSecretFileMaxBytes(t *testing.T) {
	secret := SecretFile{Flag: "--secret-file", MaxBytes: 4}

	fromFile, err := secret.Read(writeSecretFile(t, "123456"), nil)
	require.NoError(t, err)
	require.Equal(t, "1234", string(fromFile))

	fromStdin, err := secret.Read("-", strings.NewReader("123456"))
	require.NoError(t, err)
	require.Equal(t, "1234", string(fromStdin))
}

func TestSecretFileReadErrors(t *testing.T) {
	t.Run("未指定を拒否します", func(t *testing.T) {
		_, err := SecretFile{Flag: "--secret-file"}.Read("", nil)
		require.EqualError(t, err, "--secret-file にファイルのパス、または - (標準入力) を指定してください")
	})

	t.Run("存在しないファイルは原因を保ったエラーにします", func(t *testing.T) {
		_, err := SecretFile{Flag: "--secret-file"}.Read(filepath.Join(t.TempDir(), "missing.txt"), nil)
		require.ErrorContains(t, err, "--secret-file: ファイルを読み込めません")
		require.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("標準入力の読み込み失敗は原因を保ったエラーにします", func(t *testing.T) {
		cause := errors.New("stdin failed")
		_, err := SecretFile{Flag: "--secret-file"}.Read("-", iotest.ErrReader(cause))
		require.ErrorContains(t, err, "--secret-file: 標準入力を読み込めません")
		require.ErrorIs(t, err, cause)
	})

	t.Run("HidePath は指定された値と OS のエラーをエラーに含めません", func(t *testing.T) {
		secret := SecretFile{Flag: "--app", HidePath: true}

		// 秘密情報の値を誤って指定しても、値を含まないメッセージにします。
		// 値が Windows のパスとして不正な文字を含む場合は不在と分類されないため、
		// パスとして有効な値で不在のケースを確認します。
		_, err := secret.Read("INLINE-SECRET", nil)
		require.EqualError(t, err, "--app で指定されたファイルが存在しません")

		// 存在しないパスを指定しても、パスと OS のエラーを含まないメッセージにします。
		path := filepath.Join(t.TempDir(), "missing.txt")
		_, err = secret.Read(path, nil)
		require.EqualError(t, err, "--app で指定されたファイルが存在しません")

		// 不在でも権限でもない原因 (例: パスに使えない文字) は、原因を特定しないメッセージにします。
		_, err = secret.Read("secret\x00.txt", nil)
		require.EqualError(t, err, "--app で指定されたファイルを読み込めません")
	})
}
