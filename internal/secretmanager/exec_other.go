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

//go:build !unix

package secretmanager

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// replaceProcess はプロセスの置き換えができない環境で、指定したコマンドを
// 子プロセスとして実行し、終了コードを ExitError で返します。
func replaceProcess(path string, argv []string, environ []string) error {
	//nolint:gosec // 実行するコマンドは利用者が引数で明示的に指定したものです。
	cmd := &exec.Cmd{
		Path:   path,
		Args:   argv,
		Env:    environ,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	// 共通の実行処理が登録した終了シグナルの通知を解除し、子プロセスの実行中は既定の動作に戻します。
	signal.Reset(syscall.SIGTERM)
	// 割り込みは子プロセスにも届くため、子プロセスの終了を待てるよう親では無視します。
	signal.Ignore(os.Interrupt)
	defer signal.Reset(os.Interrupt)
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return &ExitError{Code: exitErr.ExitCode()}
	}
	return err
}
