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

package monitoringsuiteapi

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/sacloud/skr/internal/core"
)

// AlertProjectListHistoriesInput は ListHistories の入力です。
// SDK の params 型が配列の絞り込みを持つため、個別フラグから API の引数を組み立てます。
type AlertProjectListHistoriesInput struct {
	core.NoRequestJSON
	ProjectID string     `arg:"" name:"project-id" help:"アラートプロジェクトのリソース ID。"`
	Count     *int       `name:"count" help:"任意: 1 回の取得件数。"`
	From      *int       `name:"from" help:"任意: 取得開始位置 (0 開始)。"`
	Open      *bool      `name:"open" help:"任意: 未解決アラートのみを取得します。"`
	Severity  *string    `name:"severity" help:"任意: 重要度で絞り込みます。critical、warning のいずれか。"`
	StartsAt  *time.Time `name:"starts-at" help:"任意: 発生日時で絞り込みます。RFC3339 形式で指定します。"`
}

// Request は、API リクエストを持たない操作のため空の値を返します。
func (in AlertProjectListHistoriesInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はアラート履歴を一覧で取得します。
func (in AlertProjectListHistoriesInput) Call(ctx context.Context, api AlertProjectAPI, _ core.NoRequest) (any, error) {
	return api.ListHistories(ctx, in.ProjectID, in.Count, in.From, in.Open, in.Severity, in.StartsAt)
}

// NotificationTargetCreateInput は Create の入力です。
// 通知先 URL は秘密情報を含み得るため、--request は @path (ファイル) または - (標準入力) に限ります。
type NotificationTargetCreateInput struct {
	core.ProtectedCustomRequestFlag `set:"request_help=ServiceType と URL は必須です。API リクエストにないフィールドを含む JSON はエラーにします。Description は任意です。例: {\"ServiceType\":\"SAKURA_SIMPLE_NOTICE\",\"URL\":\"https://example.test/hook\"}"`
	ProjectID                       string  `arg:"" name:"project-id" help:"アラートプロジェクトのリソース ID。"`
	ServiceType                     *string `name:"service-type" help:"必須: サービス種別。SAKURA_SIMPLE_NOTICE。"`
	URL                             *string `name:"url" help:"必須: 通知先 URL。"`
	Description                     *string `name:"description" help:"任意: 説明。"`
}

// NotificationTargetCreateRequest は通知先の作成内容です。
// 通知先 URL は SDK の params 型ではパース済みの値を保持するため、文字列のまま受け取り、API 呼び出しの直前に検証します。
type NotificationTargetCreateRequest struct {
	ServiceType string
	URL         string
	Description *string
}

// notificationTargetCreateJSON は --request の JSON を受け取る中間型です。
type notificationTargetCreateJSON struct {
	ServiceType *string `json:"ServiceType"`
	URL         *string `json:"URL"`
	Description *string `json:"Description"`
}

// Request は、--request の JSON または個別フラグから通知先の作成内容を組み立てます。
func (in NotificationTargetCreateInput) Request() (NotificationTargetCreateRequest, error) {
	flagsSet := in.ServiceType != nil || in.URL != nil || in.Description != nil
	var fromJSON notificationTargetCreateJSON
	decoded, err := in.DecodeRequest(core.DecodeStrictRequest, &fromJSON, flagsSet)
	if err != nil {
		return NotificationTargetCreateRequest{}, err
	}
	if decoded {
		if fromJSON.ServiceType == nil {
			return NotificationTargetCreateRequest{}, fmt.Errorf("ServiceType は必須です")
		}
		if fromJSON.URL == nil {
			return NotificationTargetCreateRequest{}, fmt.Errorf("URL は必須です")
		}
		return NotificationTargetCreateRequest{
			ServiceType: *fromJSON.ServiceType,
			URL:         *fromJSON.URL,
			Description: fromJSON.Description,
		}, nil
	}
	if in.ServiceType == nil {
		return NotificationTargetCreateRequest{}, fmt.Errorf("--service-type が必要です")
	}
	if in.URL == nil {
		return NotificationTargetCreateRequest{}, fmt.Errorf("--url が必要です")
	}
	return NotificationTargetCreateRequest{
		ServiceType: *in.ServiceType,
		URL:         *in.URL,
		Description: in.Description,
	}, nil
}

// Call は通知先を作成します。URL の形式は API 実装側で検証します。
func (in NotificationTargetCreateInput) Call(ctx context.Context, api NotificationTargetAPI, request NotificationTargetCreateRequest) (any, error) {
	return api.Create(ctx, in.ProjectID, request.ServiceType, request.URL, request.Description)
}

// parseNotificationTargetURL は通知先 URL がスキームとホストを含む形式かを検証して解析します。
func parseNotificationTargetURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("--url: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("--url: スキームとホストを含む URL を指定してください")
	}
	return parsed, nil
}
