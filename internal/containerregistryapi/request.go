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

package containerregistryapi

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// readPasswordFile は保護されたファイルからパスワードを読み込みます。"-" は標準入力から読み込みます。
// エラーにはパスワードの値を含めません。
func readPasswordFile(path string) (string, error) {
	if path == "-" {
		return readPassword(os.Stdin, "read password from standard input")
	}
	file, err := os.Open(path) // #nosec G304 -- パスワードファイルのパスは CLI ユーザーが明示的に指定する。
	if err != nil {
		return "", fmt.Errorf("read password file: %w", err)
	}
	password, readErr := readPassword(file, "read password file")
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return "", errors.Join(readErr, wrapCloseError(closeErr))
	}
	return password, nil
}

func readPassword(reader io.Reader, operation string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(reader, 66))
	if err != nil {
		return "", fmt.Errorf("%s: %w", operation, err)
	}
	password := strings.TrimSuffix(string(data), "\n")
	password = strings.TrimSuffix(password, "\r")
	return password, nil
}

func wrapCloseError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("close password file: %w", err)
}
