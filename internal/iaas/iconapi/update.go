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

package iconapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
)

// UpdateInput は Update の入力です。
type UpdateInput struct {
	core.PlainRequestFlag `set:"request_help=UpdateRequest JSON を直接または @path.json で指定します。必須: ID。Name、Tags は API リクエストのフィールドです。省略した項目は空の既定値で送信します。個別フラグとは併用できません。例: --request='{\"ID\":123456789012,\"Name\":\"updated\",\"Tags\":[\"example\"]}'"`
	ID                    *int64    `name:"id" help:"必須: 更新するアイコンの ID (数値)。"`
	Name                  *string   `name:"name" help:"任意: 新しい名前。未指定時は空の値を API リクエストへ送信します。"`
	Tags                  *[]string `name:"tags" sep:"," help:"任意: タグ。カンマ区切りで指定します。未指定時は空配列を API リクエストへ送信します。"`
}

// Request は、--request の JSON または個別フラグから更新リクエストを組み立てます。
func (in UpdateInput) Request() (*UpdateRequest, error) {
	request := &UpdateRequest{}
	flagsSet := in.ID != nil || in.Name != nil || in.Tags != nil
	decoded, err := in.DecodeRequest(request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, nil
	}
	if in.ID == nil {
		return nil, fmt.Errorf("--id が必要です (--request JSON も指定できます)")
	}
	request.ID = types.ID(*in.ID)
	if in.Name != nil {
		request.Name = in.Name
	}
	if in.Tags != nil {
		tags := types.Tags(*in.Tags)
		request.Tags = &tags
	}
	return request, nil
}

// Call はアイコンを更新します。SDK の応答に ID がない場合は、リクエストの ID を補います。
func (in UpdateInput) Call(ctx context.Context, api API, request *UpdateRequest) (any, error) {
	result, err := api.UpdateWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf("Icon update returned no result")
	}
	if result.ID.IsEmpty() {
		result.ID = request.ID
	}
	return result, nil
}
