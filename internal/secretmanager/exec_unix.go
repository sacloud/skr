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

//go:build unix

package secretmanager

import "syscall"

// replaceProcess は現在のプロセスを指定したコマンドへ置き換えます。
// 成功した場合は戻りません。
func replaceProcess(path string, argv []string, environ []string) error {
	//nolint:gosec // 実行するコマンドは利用者が引数で明示的に指定したものです。
	return syscall.Exec(path, argv, environ)
}
