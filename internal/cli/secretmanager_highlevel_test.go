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
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	smmock "github.com/sacloud/sakumock/secretmanager"
)

func TestRunSecretManagerHelp(t *testing.T) {
	for _, test := range []struct {
		args []string
		want []string
	}{
		{
			args: []string{"secretmanager", "--help"},
			want: []string{"exec", "export", "secretmanager-api", "manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html"},
		},
		{
			args: []string{"secretmanager", "exec", "--help"},
			want: []string{"--vault-id", "--secret", "name=NAME", "version=N", "json=true", "prefix=PREFIX", "<command>", "終了コード"},
		},
		{
			args: []string{"secretmanager", "export", "--help"},
			want: []string{"--vault-id", "--secret", "name=NAME", "export 文", "単一引用符", "秘密情報", "--query"},
		},
	} {
		t.Run(strings.Join(test.args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, run(test.args, &stdout, &stderr), "stderr: %s", stderr.String())
			help := strings.Join(strings.Fields(stdout.String()), " ")
			for _, text := range test.want {
				require.Contains(t, help, text, "help output does not contain %q", text)
			}
		})
	}
}

func TestRunSecretManagerRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "export without vault", args: []string{"secretmanager", "export", "--secret", "name=a"}, want: "--vault-id"},
		{name: "export without secret", args: []string{"secretmanager", "export", "--vault-id", "v"}, want: "--secret"},
		{name: "export with colon syntax", args: []string{"secretmanager", "export", "--vault-id", "v", "--secret", "a:1:json"}, want: "key=value"},
		{name: "exec without command", args: []string{"secretmanager", "exec", "--vault-id", "v", "--secret", "name=a", "--"}, want: "実行するコマンド"},
		{name: "exec with unknown command", args: []string{"secretmanager", "exec", "--vault-id", "v", "--secret", "name=a", "--", "skr-test-missing-command"}, want: "実行できません"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 1, run(test.args, &stdout, &stderr))
			require.Contains(t, stderr.String(), test.want)
			require.Empty(t, stdout.String())
		})
	}
}

// secretManagerMockVault は sakumock にシークレットを登録した Vault を用意し、Vault ID を返します。
func secretManagerMockVault(t *testing.T, secrets map[string][]string) string {
	t.Helper()
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	server := smmock.NewTestServer(smmock.Config{})
	t.Cleanup(server.Close)
	t.Setenv("SAKURA_ENDPOINTS_SECRETMANAGER", server.TestURL())

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"secretmanager-api", "create-vault", "--name", "mock-vault", "--kms-key-id", "123456789012"}, &stdout, &stderr), "stderr: %s", stderr.String())
	var vault struct {
		ID string `json:"ID"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &vault))
	require.NotEmpty(t, vault.ID)

	dir := t.TempDir()
	for name, versions := range secrets {
		for _, value := range versions {
			valueFile := filepath.Join(dir, "value.txt")
			require.NoError(t, os.WriteFile(valueFile, []byte(value), 0o600))
			stdout.Reset()
			require.Equal(t, 0, run([]string{"secretmanager-api", "create-vault-secret", vault.ID, "--name", name, "--value-file", valueFile}, &stdout, &stderr), "stderr: %s", stderr.String())
		}
	}
	return vault.ID
}

func TestSecretManagerExportWithSakumock(t *testing.T) {
	vaultID := secretManagerMockVault(t, map[string][]string{
		"db-password": {"old-pass", "it's new"},
		"db-creds":    {`{"host":"db.example.com","port":5432}`},
	})

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{
		"secretmanager", "export", "--vault-id", vaultID,
		"--secret", "name=db-password",
		"--secret", "name=db-password,version=1,prefix=old-",
		"--secret", "name=db-creds,json=true,prefix=DB_",
	}, &stdout, &stderr), "stderr: %s", stderr.String())
	require.Empty(t, stderr.String())
	require.Equal(t, strings.Join([]string{
		`export DB_HOST='db.example.com'`,
		`export DB_PASSWORD='it'\''s new'`,
		`export DB_PORT='5432'`,
		`export OLD_DB_PASSWORD='old-pass'`,
		"",
	}, "\n"), stdout.String())

	// --query は適用されず、export 文のまま出力されます。
	stdout.Reset()
	require.Equal(t, 0, run([]string{
		"secretmanager", "export", "--vault-id", vaultID, "--secret", "name=db-password,version=1", "--query", ".",
	}, &stdout, &stderr), "stderr: %s", stderr.String())
	require.Equal(t, "export DB_PASSWORD='old-pass'\n", stdout.String())

	// 存在しないシークレットはエラーになり、取得済みの値も出力しません。
	stdout.Reset()
	require.Equal(t, 1, run([]string{
		"secretmanager", "export", "--vault-id", vaultID, "--secret", "name=db-password", "--secret", "name=missing",
	}, &stdout, &stderr))
	require.Contains(t, stderr.String(), `シークレット "missing" の取得に失敗しました`)
	require.Empty(t, stdout.String())
}

// TestSecretManagerExecWithSakumock は、テストバイナリを子プロセスとして起動し、その中で
// skr secretmanager exec を実行します。exec は成功するとプロセスを置き換えるため、
// テストプロセス自身では実行できません。sakumock から取得した値が環境変数として
// コマンドへ渡り、コマンドの終了コードがそのまま返ることを確認します。
func TestSecretManagerExecWithSakumock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh を使うため Windows では実行しません")
	}
	if args := os.Getenv("SKR_TEST_SECRETMANAGER_EXEC"); args != "" {
		var decoded []string
		require.NoError(t, json.Unmarshal([]byte(args), &decoded))
		os.Exit(run(decoded, os.Stdout, os.Stderr))
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh が見つかりません")
	}
	vaultID := secretManagerMockVault(t, map[string][]string{
		"db-password": {"p@ss word"},
		"db-creds":    {`{"host":"db.example.com"}`},
	})
	t.Setenv("DB_PASSWORD", "from-parent")

	args, err := json.Marshal([]string{
		"secretmanager", "exec", "--vault-id", vaultID,
		"--secret", "name=db-password",
		"--secret", "name=db-creds,json=true,prefix=DB_",
		"--", "sh", "-c", `printf '%s|%s|%s' "$DB_PASSWORD" "$DB_HOST" "$1"; exit 7`, "sh", "--arg",
	})
	require.NoError(t, err)
	//nolint:gosec // 実行するのはテストバイナリ自身です。
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSecretManagerExecWithSakumock$")
	cmd.Env = append(os.Environ(), "SKR_TEST_SECRETMANAGER_EXEC="+string(args))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "stderr: %s", stderr.String())
	require.Equal(t, 7, exitErr.ExitCode(), "stderr: %s", stderr.String())
	require.Equal(t, "p@ss word|db.example.com|--arg", string(out))
	require.Empty(t, stderr.String())
}
