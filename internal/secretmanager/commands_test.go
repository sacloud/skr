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
	"errors"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

// execRecord は差し替えた replace が受け取った引数の記録です。
type execRecord struct {
	path    string
	argv    []string
	environ []string
	called  bool
}

// runCommands は Commands を kong で解析して実行します。exec のプロセス置き換えは
// record への記録に差し替えます。
func runCommands(t *testing.T, api Unveiler, record *execRecord, replaceErr error, args ...string) (string, error) {
	t.Helper()
	commands := NewCommands(func() (Unveiler, error) { return api, nil })
	commands.Exec.lookPath = func(name string) (string, error) {
		if name == "missing-command" {
			return "", errors.New("not found")
		}
		return "/usr/bin/" + name, nil
	}
	commands.Exec.environ = func() []string { return []string{"PATH=/bin", "DB_PASSWORD=from-parent"} }
	commands.Exec.replace = func(path string, argv []string, environ []string) error {
		*record = execRecord{path: path, argv: argv, environ: environ, called: true}
		return replaceErr
	}
	var stdout bytes.Buffer
	parser, err := kong.New(&commands, kong.Writers(&stdout, &stdout), kong.Exit(func(int) {}))
	require.NoError(t, err)
	ctx, err := parser.Parse(args)
	if err != nil {
		return stdout.String(), err
	}
	err = ctx.Run()
	return stdout.String(), err
}

func TestExecCommand(t *testing.T) {
	//nolint:gosec // テスト用のダミー値で、認証情報ではありません。
	api := &fakeUnveiler{values: map[string]string{
		"db-password": "s3cret",
		"creds:1":     `{"user":"app"}`,
	}}
	var record execRecord
	stdout, err := runCommands(t, api, &record, nil,
		"exec", "--vault-id", "vault-1",
		"--secret", "name=db-password",
		"--secret", "name=creds,version=1,json=true,prefix=DB_",
		"--", "my-app", "--flag", "-x", "--", "arg")
	require.NoError(t, err)
	require.Empty(t, stdout, "exec はシークレットを出力しません")
	require.True(t, record.called)
	require.Equal(t, "/usr/bin/my-app", record.path)
	require.Equal(t, []string{"my-app", "--flag", "-x", "--", "arg"}, record.argv)
	require.Equal(t, []string{"PATH=/bin", "DB_PASSWORD=s3cret", "DB_USER=app"}, record.environ)
	require.Equal(t, []unveilCall{
		{VaultID: "vault-1", Name: "db-password"},
		{VaultID: "vault-1", Name: "creds", Version: 1},
	}, api.calls)
}

func TestExecCommandPropagatesExitCode(t *testing.T) {
	api := &fakeUnveiler{values: map[string]string{"a": "v"}}
	var record execRecord
	_, err := runCommands(t, api, &record, &ExitError{Code: 42},
		"exec", "--vault-id", "v", "--secret", "name=a", "--", "my-app")
	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, 42, exitErr.Code)
}

func TestExecCommandErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "no command", args: []string{"exec", "--vault-id", "v", "--secret", "name=a"}, want: "command"},
		{name: "only separator", args: []string{"exec", "--vault-id", "v", "--secret", "name=a", "--"}, want: "実行するコマンドを -- の後ろに指定してください"},
		{name: "missing vault", args: []string{"exec", "--secret", "name=a", "--", "my-app"}, want: "--vault-id"},
		{name: "missing secret", args: []string{"exec", "--vault-id", "v", "--", "my-app"}, want: "--secret"},
		{name: "invalid secret", args: []string{"exec", "--vault-id", "v", "--secret", "a", "--", "my-app"}, want: "key=value"},
		{name: "command not found", args: []string{"exec", "--vault-id", "v", "--secret", "name=a", "--", "missing-command"}, want: `コマンド "missing-command" を実行できません`},
		{name: "secret not found", args: []string{"exec", "--vault-id", "v", "--secret", "name=missing", "--", "my-app"}, want: "取得に失敗しました"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeUnveiler{values: map[string]string{"a": "v"}}
			var record execRecord
			_, err := runCommands(t, api, &record, nil, test.args...)
			require.ErrorContains(t, err, test.want)
			require.False(t, record.called, "エラー時はコマンドを実行しません")
		})
	}
}

// TestExecCommandChecksCommandBeforeUnveil は、実行できないコマンドや不正な指定では
// シークレットを取得しないことを確認します。
func TestExecCommandChecksCommandBeforeUnveil(t *testing.T) {
	for _, args := range [][]string{
		{"exec", "--vault-id", "v", "--secret", "name=a", "--", "missing-command"},
		{"exec", "--vault-id", "v", "--secret", "name=a", "--secret", "name=b,version=x", "--", "my-app"},
	} {
		api := &fakeUnveiler{values: map[string]string{"a": "v"}}
		var record execRecord
		_, err := runCommands(t, api, &record, nil, args...)
		require.Error(t, err)
		require.Empty(t, api.calls)
	}
}

func TestExportCommand(t *testing.T) {
	//nolint:gosec // テスト用のダミー値で、認証情報ではありません。
	api := &fakeUnveiler{values: map[string]string{
		"db-password": "it's",
		"creds":       `{"user":"app","port":5432}`,
	}}
	var record execRecord
	stdout, err := runCommands(t, api, &record, nil,
		"export", "--vault-id", "vault-1",
		"--secret", "name=db-password",
		"--secret", "name=creds,json=true,prefix=DB_")
	require.NoError(t, err)
	require.Equal(t, "export DB_PASSWORD='it'\\''s'\nexport DB_PORT='5432'\nexport DB_USER='app'\n", stdout)
	require.False(t, record.called)
}

func TestExportCommandErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "missing vault", args: []string{"export", "--secret", "name=a"}, want: "--vault-id"},
		{name: "missing secret", args: []string{"export", "--vault-id", "v"}, want: "--secret"},
		{name: "invalid secret", args: []string{"export", "--vault-id", "v", "--secret", "name=a,json=1"}, want: "json は true または false"},
		{name: "secret not found", args: []string{"export", "--vault-id", "v", "--secret", "name=missing"}, want: "取得に失敗しました"},
		{name: "positional argument", args: []string{"export", "--vault-id", "v", "--secret", "name=a", "env"}, want: "unexpected argument"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeUnveiler{values: map[string]string{"a": "do-not-print"}}
			var record execRecord
			stdout, err := runCommands(t, api, &record, nil, test.args...)
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, stdout, "do-not-print")
		})
	}
}

func TestCommandsRequireFactory(t *testing.T) {
	commands := NewCommands(nil)
	commands.Export.VaultID = "v"
	commands.Export.Secret = []string{"name=a"}
	require.ErrorContains(t, commands.Export.Run(nil), "API クライアントが設定されていません")

	factoryErr := errors.New("factory failure")
	commands = NewCommands(func() (Unveiler, error) { return nil, factoryErr })
	commands.Export.VaultID = "v"
	commands.Export.Secret = []string{"name=a"}
	require.ErrorIs(t, commands.Export.Run(nil), factoryErr)
}
