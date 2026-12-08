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
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/alecthomas/kong"
)

// UnveilerFactory は API クライアントを構築して Unveiler を返します。
type UnveilerFactory func() (Unveiler, error)

// ExitError は exec で実行したコマンドの終了コードを CLI の終了コードとして
// 伝えるためのエラーです。CLI はメッセージを出力せず Code で終了します。
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("コマンドが終了コード %d で終了しました", e.Code)
}

// commandContext はコマンド専用の実行境界を作ります。割り込みシグナルで
// context がキャンセルされるため、シークレットの取得が続行しません。
func commandContext() (context.Context, func()) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Commands は skr secretmanager 配下のコマンド群です。
type Commands struct {
	Exec   ExecCommand   `cmd:"" name:"exec" help:"Vault のシークレットを環境変数に設定してコマンドを実行します。--secret で指定したシークレットを取得し、現在の環境変数に重ねて COMMAND を実行します。同名の環境変数はシークレットの値で置き換えます。COMMAND の終了コードがそのまま終了コードになります。シークレットの値は標準出力にも標準エラー出力にも出力しません。例: skr secretmanager exec --vault-id 123456789012 --secret name=db-password -- ./my-app"`
	Export ExportCommand `cmd:"" name:"export" help:"Vault のシークレットを POSIX シェルの export 文として標準出力へ出力します。値は単一引用符で囲みます。出力に秘密情報が含まれるため、リダイレクト先とシェル履歴の取り扱いに注意してください。--query と --query-raw は適用されません。例: eval \"$(skr secretmanager export --vault-id 123456789012 --secret name=db-password)\""`
}

// NewCommands は factory を各コマンドへ一括注入します。
func NewCommands(factory UnveilerFactory) Commands {
	return Commands{
		Exec:   ExecCommand{factory: factory, lookPath: exec.LookPath, environ: os.Environ, replace: replaceProcess},
		Export: ExportCommand{factory: factory},
	}
}

// secretFlags は exec と export に共通するフラグです。
type secretFlags struct {
	VaultID string   `flag:"" name:"vault-id" required:"" placeholder:"VAULT_ID" help:"必須: シークレットが属する Vault のリソース ID。"`
	Secret  []string `flag:"" name:"secret" required:"" sep:"none" placeholder:"KEY=VALUE,..." help:"必須: 取得するシークレットをカンマ区切りの key=value で指定します。複数のシークレットは --secret を繰り返します。name=NAME (必須) はシークレット名、version=N はバージョン番号 (省略時は最新)、json=true は値を JSON オブジェクトとして解析しキーごとに環境変数へ展開する指定、prefix=PREFIX は環境変数名の先頭に付ける文字列です。環境変数名は prefix とシークレット名 (json=true の場合は JSON のキー) を連結し、英数字とアンダースコア以外をアンダースコアに置き換えて大文字にした名前です。例: --secret name=db-password --secret name=db-credentials,json=true,prefix=DB_"`
}

// resolve はシークレットを取得して環境変数の一覧を返します。
func resolve(factory UnveilerFactory, vaultID string, specs []SecretSpec) ([]EnvVar, error) {
	if factory == nil {
		return nil, fmt.Errorf("API クライアントが設定されていません")
	}
	api, err := factory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := commandContext()
	defer cancel()
	return ResolveEnv(ctx, api, vaultID, specs)
}

// ExecCommand はシークレットを環境変数に設定してコマンドを実行します。
type ExecCommand struct {
	secretFlags
	Command []string `arg:"" name:"command" passthrough:"" help:"実行するコマンドと引数。skr のフラグと区別するため -- の後ろに指定します。"`

	factory  UnveilerFactory
	lookPath func(string) (string, error)
	environ  func() []string
	replace  func(path string, argv []string, environ []string) error
}

func (c *ExecCommand) Run(*kong.Context) error {
	command := c.Command
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(command) == 0 {
		return fmt.Errorf("実行するコマンドを -- の後ろに指定してください")
	}
	specs, err := ParseSecretSpecs(c.Secret)
	if err != nil {
		return err
	}
	// シークレットを取得する前に、実行できないコマンドを拒否します。
	path, err := c.lookPath(command[0])
	if err != nil {
		return fmt.Errorf("コマンド %q を実行できません: %w", command[0], err)
	}
	envs, err := resolve(c.factory, c.VaultID, specs)
	if err != nil {
		return err
	}
	return c.replace(path, command, MergeEnviron(c.environ(), envs))
}

// ExportCommand はシークレットを export 文として出力します。
type ExportCommand struct {
	secretFlags

	factory UnveilerFactory
}

func (c *ExportCommand) Run(kongCtx *kong.Context) error {
	specs, err := ParseSecretSpecs(c.Secret)
	if err != nil {
		return err
	}
	envs, err := resolve(c.factory, c.VaultID, specs)
	if err != nil {
		return err
	}
	return WriteExport(kongCtx.Stdout, envs)
}
