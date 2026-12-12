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

package secretmanagerapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	secretmanager "github.com/sacloud/sacloud-sdk-go/api/secretmanager"
	v1 "github.com/sacloud/sacloud-sdk-go/api/secretmanager/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

// fakeSecretAPI は SecretAPI の動作を置き換えるテスト用実装です。
type fakeSecretAPI struct {
	createVaultID string
	createRequest secretmanager.CreateSecretParams
	unveilRequest secretmanager.UnveilParams
	unveilValue   string
	createErr     error
	unveilErr     error
}

func (f *fakeSecretAPI) List(context.Context, string, *int, *int) ([]v1.SecretResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSecretAPI) Create(_ context.Context, vaultID string, request secretmanager.CreateSecretParams) (*v1.CreateSecretResponse, error) {
	f.createVaultID = vaultID
	f.createRequest = request
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &v1.CreateSecretResponse{Name: request.Name, LatestVersion: 1}, nil
}

func (f *fakeSecretAPI) Delete(context.Context, string, string) error {
	return errors.New("not implemented")
}

func (f *fakeSecretAPI) Unveil(_ context.Context, _ string, name string, version *int) (*v1.UnveilResponse, error) {
	f.unveilRequest = secretmanager.UnveilParams{Name: name, Version: version}
	if f.unveilErr != nil {
		return nil, f.unveilErr
	}
	unveiled := 1
	if version != nil {
		unveiled = *version
	}
	return &v1.UnveilResponse{Name: name, Version: unveiled, Value: f.unveilValue}, nil
}

func TestSecretValue(t *testing.T) {
	t.Run("trims surrounding whitespace", func(t *testing.T) {
		value, err := secretValue([]byte("  my-value\n"))
		require.NoError(t, err)
		require.Equal(t, "my-value", value)
	})

	t.Run("keeps inner whitespace", func(t *testing.T) {
		value, err := secretValue([]byte("line1\nline2\n"))
		require.NoError(t, err)
		require.Equal(t, "line1\nline2", value)
	})

	t.Run("rejects empty value", func(t *testing.T) {
		_, err := secretValue([]byte("   \n"))
		require.ErrorContains(t, err, "secret value file is empty")
	})
}

func TestReadSecretFile(t *testing.T) {
	t.Run("reads from file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "value.txt")
		require.NoError(t, os.WriteFile(path, []byte("from-file"), 0o600))
		data, err := readSecretFile(path)
		require.NoError(t, err)
		require.Equal(t, []byte("from-file"), data)
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := readSecretFile(filepath.Join(t.TempDir(), "missing.txt"))
		require.ErrorContains(t, err, "read secret file")
	})
}

func TestSecretCreateInputRequest(t *testing.T) {
	t.Run("reads value file and trims it", func(t *testing.T) {
		valueFile := filepath.Join(t.TempDir(), "value.txt")
		require.NoError(t, os.WriteFile(valueFile, []byte("  my-value \n"), 0o600))
		request, err := SecretCreateInput{Name: new("db-password"), ValueFile: new(valueFile)}.Request()
		require.NoError(t, err)
		require.Equal(t, "db-password", request.Name)
		// 前後の空白は正規化される
		require.Equal(t, "my-value", request.Value)
	})

	t.Run("missing name", func(t *testing.T) {
		_, err := SecretCreateInput{ValueFile: new("value.txt")}.Request()
		require.ErrorContains(t, err, "--name が必要です")
	})

	t.Run("missing value file option", func(t *testing.T) {
		_, err := SecretCreateInput{Name: new("db-password")}.Request()
		require.ErrorContains(t, err, "--value-file が必要です")
	})

	t.Run("missing value file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.txt")
		_, err := SecretCreateInput{Name: new("db-password"), ValueFile: &missing}.Request()
		require.ErrorContains(t, err, "read secret file")
	})

	t.Run("empty value file", func(t *testing.T) {
		valueFile := filepath.Join(t.TempDir(), "value.txt")
		require.NoError(t, os.WriteFile(valueFile, []byte("   \n"), 0o600))
		_, err := SecretCreateInput{Name: new("db-password"), ValueFile: &valueFile}.Request()
		require.ErrorContains(t, err, "secret value file is empty")
	})
}

