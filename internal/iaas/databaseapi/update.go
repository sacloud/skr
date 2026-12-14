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

package databaseapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
	"github.com/sacloud/skr/internal/iaas/zones"
)

// UpdateInput はデータベースアプライアンスの更新の入力です。
// リクエスト JSON にパスワード (CommonSetting の UserPassword/ReplicaPassword など) が含まれる可能性があるため、
// JSON は保護したファイルまたは標準入力からのみ読み込みます。
// 更新は api 層の DatabaseOp を直接呼び、現在値の読み取りや送信内容のマージを行いません。
// 送信した内容で設定が置き換わるため、保持したい項目も含めて指定してください。
type UpdateInput struct {
	core.ProtectedRequestFlag `set:"request_help=API リクエスト JSON を @path.json または - (標準入力) で指定します。直接 JSON を書く方法は使えません。API の更新リクエストのフィールド: Name、Description、Tags、IconID、CommonSetting (WebUI、ServicePort、SourceNetwork、DefaultUser、UserPassword、ReplicaUser、ReplicaPassword)、BackupSetting (Time、DayOfWeek、Connect、Rotate)、Backupv2Setting (Time、DayOfWeek、Connect、Rotate)、ReplicationSetting (Model、IPAddress、Port、User、Password)、InterfaceSettings、MonitoringSuite (Enabled)。送信した内容で設定が置き換わるため、保持したい項目も含めて指定してください。read の応答の UserPassword と ReplicaPassword はマスク済みの値で返るため、実際のパスワードを指定してください。パスワードを含む JSON は保護したファイルか標準入力から渡してください。例: --request @db-update.json"`

	Zone string `name:"zone" help:"必須: 対象ゾーン名。例: --zone tk1v"`
	ID   int64  `name:"id" help:"必須: 更新するデータベースアプライアンスの ID (数値)。作成結果や find の出力にある ID です。"`
}

// Request は --request の JSON から更新リクエストを組み立てます。
// 更新は個別フラグを持たず、--request の指定を必須とします。
func (in UpdateInput) Request() (*iaas.DatabaseUpdateRequest, error) {
	if err := zones.ValidateSingleZone(in.Zone); err != nil {
		return nil, err
	}
	request := &iaas.DatabaseUpdateRequest{}
	decoded, err := in.DecodeRequest(request, false)
	if err != nil {
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	if in.ID == 0 {
		return nil, fmt.Errorf("--id が必要です")
	}
	return request, nil
}

// Call はデータベースアプライアンスを更新します。
func (in UpdateInput) Call(ctx context.Context, api API, request *iaas.DatabaseUpdateRequest) (any, error) {
	return api.Update(ctx, in.Zone, types.ID(in.ID), request)
}
