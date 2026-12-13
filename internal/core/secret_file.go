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

package core

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// SecretTrim は、読み込んだ内容から除去する空白の範囲です。
type SecretTrim int

const (
	// SecretTrimNone は、内容をそのまま返します。
	SecretTrimNone SecretTrim = iota
	// SecretTrimSpace は、前後の空白文字をすべて除去します。
	SecretTrimSpace
	// SecretTrimLineEndings は、末尾に続く \r と \n をすべて除去します。
	SecretTrimLineEndings
	// SecretTrimOneLineEnding は、末尾の \n を 1 個、続けて末尾の \r を 1 個だけ除去します。
	SecretTrimOneLineEnding
)

// SecretFile は、秘密情報 (パスワード、API キー、秘密鍵など) をファイルまたは標準入力から読み込む
// フラグの読み込み方です。値を引数に直接指定する経路は持ちません。
// 受け付ける形式や改行の扱いはフラグごとに異なるため、呼び出し側がフィールドで選びます。
// エラーメッセージには、読み込んだ内容を含めません。
type SecretFile struct {
	// Flag は、エラーメッセージに示すフラグ名です (例: "--password-file")。
	Flag string
	// AtPath が true のとき、@path (ファイル) と - (標準入力) だけを受け付け、それ以外の指定を拒否します。
	// false のとき、- (標準入力) 以外の指定をファイルのパスとして扱います。
	AtPath bool
	// Trim は、読み込んだ内容から除去する空白の範囲です。
	Trim SecretTrim
	// RejectBlank が true のとき、空、または空白文字だけの内容をエラーにします。
	RejectBlank bool
	// MaxBytes が正のとき、先頭の MaxBytes バイトだけを読み込み、残りは読み捨てます。
	// 上限を超えたことはエラーにしないため、長さの検証は呼び出し側で行います。
	MaxBytes int64
	// HidePath が true のとき、ファイルの読み込みエラーにパスと OS のエラーを含めません。
	// 利用者がパスの代わりに秘密情報の値を誤って指定しても、値がエラーメッセージに出ないようにします。
	HidePath bool
}

// Read は、input の指定に従ってファイルまたは stdin から内容を読み込みます。
// input が - のときは stdin を EOF まで読み込みます。
func (s SecretFile) Read(input string, stdin io.Reader) ([]byte, error) {
	data, err := s.read(input, stdin)
	if err != nil {
		return nil, err
	}
	if s.RejectBlank && len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("%s: 内容が空です", s.Flag)
	}
	switch s.Trim {
	case SecretTrimSpace:
		data = bytes.TrimSpace(data)
	case SecretTrimLineEndings:
		data = bytes.TrimRight(data, "\r\n")
	case SecretTrimOneLineEnding:
		data = bytes.TrimSuffix(data, []byte("\n"))
		data = bytes.TrimSuffix(data, []byte("\r"))
	case SecretTrimNone:
	}
	return data, nil
}

func (s SecretFile) read(input string, stdin io.Reader) ([]byte, error) {
	if input == "-" {
		if stdin == nil {
			stdin = strings.NewReader("")
		}
		if err := claimStdin(stdin, s.Flag); err != nil {
			return nil, err
		}
		data, err := io.ReadAll(s.limit(stdin))
		if err != nil {
			return nil, fmt.Errorf("%s: 標準入力を読み込めません: %w", s.Flag, err)
		}
		return data, nil
	}
	path := input
	if s.AtPath {
		var ok bool
		path, ok = strings.CutPrefix(input, "@")
		if !ok {
			return nil, fmt.Errorf("%s には @path または - (標準入力) を指定してください。値を引数に直接指定することはできません", s.Flag)
		}
		if path == "" {
			return nil, fmt.Errorf("%s: @ の後ろにファイルのパスを指定してください", s.Flag)
		}
	} else if path == "" {
		return nil, fmt.Errorf("%s にファイルのパス、または - (標準入力) を指定してください", s.Flag)
	}
	data, err := s.readFile(path)
	if err != nil {
		if !s.HidePath {
			return nil, fmt.Errorf("%s: ファイルを読み込めません: %w", s.Flag, err)
		}
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("%s で指定されたファイルが存在しません", s.Flag)
		case errors.Is(err, fs.ErrPermission):
			return nil, fmt.Errorf("%s で指定されたファイルを読み取る権限がありません", s.Flag)
		default:
			return nil, fmt.Errorf("%s で指定されたファイルを読み込めません", s.Flag)
		}
	}
	return data, nil
}

func (s SecretFile) readFile(path string) ([]byte, error) {
	file, err := os.Open(path) // #nosec G304 -- パスは利用者がフラグに明示したものです。
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // 読み取り専用のファイルのクローズエラーは、読み込みの結果に影響しません。
	return io.ReadAll(s.limit(file))
}

func (s SecretFile) limit(reader io.Reader) io.Reader {
	if s.MaxBytes > 0 {
		return io.LimitReader(reader, s.MaxBytes)
	}
	return reader
}