func TestSecretCreateInputCall(t *testing.T) {
	fake := &fakeSecretAPI{}
	request := &secretmanager.CreateSecretParams{Name: "db-password", Value: "my-value"}
	_, err := SecretCreateInput{VaultID: "vault-1"}.Call(t.Context(), fake, request)
	require.NoError(t, err)
	require.Equal(t, "vault-1", fake.createVaultID)
	require.Equal(t, *request, fake.createRequest)

	fake = &fakeSecretAPI{createErr: errors.New("api error")}
	_, err = SecretCreateInput{VaultID: "vault-1"}.Call(t.Context(), fake, request)
	require.ErrorContains(t, err, "api error")
}

func TestSecretUnveilInputCall(t *testing.T) {
	t.Run("returns raw value", func(t *testing.T) {
		fake := &fakeSecretAPI{unveilValue: "revealed-value"}
		result, err := SecretUnveilInput{VaultID: "vault-1", Name: "db-password"}.Call(t.Context(), fake, core.NoRequest{})
		require.NoError(t, err)
		// 値は整形せず、バイト列のまま出力する
		require.Equal(t, core.RawOutput("revealed-value"), result)
		require.Equal(t, "db-password", fake.unveilRequest.Name)
		require.Nil(t, fake.unveilRequest.Version, "secret-version not specified")
	})

	t.Run("passes secret-version", func(t *testing.T) {
		fake := &fakeSecretAPI{}
		version := 3
		_, err := SecretUnveilInput{VaultID: "vault-1", Name: "db-password", Version: &version}.Call(t.Context(), fake, core.NoRequest{})
		require.NoError(t, err)
		require.Equal(t, &version, fake.unveilRequest.Version)
	})

	t.Run("unveil error", func(t *testing.T) {
		fake := &fakeSecretAPI{unveilErr: errors.New("secret not found")}
		_, err := SecretUnveilInput{VaultID: "vault-1", Name: "missing"}.Call(t.Context(), fake, core.NoRequest{})
		require.ErrorContains(t, err, "secret not found")
	})
}

func TestSecretOpDelegatesVaultID(t *testing.T) {
	// secretOp は Vault ID をメソッド引数で受け取る SecretAPI 実装であることを確認します。
	var op SecretAPI = &secretOp{}
	require.NotNil(t, op)
}

// TestVaultCreateInputJSONRequestRoundTrip は --request JSON から SDK が送信する wire body
// までの変換 (round-trip) を検証します。decode だけでは捉えられない「エンコード時に落ちる」
// 欠落を wire body の検証で捉えます (ADR 0085)。
func TestVaultCreateInputJSONRequestRoundTrip(t *testing.T) {
	var recorded struct {
		method string
		path   string
		body   map[string]any
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		recorded.method, recorded.path = r.Method, r.URL.Path
		if len(data) > 0 {
			require.NoError(t, json.Unmarshal(data, &recorded.body), "request body = %s", data)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"is_ok":true,"Vault":{"ID":"sm-vault-1","CreatedAt":"2026-11-16T00:00:00Z","ModifiedAt":"2026-11-16T00:00:00Z","Name":"json-vault","Description":"json-description","KmsKeyID":"123456789012","Tags":["tag1"]}}`))
	}))
	t.Cleanup(server.Close)

	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	t.Setenv("SAKURA_ENDPOINTS_SECRETMANAGER", server.URL)

	requestPath := filepath.Join(t.TempDir(), "create-vault.json")
	requestJSON := `{"Name":"json-vault","Description":"json-description","KmsKeyID":"123456789012","Tags":["tag1","tag2"]}`
	require.NoError(t, os.WriteFile(requestPath, []byte(requestJSON), 0o600))

	var input VaultCreateInput
	input.PlainRequestFlag.Request = new("@" + requestPath)
	request, err := input.Request()
	require.NoError(t, err)
	api, err := NewVaultAPI(false)
	require.NoError(t, err)
	_, err = input.Call(t.Context(), api, request)
	require.NoError(t, err)

	require.Equal(t, "POST", recorded.method, "path = %s", recorded.path)
	vault, ok := recorded.body["Vault"].(map[string]any)
	require.True(t, ok, "wire body = %#v", recorded.body)
	require.Equal(t, "json-vault", vault["Name"], "wire body = %#v", recorded.body)
	require.Equal(t, "json-description", vault["Description"], "unexpected value")
	require.Equal(t, "123456789012", vault["KmsKeyID"], "unexpected value")
	require.Equal(t, []any{"tag1", "tag2"}, vault["Tags"], "unexpected value")
}
