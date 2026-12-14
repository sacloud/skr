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

package zoneapi

import (
	"context"

	"github.com/sacloud/skr/internal/core"
)

// FindInput は Find の入力です。
type FindInput struct {
	core.PlainRequestFlag `set:"request_help=任意: FindRequest JSON を直接または @path.json で指定します。Names、Sort、Count、From で検索条件を指定できます。省略時はゾーン一覧を取得します。"`
}

// Request は、--request の JSON から検索リクエストを組み立てます。--request を省略した場合は空の検索条件を返します。
func (in FindInput) Request() (*FindRequest, error) {
	request := &FindRequest{}
	if _, err := in.DecodeRequest(request, false); err != nil {
		return nil, err
	}
	return request, nil
}

// Call はゾーン一覧を取得します。
func (in FindInput) Call(ctx context.Context, api API, request *FindRequest) (any, error) {
	return api.FindWithContext(ctx, request)
}
