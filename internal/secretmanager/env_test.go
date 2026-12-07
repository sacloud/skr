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

package secretmanager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"

	v1 "github.com/sacloud/sacloud-sdk-go/api/secretmanager/apis/v1"
	"github.com/stretchr/testify/require"
)

// unveilCall は fakeUnveiler が受け取った呼び出しの記録です。
type unveilCall struct {
	VaultID string
	Name    string
	Version int // 0 は未指定 (最新)
}

// fakeUnveiler は "name" (最新) と "name:N" (バージョン指定) をキーに値を返します。
type fakeUnveiler struct {
	values map[string]string
	err    error
	calls  []unveilCall
}

func (f *fakeUnveiler) Unveil(_ context.Context, vaultID string, name string, version *int) (*v1.UnveilResponse, error) {
	call := unveilCall{VaultID: vaultID, Name: name}
	key := name
	if version != nil {
		call.Version = *version
		key = fmt.Sprintf("%s:%d", name, *version)
	}
	f.calls = append(f.calls, call)
	if f.err != nil {
		return nil, f.err
	}
	value, ok := f.values[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return &v1.UnveilResponse{Name: name, Value: value}, nil
}

func TestResolveEnv(t *testing.T) {
	//nolint:gosec // テスト用のダミー値で、認証情報ではありません。
	api := &fakeUnveiler{values: map[string]string{
		"db-password": "p@ss word",
		"api.key:2":   "old-key",
		"creds":       `{"host":"db.example.com","port":5432,"tls":true,"pass-word":"x"}`,
	}}
	envs, err := ResolveEnv(t.Context(), api, "vault-1", []SecretSpec{
		{Name: "db-password"},
		{Name: "api.key", Version: new(2), Prefix: "app-"},
		{Name: "creds", JSON: true, Prefix: "DB_"},
	})
	require.NoError(t, err)
	require.Equal(t, []EnvVar{
		{Name: "APP_API_KEY", Value: "old-key"},
		{Name: "DB_HOST", Value: "db.example.com"},
		{Name: "DB_PASSWORD", Value: "p@ss word"},
		{Name: "DB_PASS_WORD", Value: "x"},
		{Name: "DB_PORT", Value: "5432"},
		{Name: "DB_TLS", Value: "true"},
	}, envs)
	require.Equal(t, []unveilCall{
		{VaultID: "vault-1", Name: "db-password"},
		{VaultID: "vault-1", Name: "api.key", Version: 2},
		{VaultID: "vault-1", Name: "creds"},
	}, api.calls)
}

func TestResolveEnvKeepsNumberNotation(t *testing.T) {
	api := &fakeUnveiler{values: map[string]string{"n": `{"big":12345678901234567890,"ratio":1.50}`}}
	envs, err := ResolveEnv(t.Context(), api, "v", []SecretSpec{{Name: "n", JSON: true}})
	require.NoError(t, err)
	require.Equal(t, []EnvVar{{Name: "BIG", Value: "12345678901234567890"}, {Name: "RATIO", Value: "1.50"}}, envs)
}

func TestResolveEnvErrors(t *testing.T) {
	const secretValue = "do-not-print"
	for _, test := range []struct {
		name   string
		values map[string]string
		specs  []SecretSpec
		want   string
	}{
		{
			name:   "duplicate names",
			values: map[string]string{"a-b": secretValue, "a.b": secretValue},
			specs:  []SecretSpec{{Name: "a-b"}, {Name: "a.b"}},
			want:   "環境変数名 A_B が重複",
		},
		{
			name:   "duplicate between plain and json key",
			values: map[string]string{"host": secretValue, "c": `{"host":"do-not-print"}`},
			specs:  []SecretSpec{{Name: "host"}, {Name: "c", JSON: true}},
			want:   "環境変数名 HOST が重複",
		},
		{
			name:   "name starts with digit",
			values: map[string]string{"1password": secretValue},
			specs:  []SecretSpec{{Name: "1password"}},
			want:   "使用できません",
		},
		{
			name:   "not json",
			values: map[string]string{"c": secretValue},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "JSON オブジェクトとして解析できません",
		},
		{
			name:   "json array",
			values: map[string]string{"c": `["do-not-print"]`},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "JSON オブジェクトとして解析できません",
		},
		{
			name:   "json null",
			values: map[string]string{"c": `null`},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "JSON オブジェクトとして解析できません",
		},
		{
			name:   "json trailing data",
			values: map[string]string{"c": `{"a":"do-not-print"} {"b":"do-not-print"}`},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "余分なデータ",
		},
		{
			name:   "json nested value",
			values: map[string]string{"c": `{"a":{"b":"do-not-print"}}`},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "文字列、数値、真偽値のいずれでもありません",
		},
		{
			name:   "json null value",
			values: map[string]string{"c": `{"a":null}`},
			specs:  []SecretSpec{{Name: "c", JSON: true}},
			want:   "文字列、数値、真偽値のいずれでもありません",
		},
		{
			name:   "nul in value",
			values: map[string]string{"c": "do-not-print\x00x"},
			specs:  []SecretSpec{{Name: "c"}},
			want:   "NUL 文字",
		},
		{
			name:   "secret not found",
			values: map[string]string{},
			specs:  []SecretSpec{{Name: "missing"}},
			want:   `シークレット "missing" の取得に失敗しました`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ResolveEnv(t.Context(), &fakeUnveiler{values: test.values}, "v", test.specs)
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), secretValue)
		})
	}
}

func TestResolveEnvPropagatesAPIError(t *testing.T) {
	apiErr := errors.New("api failure")
	_, err := ResolveEnv(t.Context(), &fakeUnveiler{err: apiErr}, "v", []SecretSpec{{Name: "a"}})
	require.ErrorIs(t, err, apiErr)
}

func TestWriteExport(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, WriteExport(&out, []EnvVar{
		{Name: "A", Value: "plain"},
		{Name: "B", Value: "it's $HOME `id` \"q\"\nline2"},
		{Name: "C", Value: ""},
	}))
	require.Equal(t, "export A='plain'\nexport B='it'\\''s $HOME `id` \"q\"\nline2'\nexport C=''\n", out.String())
}

// TestWriteExportEvaluatesInShell は出力を実際のシェルで評価し、値が変化しないことを確認します。
func TestWriteExportEvaluatesInShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh が見つかりません")
	}
	value := "it's $HOME `id` \"q\" \\ ; & | * \nline2 "
	var script bytes.Buffer
	require.NoError(t, WriteExport(&script, []EnvVar{{Name: "SKR_TEST_VALUE", Value: value}}))
	script.WriteString("printf %s \"$SKR_TEST_VALUE\"\n")
	//nolint:gosec // 実行するのは LookPath で見つけた sh です。
	cmd := exec.CommandContext(t.Context(), sh)
	cmd.Stdin = &script
	out, err := cmd.Output()
	require.NoError(t, err)
	require.Equal(t, value, string(out))
}

func TestMergeEnviron(t *testing.T) {
	merged := MergeEnviron(
		[]string{"PATH=/bin", "DB_HOST=old", "DB_HOSTNAME=keep", "EMPTY="},
		[]EnvVar{{Name: "DB_HOST", Value: "new=1"}, {Name: "TOKEN", Value: "t"}},
	)
	require.Equal(t, []string{"PATH=/bin", "DB_HOSTNAME=keep", "EMPTY=", "DB_HOST=new=1", "TOKEN=t"}, merged)
}
