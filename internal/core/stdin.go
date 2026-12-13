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
	"fmt"
	"io"
	"reflect"
	"sync"
)

// stdinClaims は、読み込み元ごとに、その内容を最後まで読み込む項目の名前を記録します。
var stdinClaims = struct {
	sync.Mutex
	flags map[io.Reader]string
}{flags: map[io.Reader]string{}}

// ClaimStdin は、flag が stdin の内容を最後まで読み込むことを記録します。
// 同じ stdin をすでに別の項目が読み込んでいる場合はエラーを返します。
// 最初の読み込みが入力全体を消費し、後続の項目が空になるためです。
// - (標準入力) を受け付ける項目は、読み込む前に必ず呼び出します。
// SecretFile と --request の読み込みは、内部で呼び出します。
func ClaimStdin(stdin io.Reader, flag string) error {
	if reader, ok := stdin.(*cancelableReader); ok {
		stdin = reader.reader
	}
	if stdin == nil || !reflect.TypeOf(stdin).Comparable() {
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
