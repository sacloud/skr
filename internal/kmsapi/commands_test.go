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

package kmsapi

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	v1 "github.com/sacloud/sacloud-sdk-go/api/kms/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

func TestKeyCreateInputRequest(t *testing.T) {
	t.Run("flags only", func(t *testing.T) {
		plainKeyPath := filepath.Join(t.TempDir(), "plainkey.txt")
		require.NoError(t, os.WriteFile(plainKeyPath, []byte("c2VjcmV0\n"), 0o600))
		params, err := KeyCreateInput{Name: new("my-key"), Description: new("description"), PlainKeyFile: &plainKeyPath}.Request()
		require.NoError(t, err)
		require.Equal(t, "my-key", params.Name)
		require.Equal(t, new("description"), params.Description)
		// 前後の空白は正規化される
		require.Equal(t, new("c2VjcmV0"), params.PlainKey)
	})

	t.Run("name only", func(t *testing.T) {
		params, err := KeyCreateInput{Name: new("my-key")}.Request()
		require.NoError(t, err)
		require.Equal(t, "my-key", params.Name)
		require.Nil(t, params.Description)
		require.Nil(t, params.PlainKey)
	})

	t.Run("missing name", func(t *testing.T) {
		_, err := KeyCreateInput{}.Request()
		require.ErrorContains(t, err, "--name が必要です")
	})

	t.Run("empty plain key file", func(t *testing.T) {
		plainKeyPath := filepath.Join(t.TempDir(), "plainkey.txt")
		require.NoError(t, os.WriteFile(plainKeyPath, []byte(" \n"), 0o600))
		_, err := KeyCreateInput{Name: new("my-key"), PlainKeyFile: &plainKeyPath}.Request()
		require.ErrorContains(t, err, "plain key file is empty")
	})

	t.Run("request json file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "create.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"Name":"from-json","Tags":["env:test"],"PlainKey":"c2VjcmV0"}`), 0o600))
		var input KeyCreateInput
		input.ProtectedRequestFlag.Request = new("@" + path)
		params, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "from-json", params.Name)
		require.Equal(t, new("c2VjcmV0"), params.PlainKey)
		require.Equal(t, []string{"env:test"}, params.Tags)
	})

	t.Run("rejects inline json without echoing it", func(t *testing.T) {
		var input KeyCreateInput
		input.ProtectedRequestFlag.Request = new(`{"Name":"my-key","PlainKey":"c2VjcmV0"}`)
		_, err := input.Request()
		require.ErrorContains(t, err, "@path")
		require.NotContains(t, err.Error(), "c2VjcmV0")
	})
}

func TestKeyEncryptInputRequest(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.txt")
	require.NoError(t, os.WriteFile(plain, []byte("hello"), 0o600))
	empty := filepath.Join(dir, "empty.txt")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))

	request, err := KeyEncryptInput{ID: "1", PlainFile: plain}.Request()
	require.NoError(t, err)
	require.Equal(t, KeyEncryptRequest{Plain: []byte("hello"), Algo: v1.EncryptionRequestAlgoAes256Gcm}, request)

	_, err = KeyEncryptInput{ID: "1", PlainFile: empty}.Request()
	require.ErrorContains(t, err, "plain file is empty")

	_, err = KeyEncryptInput{ID: "1", PlainFile: plain, Algo: "invalid"}.Request()
	require.Error(t, err)

	_, err = KeyEncryptInput{ID: "1", PlainFile: filepath.Join(dir, "missing.txt")}.Request()
	require.Error(t, err)
}

// decryptAPI は、復号の呼び出しだけに応答する KeyAPI です。
type decryptAPI struct {
	KeyAPI
	plain []byte
}

func (a decryptAPI) Decrypt(_ context.Context, _ string, _ string) ([]byte, error) {
	return a.plain, nil
}

func TestKeyDecryptInputCallReturnsRawOutput(t *testing.T) {
	plain := []byte("binary\x00plain")
	result, err := KeyDecryptInput{ID: "1"}.Call(t.Context(), decryptAPI{plain: plain}, "cipher")
	require.NoError(t, err)
	// 平文は JSON などに整形せず、バイト列のまま書き出します
	require.Equal(t, core.RawOutput(plain), result)
}

func TestChangeKeyStateStatus(t *testing.T) {
	for _, test := range []struct {
		input string
		want  v1.ChangeKeyStateRequestStatus
	}{
		{input: "active", want: v1.ChangeKeyStateRequestStatusActive},
		{input: "restricted", want: v1.ChangeKeyStateRequestStatusRestricted},
		{input: "suspended", want: v1.ChangeKeyStateRequestStatusSuspended},
	} {
		t.Run(test.input, func(t *testing.T) {
			status, err := changeKeyStateStatus(test.input)
			require.NoError(t, err)
			require.Equal(t, test.want, status)
		})
	}
	t.Run("invalid", func(t *testing.T) {
		_, err := changeKeyStateStatus("invalid")
		require.Error(t, err)
		require.Contains(t, err.Error(), "active、restricted、suspended")
	})
}

func TestEncryptionRequestAlgo(t *testing.T) {
	for _, test := range []struct {
		input string
		want  v1.EncryptionRequestAlgo
	}{
		{input: "", want: v1.EncryptionRequestAlgoAes256Gcm},
		{input: "aes-256-gcm", want: v1.EncryptionRequestAlgoAes256Gcm},
		{input: "aes-256-cbc", want: v1.EncryptionRequestAlgoAes256Cbc},
		{input: "aes-256-kw", want: v1.EncryptionRequestAlgoAes256Kw},
	} {
		t.Run(test.input, func(t *testing.T) {
			algo, err := encryptionRequestAlgo(test.input)
			require.NoError(t, err)
			require.Equal(t, test.want, algo)
		})
	}
	t.Run("invalid", func(t *testing.T) {
		_, err := encryptionRequestAlgo("invalid")
		require.Error(t, err)
		require.Contains(t, err.Error(), "aes-256-gcm")
	})
}

func TestDecodeCipherText(t *testing.T) {
	t.Run("raw base64", func(t *testing.T) {
		cipher, err := decodeCipherText([]byte("c2VjcmV0\n"))
		require.NoError(t, err)
		require.Equal(t, "c2VjcmV0", cipher)
	})
	t.Run("quoted json output", func(t *testing.T) {
		cipher, err := decodeCipherText([]byte("\"c2VjcmV0==\"\n"))
		require.NoError(t, err)
		require.Equal(t, "c2VjcmV0==", cipher)
	})
	t.Run("empty", func(t *testing.T) {
		_, err := decodeCipherText([]byte("  \n"))
		require.Error(t, err)
	})
	t.Run("roundtrip with base64", func(t *testing.T) {
		plain := "test-plain"
		encoded := base64.StdEncoding.EncodeToString([]byte(plain))
		cipher, err := decodeCipherText([]byte("\"" + encoded + "\""))
		require.NoError(t, err)
		decoded, err := base64.StdEncoding.DecodeString(cipher)
		require.NoError(t, err)
		require.Equal(t, plain, string(decoded))
	})
}

func TestReadSecretFile(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "secret.txt")
		require.NoError(t, os.WriteFile(path, []byte("value\n"), 0o600))
		data, err := readSecretFile(path)
		require.NoError(t, err)
		require.Equal(t, "value\n", string(data))
	})
	t.Run("missing file", func(t *testing.T) {
		_, err := readSecretFile(filepath.Join(t.TempDir(), "missing.txt"))
		require.Error(t, err)
	})
}
