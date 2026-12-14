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
	"fmt"
	"os"
	"os/exec"

	"github.com/sacloud/skr/internal/core"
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

// Commands は skr secretmanager 配下のコマンド群です。
type Commands struct {
	Exec   core.Command[Unveiler, *ExecRequest, ExecInput]     `cmd:"" name:"exec" help:"Vault のシークレットを環境変数に設定してコマンドを実行します。--secret で指定したシークレットを取得し、現在の環境変数に重ねて COMMAND を実行します。同名の環境変数はシークレットの値で置き換えます。COMMAND の終了コードがそのまま終了コードになります。シークレットの値は標準出力にも標準エラー出力にも出力しません。例: skr secretmanager exec --vault-id 123456789012 --secret name=db-password -- ./my-app"`
	Export core.Command[Unveiler, *ExportRequest, ExportInput] `cmd:"" name:"export" help:"Vault のシークレットを POSIX シェルの export 文として標準出力へ出力します。値は単一引用符で囲みます。出力に秘密情報が含まれるため、リダイレクト先とシェル履歴の取り扱いに注意してください。--query と --query-raw は適用されません。例: eval \"$(skr secretmanager export --vault-id 123456789012 --secret name=db-password)\""`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory UnveilerFactory) Commands {
	var commands Commands
	commands.Exec.Input.lookPath = exec.LookPath
	commands.Exec.Input.environ = os.Environ
	commands.Exec.Input.replace = replaceProcess
	core.Bind(&commands.Exec, runtime, factory)
	core.Bind(&commands.Export, runtime, factory)
	return commands
}

// secretFlags は exec と export に共通するフラグです。
type secretFlags struct {
	VaultID string   `flag:"" name:"vault-id" required:"" placeholder:"VAULT_ID" help:"必須: シークレットが属する Vault のリソース ID。"`
	Secret  []string `flag:"" name:"secret" required:"" sep:"none" placeholder:"KEY=VALUE,..." help:"必須: 取得するシークレットをカンマ区切りの key=value で指定します。複数のシークレットは --secret を繰り返します。name=NAME (必須) はシークレット名、version=N はバージョン番号 (省略時は最新)、json=true は値を JSON オブジェクトとして解析しキーごとに環境変数へ展開する指定、prefix=PREFIX は環境変数名の先頭に付ける文字列です。環境変数名は prefix とシークレット名 (json=true の場合は JSON のキー) を連結し、英数字とアンダースコア以外をアンダースコアに置き換えて大文字にした名前です。例: --secret name=db-password --secret name=db-credentials,json=true,prefix=DB_"`
}

// ExecInput はシークレットを環境変数に設定してコマンドを実行します。
type ExecInput struct {
	core.NoRequestJSON
	secretFlags
	Command []string `arg:"" name:"command" passthrough:"" help:"実行するコマンドと引数。skr のフラグと区別するため -- の後ろに指定します。"`

	// 以下はコマンドの探索、現在の環境変数の取得、プロセスの置き換えです。
	// NewCommands が実際の処理を設定し、テストで差し替えます。
	lookPath func(string) (string, error)
	environ  func() []string
	replace  func(path string, argv []string, environ []string) error
}

// ExecRequest は exec が取得するシークレットと、実行するコマンドです。
type ExecRequest struct {
	VaultID string
	Specs   []SecretSpec
	// Path は実行するコマンドのパス、Argv はコマンド名を含む引数です。
	Path string
	Argv []string
}

// Request は入力を検証し、実行するコマンドを探索します。
// シークレットを取得する前に、不正な指定と実行できないコマンドを拒否します。
func (in ExecInput) Request() (*ExecRequest, error) {
	command := in.Command
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(command) == 0 {
		return nil, fmt.Errorf("実行するコマンドを -- の後ろに指定してください")
	}
	specs, err := ParseSecretSpecs(in.Secret)
	if err != nil {
		return nil, err
	}
	path, err := in.lookPath(command[0])
	if err != nil {
		return nil, fmt.Errorf("コマンド %q を実行できません: %w", command[0], err)
	}
	return &ExecRequest{VaultID: in.VaultID, Specs: specs, Path: path, Argv: command}, nil
}

// Call はシークレットを取得し、環境変数に重ねてコマンドを実行します。
// Unix 系 OS ではプロセスを置き換えるため、成功した場合は戻りません。
// それ以外の OS では、コマンドの終了コードを ExitError で返します。出力する値はありません。
func (in ExecInput) Call(ctx context.Context, api Unveiler, request *ExecRequest) (any, error) {
	envs, err := ResolveEnv(ctx, api, request.VaultID, request.Specs)
	if err != nil {
		return nil, err
	}
	return nil, in.replace(request.Path, request.Argv, MergeEnviron(in.environ(), envs))
}

// ExportInput はシークレットを export 文として出力します。
// 出力はシェルに読み込ませるテキストのため、--query と --query-raw は適用されません。
// 従来から指定を無視しているため、core.TextOutput による拒否はしません。
type ExportInput struct {
	core.NoRequestJSON
	secretFlags
}

// ExportRequest は export が取得するシークレットです。
type ExportRequest struct {
	VaultID string
	Specs   []SecretSpec
}

// Request は入力を検証します。
func (in ExportInput) Request() (*ExportRequest, error) {
	specs, err := ParseSecretSpecs(in.Secret)
	if err != nil {
		return nil, err
	}
	return &ExportRequest{VaultID: in.VaultID, Specs: specs}, nil
}

// Call はシークレットを取得し、export 文を返します。
// 全件の取得と変換に成功してから一度に書き出すため、途中で失敗した場合は何も出力しません。
func (in ExportInput) Call(ctx context.Context, api Unveiler, request *ExportRequest) (any, error) {
	envs, err := ResolveEnv(ctx, api, request.VaultID, request.Specs)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := WriteExport(&buffer, envs); err != nil {
		return nil, err
	}
	return core.RawOutput(buffer.Bytes()), nil
}
