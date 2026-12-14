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
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"sync"
)

// Stdin は、コマンドが読み込む標準入力です。internal/core 以外は、os.Stdin の代わりにこの値を使います。
// 内容を最後まで読み込んだあとの読み込みは、空の結果ではなく ErrStdinConsumed になります。
// 複数の項目に - (標準入力) を指定すると、最初の読み込みが入力全体を消費し、後続の項目が空になるためです。
var Stdin io.Reader = &processStdin{}

// ErrStdinConsumed は、最後まで読み込んだ標準入力を、もう一度読み込もうとした場合のエラーです。
var ErrStdinConsumed = errors.New("標準入力はすでに最後まで読み込んでいます。- (標準入力) は 1 回の実行で 1 つの項目にだけ指定できます")

// processStdin は、読み込みのたびに os.Stdin を参照し、EOF を 1 回返したあとの読み込みを ErrStdinConsumed にします。
// テストが os.Stdin を差し替えた場合は、差し替え後のファイルを新しい入力として扱います。
type processStdin struct {
	mu       sync.Mutex
	file     *os.File
	consumed bool
}

func (r *processStdin) Read(p []byte) (int, error) {
	r.mu.Lock()
	if r.file != os.Stdin {
		r.file = os.Stdin
		r.consumed = false
	}
	file, consumed := r.file, r.consumed
	r.mu.Unlock()
	if consumed {
		return 0, ErrStdinConsumed
	}
	n, err := file.Read(p)
	if errors.Is(err, io.EOF) {
		r.mu.Lock()
		if r.file == file {
			r.consumed = true
		}
		r.mu.Unlock()
	}
	return n, err
}

// stdinClaims は、読み込み元ごとに、その内容を最後まで読み込む項目の名前を記録します。
// 記録は 1 回のコマンドの実行の間だけ保持します。
var stdinClaims = struct {
	sync.Mutex
	flags map[io.Reader]string
}{flags: map[io.Reader]string{}}

// resetStdinClaims は、標準入力を読み込んだ項目の記録を消去します。
// 記録をコマンドの実行単位にするため、core.Command が実行の最初に呼び出します。
func resetStdinClaims() {
	stdinClaims.Lock()
	defer stdinClaims.Unlock()
	clear(stdinClaims.flags)
}

// claimStdin は、flag が stdin の内容を最後まで読み込むことを記録します。
// 同じ stdin をすでに別の項目が読み込んでいる場合は、両方の項目の名前を示すエラーを返します。
// 読み込みの二重指定そのものは Stdin が拒否します。この関数は、SecretFile と --request の
// エラーメッセージに、先に読み込んだ項目の名前を示すためのものです。
func claimStdin(stdin io.Reader, flag string) error {
	if reader, ok := stdin.(*cancelableReader); ok {
		stdin = reader.reader
	}
	if _, ok := stdin.(*processStdin); ok {
		stdin = os.Stdin
	}
	// 型が比較可能でも、interface のフィールドに比較できない値を持つ場合があるため、値で判定します。
	if stdin == nil || !reflect.ValueOf(stdin).Comparable() {
		return nil
	}
	stdinClaims.Lock()
	defer stdinClaims.Unlock()
	if claimed, ok := stdinClaims.flags[stdin]; ok {
		return fmt.Errorf("%s: 標準入力は %s がすでに読み込んでいます。- (標準入力) は 1 回の実行で 1 つの項目にだけ指定できます", flag, claimed)
	}
	stdinClaims.flags[stdin] = flag
	return nil
}
