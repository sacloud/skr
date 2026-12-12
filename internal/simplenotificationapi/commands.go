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

package simplenotificationapi

import (
	"context"
	"fmt"

	simplenotification "github.com/sacloud/sacloud-sdk-go/api/simple-notification"
	v1 "github.com/sacloud/sacloud-sdk-go/api/simple-notification/apis/v1"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

// Commands は Simple Notification API のコマンド群です。CommonServiceItem 操作は
// Kong の embed で展開して、1 階層のフラットなコマンド構造にしています。
type Commands struct {
	CommonServiceItem CommonServiceItemCommands `embed:""`
	History           HistoryCommands           `embed:""`
}

// NewCommonServiceItemAPI は --provider-class で指定された種別に対応する API 操作を返します。
// 種別ごとの SDK 操作は、一覧操作の Provider.Class 絞り込みと、作成・更新時の
// リクエストへの Provider.Class 設定を行います。読み取りと削除は ID で直接操作するため
// 種別に依存しません。
func NewCommonServiceItemAPI(trace bool, providerClass string) (CommonServiceItemAPI, error) {
	class, err := parseProviderClass(providerClass)
	if err != nil {
		return nil, err
	}
	client, err := NewClient(trace)
	if err != nil {
		return nil, err
	}
	return selectCommonServiceItemOp(class, client), nil
}

// NewHistoryAPI は通知履歴の API 操作を構築します。
func NewHistoryAPI(trace bool) (HistoryAPI, error) {
	client, err := NewClient(trace)
	if err != nil {
		return nil, err
	}
	return simplenotification.NewHistoryOp(client), nil
}

// parseProviderClass は --provider-class の値を ProviderClass に変換し、
// 未対応の値をエラーにします。
func parseProviderClass(value string) (v1.CommonServiceItemProviderClass, error) {
	switch v1.CommonServiceItemProviderClass(value) {
	case v1.CommonServiceItemProviderClassSaknoticedestination,
		v1.CommonServiceItemProviderClassSaknoticegroup,
		v1.CommonServiceItemProviderClassSaknoticerouting:
		return v1.CommonServiceItemProviderClass(value), nil
	default:
		return "", fmt.Errorf("--provider-class には saknoticedestination、saknoticegroup、saknoticerouting のいずれかを指定してください")
	}
}

// selectCommonServiceItemOp は種別に対応する SDK 操作を選択します。通知先は
// メールアドレスや Webhook URL が含まれ得るエラーを保護する adapter で包みます。
func selectCommonServiceItemOp(class v1.CommonServiceItemProviderClass, client *v1.Client) CommonServiceItemAPI {
	switch class {
	case v1.CommonServiceItemProviderClassSaknoticedestination:
		return destinationAdapter{simplenotification.NewDestinationOp(client)}
	case v1.CommonServiceItemProviderClassSaknoticegroup:
		return simplenotification.NewGroupOp(client)
	default:
		return simplenotification.NewRoutingOp(client)
	}
}

// commonServiceItemStatusReader は通知先のステータス確認をサポートする API 操作が
// 実装するメソッドです。ステータス確認は通知先のみに存在するため、共通の API
// interface には含まれません。
type commonServiceItemStatusReader interface {
	ReadStatus(context.Context, string) (*v1.CheckDestinationStatusResponse, error)
}

// notificationMessageSender はメッセージ送信をサポートする API 操作が実装するメソッドです。
// メッセージ送信は通知先グループのみに存在するため、共通の API interface には含まれません。
type notificationMessageSender interface {
	SendMessage(context.Context, string, v1.SendNotificationRequest) (*v1.SendNotificationResponse, error)
}

// routingReorderer はルーティング順序の変更をサポートする API 操作が実装するメソッドです。
// 順序変更はルーティング設定のみに存在するため、共通の API interface には含まれません。
type routingReorderer interface {
	Reorder(context.Context, v1.ReorderNotificationRoutingRequest) (*v1.ReorderNotificationRoutingAccepted, error)
}

// notificationSourceLister は通知元の一覧取得をサポートする API 操作が実装するメソッドです。
// 通知元の一覧はルーティング設定のみに存在するため、共通の API interface には含まれません。
type notificationSourceLister interface {
	ListSource(context.Context) (*v1.ListNotificationSourcesResponse, error)
}

// CommonServiceItemReadStatusInput は ReadStatus の入力です。ステータス確認は通知先専用の操作のため
// --provider-class を持たず、種別を saknoticedestination に固定します。
type CommonServiceItemReadStatusInput struct {
	ID string `arg:"" help:"ステータスを確認する通知先 ID。"`
	core.NoRequestJSON
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemReadStatusInput) FactoryArguments() string {
	return string(v1.CommonServiceItemProviderClassSaknoticedestination)
}

// Request は入力を検証して API リクエストを組み立てます。ステータス確認にリクエストはありません。
func (in CommonServiceItemReadStatusInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は通知先の送信可否ステータスを取得します。
func (in CommonServiceItemReadStatusInput) Call(ctx context.Context, api CommonServiceItemAPI, _ core.NoRequest) (any, error) {
	statusOp, ok := api.(commonServiceItemStatusReader)
	if !ok {
		return nil, fmt.Errorf("ステータスの確認は通知先 (saknoticedestination) に対してのみ実行できます")
	}
	return statusOp.ReadStatus(ctx, in.ID)
}

// CommonServiceItemSendMessageInput は SendMessage の入力です。メッセージ送信は通知先グループ専用の操作のため
// --provider-class を持たず、種別を saknoticegroup に固定します。
type CommonServiceItemSendMessageInput struct {
	core.PlainRequestFlag `set:"request_help=Message を含む JSON を指定するか、--message を指定します。例: send-notification GROUP-ID --message 'テスト通知'"`
	ID                    string  `arg:"" help:"送信先の通知先グループ ID。通知先 ID ではありません。"`
	Message               *string `name:"message" help:"必須: 通知するメッセージ。API の Message フィールドに対応します。"`
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemSendMessageInput) FactoryArguments() string {
	return string(v1.CommonServiceItemProviderClassSaknoticegroup)
}

// Request は、--request の JSON または --message から送信リクエストを組み立てます。
func (in CommonServiceItemSendMessageInput) Request() (*v1.SendNotificationRequest, error) {
	flagsSet := in.Message != nil
	request := &v1.SendNotificationRequest{}
	decoded, err := in.DecodeRequest(request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, nil
	}
	if !flagsSet {
		return nil, fmt.Errorf("--request または個別フラグが必要です")
	}
	request.Message = *in.Message
	return request, nil
}

// Call は通知先グループにメッセージを送信します。
func (in CommonServiceItemSendMessageInput) Call(ctx context.Context, api CommonServiceItemAPI, request *v1.SendNotificationRequest) (any, error) {
	sendOp, ok := api.(notificationMessageSender)
	if !ok {
		return nil, fmt.Errorf("メッセージの送信は通知先グループ (saknoticegroup) に対してのみ実行できます")
	}
	return sendOp.SendMessage(ctx, in.ID, *request)
}

// CommonServiceItemReorderInput は Reorder の入力です。順序変更はルーティング設定専用の操作のため
// --provider-class を持たず、種別を saknoticerouting に固定します。
type CommonServiceItemReorderInput struct {
	core.PlainRequestFlag `set:"request_help=ルーティング順序の変更に使う JSON を指定します。"`
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemReorderInput) FactoryArguments() string {
	return string(v1.CommonServiceItemProviderClassSaknoticerouting)
}

// Request は --request の JSON から順序変更のリクエストを組み立てます。
func (in CommonServiceItemReorderInput) Request() (*v1.ReorderNotificationRoutingRequest, error) {
	request := &v1.ReorderNotificationRoutingRequest{}
	decoded, err := in.DecodeRequest(request, false)
	if err != nil {
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return request, nil
}

// Call はルーティング設定の順序を変更します。
func (in CommonServiceItemReorderInput) Call(ctx context.Context, api CommonServiceItemAPI, request *v1.ReorderNotificationRoutingRequest) (any, error) {
	reorderOp, ok := api.(routingReorderer)
	if !ok {
		return nil, fmt.Errorf("順序の変更はルーティング設定 (saknoticerouting) に対してのみ実行できます")
	}
	return reorderOp.Reorder(ctx, *request)
}

// CommonServiceItemListSourceInput は ListSource の入力です。通知元の一覧はルーティング設定専用の操作のため
// --provider-class を持たず、種別を saknoticerouting に固定します。
type CommonServiceItemListSourceInput struct {
	core.NoRequestJSON
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemListSourceInput) FactoryArguments() string {
	return string(v1.CommonServiceItemProviderClassSaknoticerouting)
}

// Request は入力を検証して API リクエストを組み立てます。通知元の一覧にリクエストはありません。
func (in CommonServiceItemListSourceInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はルーティング設定に利用できる通知元を一覧表示します。
func (in CommonServiceItemListSourceInput) Call(ctx context.Context, api CommonServiceItemAPI, _ core.NoRequest) (any, error) {
	listOp, ok := api.(notificationSourceLister)
	if !ok {
		return nil, fmt.Errorf("通知元の一覧はルーティング設定 (saknoticerouting) に対してのみ実行できます")
	}
	return listOp.ListSource(ctx)
}

func NewClient(trace bool) (*v1.Client, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	return simplenotification.NewClient(client)
}
