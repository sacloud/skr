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
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/core"
)

// execRecord は差し替えた replace が受け取った引数の記録です。
type execRecord struct {
	path    string
	argv    []string
	environ []string
	called  bool
}

// newExecInput は、コマンドの探索、環境変数の取得、プロセスの置き換えを差し替えた入力を返します。
// プロセスの置き換えは record への記録に差し替え、replaceErr を返します。
func newExecInput(record *execRecord, replaceErr error, vaultID string, secrets []string, command ...string) ExecInput {
	in := ExecInput{Command: command,
		VaultID: vaultID,
		Secret:  secrets,
		lookPath: func(name string) (string, error) {
			if name == "missing-command" {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + name, nil
		},
		environ: func() []string { return []string{"PATH=/bin", "DB_PASSWORD=from-parent"} },
		replace: func(path string, argv []string, environ []string) error {
			*record = execRecord{path: path, argv: argv, environ: environ, called: true}
			return replaceErr
		}}
	return in
}

func newExportInput(vaultID string, secrets ...string) ExportInput {
	var in ExportInput
	in.VaultID = vaultID
	in.Secret = secrets
	return in
}

func TestExecInput(t *testing.T) {
	//nolint:gosec // テスト用のダミー値で、認証情報ではありません。
	api := &fakeUnveiler{values: map[string]string{
		"db-password": "s3cret",
		"creds:1":     `{"user":"app"}`,
	}}
	var record execRecord
	// kong は passthrough の引数の先頭に区切りの -- を残して渡します。
	in := newExecInput(&record, nil, "vault-1",
		[]string{"name=db-password", "name=creds,version=1,json=true,prefix=DB_"},
		"--", "my-app", "--flag", "-x", "--", "arg")
	request, err := in.Request()
	require.NoError(t, err)
	require.Equal(t, "/usr/bin/my-app", request.Path)
	require.Equal(t, []string{"my-app", "--flag", "-x", "--", "arg"}, request.Argv)
	require.False(t, record.called, "Request はコマンドを実行しません")

	result, err := in.Call(t.Context(), api, request)
	require.NoError(t, err)
	require.Nil(t, result, "exec はシークレットを出力しません")
	require.True(t, record.called)
	require.Equal(t, "/usr/bin/my-app", record.path)
	require.Equal(t, []string{"my-app", "--flag", "-x", "--", "arg"}, record.argv)
	require.Equal(t, []string{"PATH=/bin", "DB_PASSWORD=s3cret", "DB_USER=app"}, record.environ)
	require.Equal(t, []unveilCall{
		{VaultID: "vault-1", Name: "db-password"},
		{VaultID: "vault-1", Name: "creds", Version: 1},
	}, api.calls)
}

func TestExecInputWithoutSeparator(t *testing.T) {
	var record execRecord
	in := newExecInput(&record, nil, "v", []string{"name=a"}, "my-app", "arg")
	request, err := in.Request()
	require.NoError(t, err)
	require.Equal(t, []string{"my-app", "arg"}, request.Argv)
}

func TestExecInputPropagatesExitCode(t *testing.T) {
	api := &fakeUnveiler{values: map[string]string{"a": "v"}}
	var record execRecord
	in := newExecInput(&record, &ExitError{Code: 42}, "v", []string{"name=a"}, "--", "my-app")
	request, err := in.Request()
	require.NoError(t, err)
	result, err := in.Call(t.Context(), api, request)
	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, 42, exitErr.Code)
	require.Nil(t, result)
}

// TestExecInputRequestErrors は、不正な指定と実行できないコマンドを Request が拒否することを確認します。
// Request は API クライアントを受け取らないため、これらのエラーではシークレットを取得しません。
func TestExecInputRequestErrors(t *testing.T) {
	for _, test := range []struct {
		name    string
		secrets []string
		command []string
		want    string
	}{
		{name: "no command", secrets: []string{"name=a"}, want: "実行するコマンドを -- の後ろに指定してください"},
		{name: "only separator", secrets: []string{"name=a"}, command: []string{"--"}, want: "実行するコマンドを -- の後ろに指定してください"},
		{name: "invalid secret", secrets: []string{"a"}, command: []string{"--", "my-app"}, want: "key=value"},
		{name: "invalid version", secrets: []string{"name=a", "name=b,version=x"}, command: []string{"--", "my-app"}, want: "version"},
		{name: "command not found", secrets: []string{"name=a"}, command: []string{"--", "missing-command"}, want: `コマンド "missing-command" を実行できません`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var record execRecord
			in := newExecInput(&record, nil, "v", test.secrets, test.command...)
			_, err := in.Request()
			require.ErrorContains(t, err, test.want)
			require.False(t, record.called, "エラー時はコマンドを実行しません")
		})
	}
}

func TestExecInputDoesNotRunCommandWhenUnveilFails(t *testing.T) {
	api := &fakeUnveiler{values: map[string]string{"a": "v"}}
	var record execRecord
	in := newExecInput(&record, nil, "v", []string{"name=missing"}, "--", "my-app")
	request, err := in.Request()
	require.NoError(t, err)
	_, err = in.Call(t.Context(), api, request)
	require.ErrorContains(t, err, "取得に失敗しました")
	require.False(t, record.called, "エラー時はコマンドを実行しません")
}

func TestExportInput(t *testing.T) {
	//nolint:gosec // テスト用のダミー値で、認証情報ではありません。
	api := &fakeUnveiler{values: map[string]string{
		"db-password": "it's",
		"creds":       `{"user":"app","port":5432}`,
	}}
	in := newExportInput("vault-1", "name=db-password", "name=creds,json=true,prefix=DB_")
	request, err := in.Request()
	require.NoError(t, err)
	result, err := in.Call(t.Context(), api, request)
	require.NoError(t, err)
	// 整形を通さずに書き出すため、RawOutput で返します。
	require.Equal(t, core.RawOutput("export DB_PASSWORD='it'\\''s'\nexport DB_PORT='5432'\nexport DB_USER='app'\n"), result)
	require.Equal(t, []unveilCall{
		{VaultID: "vault-1", Name: "db-password"},
		{VaultID: "vault-1", Name: "creds"},
	}, api.calls)
}

func TestExportInputRequestErrors(t *testing.T) {
	_, err := newExportInput("v", "name=a,json=1").Request()
	require.ErrorContains(t, err, "json は true または false")
}

// TestExportInputReturnsNothingOnFailure は、一部の取得に失敗した場合に、
// 取得済みの値も返さないことを確認します。
func TestExportInputReturnsNothingOnFailure(t *testing.T) {
	api := &fakeUnveiler{values: map[string]string{"a": "do-not-print"}}
	in := newExportInput("v", "name=a", "name=missing")
	request, err := in.Request()
	require.NoError(t, err)
	result, err := in.Call(t.Context(), api, request)
	require.ErrorContains(t, err, "取得に失敗しました")
	require.Nil(t, result)
}
