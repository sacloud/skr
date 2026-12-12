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

package licenseinfoapi

import (
	"context"

	"github.com/sacloud/skr/internal/core"
)

// FindInput は Find の入力です。
type FindInput struct {
	core.PlainRequestFlag `set:"request_help=任意: API リクエスト JSON を直接または @path.json で指定します。Filter、Sort、Include、Exclude は JSON で指定できます。Count と From は --count、--from でも指定できます。省略時は一覧を取得します。--request と個別フラグは併用できません。"`
	Count                 *int `name:"count" help:"任意: 取得件数です。"`
	From                  *int `name:"from" help:"任意: 取得開始位置です。"`
}

// Request は、--request の JSON または個別フラグから検索リクエストを組み立てます。
func (in FindInput) Request() (*FindRequest, error) {
	request := &FindRequest{}
	flagsSet := in.Count != nil || in.From != nil
	decoded, err := in.DecodeRequest(request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, nil
	}
	if in.Count != nil {
		request.Count = *in.Count
	}
	if in.From != nil {
		request.From = *in.From
	}
	return request, nil
}

// Call はライセンス情報を検索します。
func (in FindInput) Call(ctx context.Context, api API, request *FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}
