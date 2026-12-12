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

import "github.com/sacloud/skr/internal/core"

// passwordFile は --password-file の読み込み方です。末尾の改行を 1 個だけ除去します。
// 長さの上限を超えるパスワードは validatePassword で拒否するため、上限と改行の分だけを読み込みます。
var passwordFile = core.SecretFile{Flag: "--password-file", Trim: core.SecretTrimOneLineEnding, MaxBytes: 66}
