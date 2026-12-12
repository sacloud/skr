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
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	v1 "github.com/sacloud/sacloud-sdk-go/api/simple-notification/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

// 作成と更新の入力の型は手書きです。通知先 (saknoticedestination) のリクエストにはメールアドレスや
// Webhook URL が含まれ得るため、JSON の内容に応じて @path.json 以外の入力を拒否し、デコードエラーを
// 入力値を含まないメッセージへ変換します。--request の読み込みとデコードは共通の処理
// (core.PlainRequestFlag) に任せ、この package は内容に応じた判定とエラーの変換だけを行います。

// CommonServiceItemCreateInput は Create の入力です。
type CommonServiceItemCreateInput struct {
	ProviderClass         string `name:"provider-class" help:"操作する CommonServiceItem の種別。saknoticedestination (通知先)、saknoticegroup (通知先グループ)、saknoticerouting (ルーティング設定) のいずれかを指定します。一覧では指定した種別に絞り込み、作成と更新ではリクエストの Provider.Class に自動設定します。" required:""`
	core.PlainRequestFlag `set:"request_help=CommonServiceItem の作成に使う JSON を直接または @path.json で指定します。Settings は種別ごとに異なります。通知先 (saknoticedestination) はメールアドレスや Webhook URL を保護するため @path.json で指定してください。Provider.Class と ServiceClass は自動設定します。"`
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemCreateInput) FactoryArguments() string {
	return in.ProviderClass
}

// Request は、--request の JSON に Provider、ServiceClass、未指定項目の既定値を設定して作成リクエストを組み立てます。
func (in CommonServiceItemCreateInput) Request() (*v1.PostCommonServiceItemRequest, error) {
	request := &v1.PostCommonServiceItemRequest{}
	// デコードまで進んだ通知先リクエストだけ、エラーを入力値を含まないメッセージへ変換します
	protect := false
	adjust := func(input string) (string, error) {
		adjusted, err := SetCreateRequestProviderInput(&in, input)
		if err != nil {
			return "", err
		}
		protect = isDestinationRequest([]byte(adjusted))
		return adjusted, nil
	}
	decoded, err := in.DecodeAdjustedRequest(adjust, request, false)
	if err != nil {
		if protect {
			return nil, protectDestinationDecodeError(err)
		}
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return request, nil
}

// Call は CommonServiceItem を作成します。
func (in CommonServiceItemCreateInput) Call(ctx context.Context, api CommonServiceItemAPI, request *v1.PostCommonServiceItemRequest) (any, error) {
	return api.Create(ctx, *request)
}

// CommonServiceItemUpdateInput は Update の入力です。
type CommonServiceItemUpdateInput struct {
	ProviderClass         string `name:"provider-class" help:"操作する CommonServiceItem の種別。saknoticedestination (通知先)、saknoticegroup (通知先グループ)、saknoticerouting (ルーティング設定) のいずれかを指定します。一覧では指定した種別に絞り込み、作成と更新ではリクエストの Provider.Class に自動設定します。" required:""`
	ID                    string `arg:"" name:"id" help:"更新するリソース ID。"`
	core.PlainRequestFlag `set:"request_help=CommonServiceItem の更新に使う JSON を直接または @path.json で指定します。Name、Description、Tags、Icon は必須です。値を維持する項目は参照結果から再指定してください。Settings を指定する場合は種別の設定全体を指定し、通知先 (saknoticedestination) は Webhook URL 等を保護するため @path.json を使ってください。"`
}

// FactoryArguments は API クライアントを構築する種別を返します。
func (in CommonServiceItemUpdateInput) FactoryArguments() string {
	return in.ProviderClass
}

// Request は、--request の JSON から更新リクエストを組み立てます。
// 通知先の更新リクエストで Settings を含む入力は、@path.json 形式だけを受け付けます。
func (in CommonServiceItemUpdateInput) Request() (*v1.PutCommonServiceItemRequest, error) {
	request := &v1.PutCommonServiceItemRequest{}
	// デコードまで進んだ通知先リクエストだけ、エラーを入力値を含まないメッセージへ変換します
	protect := false
	adjust := func(input string) (string, error) {
		// 内容で判定するため、JSON として読み込みます。形式の誤りは値を含まないエラーで返ります
		var data json.RawMessage
		if err := core.DecodeRequest(input, &data); err != nil {
			return "", err
		}
		if !isDestinationRequest(data) {
			return string(data), nil
		}
		if err := requireDestinationUpdateFile(input, data); err != nil {
			return "", err
		}
		protect = true
		return string(data), nil
	}
	decoded, err := in.DecodeAdjustedRequest(adjust, request, false)
	if err != nil {
		if protect {
			return nil, protectDestinationDecodeError(err)
		}
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return request, nil
}

// Call は CommonServiceItem を更新します。
func (in CommonServiceItemUpdateInput) Call(ctx context.Context, api CommonServiceItemAPI, request *v1.PutCommonServiceItemRequest) (any, error) {
	return api.Update(ctx, in.ID, *request)
}

// protectDestinationDecodeError は、通知先リクエストのデコードエラーを入力値を含まないメッセージへ変換します。
// API リクエストにないフィールドのエラーは、フィールドの名前だけを含み、--allow-unknown-fields を
// 案内するため、そのまま返します。
func protectDestinationDecodeError(err error) error {
	if _, ok := errors.AsType[*core.UnknownRequestFieldsError](err); ok {
		return err
	}
	return protectDestinationError("通知先リクエストを読み込めません。JSON の形式と入力ファイルを確認してください", err)
}

// isDestinationRequest は入力 JSON が通知先のリクエストかどうかを返します。作成
// リクエストは --provider-class から設定した Provider.Class で、更新リクエストは
// 通知先のみが持つ Settings.Type (email / webhook) で判定します。
func isDestinationRequest(data []byte) bool {
	var request struct {
		CommonServiceItem struct {
			Provider struct {
				Class string `json:"Class"`
			} `json:"Provider"`
			Settings json.RawMessage `json:"Settings"`
		} `json:"CommonServiceItem"`
	}
	if err := json.Unmarshal(data, &request); err != nil {
		return false
	}
	if request.CommonServiceItem.Provider.Class == string(v1.CommonServiceItemProviderClassSaknoticedestination) {
		return true
	}
	var settings struct {
		Type string `json:"Type"`
	}
	if err := json.Unmarshal(request.CommonServiceItem.Settings, &settings); err != nil {
		return false
	}
	settingsType := v1.CommonServiceItemDestinationSettingsType(settings.Type)
	return settingsType == v1.CommonServiceItemDestinationSettingsTypeEmail ||
		settingsType == v1.CommonServiceItemDestinationSettingsTypeWebhook
}

// requireDestinationUpdateFile は通知先の更新リクエストが Settings を持つ場合に、
// @path.json 形式以外の入力を拒否します。作成リクエストは SetCreateRequestProviderInput で
// @path.json に限定済みです。
func requireDestinationUpdateFile(input string, data []byte) error {
	if strings.HasPrefix(input, "@") {
		return nil
	}
	var request struct {
		CommonServiceItem struct {
			Settings json.RawMessage `json:"Settings"`
		} `json:"CommonServiceItem"`
	}
	if err := json.Unmarshal(data, &request); err != nil {
		return fmt.Errorf("通知先リクエストを読み込めません。JSON の形式と入力ファイルを確認してください")
	}
	if len(request.CommonServiceItem.Settings) != 0 {
		return fmt.Errorf("通知先のメールアドレスやWebhook URLを保護するため、--request は @path.json で指定してください")
	}
	return nil
}

// SetCreateRequestProviderInput は --provider-class の値を作成リクエスト JSON の
// Provider と ServiceClass に設定します。API の作成リクエストでは Provider と
// ServiceClass が必須のため、デコードの前に入力 JSON に設定します。未指定の
// Description、Icon、Tags は API の必須項目を満たす既定値で補完します。
// 通知先は Settings にメールアドレスや Webhook URL を含むため、@path.json 形式のみ受け付けます。
func SetCreateRequestProviderInput(command *CommonServiceItemCreateInput, input string) (string, error) {
	class, err := parseProviderClass(command.ProviderClass)
	if err != nil {
		return "", err
	}
	if class == v1.CommonServiceItemProviderClassSaknoticedestination && !strings.HasPrefix(input, "@") {
		return "", fmt.Errorf("通知先のメールアドレスやWebhook URLを保護するため、--request は @path.json で指定してください")
	}
	updated, err := applyCreateRequestInput(input, class)
	if err != nil {
		if class == v1.CommonServiceItemProviderClassSaknoticedestination {
			return "", protectDestinationError("通知先リクエストを読み込めません。JSON の形式と入力ファイルを確認してください", err)
		}
		return "", err
	}
	return updated, nil
}

// applyCreateRequestInput は作成リクエスト JSON に Provider、ServiceClass、
// 未指定項目の既定値を設定します。
func applyCreateRequestInput(input string, class v1.CommonServiceItemProviderClass) (string, error) {
	request, item, err := decodeRequestItem(input)
	if err != nil {
		return "", err
	}
	for key, value := range map[string]json.RawMessage{
		"Description": json.RawMessage(`""`),
		"Icon":        json.RawMessage("null"),
		"Tags":        json.RawMessage("[]"),
	} {
		if _, exists := item[key]; !exists {
			item[key] = value
		}
	}
	if err := setRequestItemProvider(item, class, serviceClassFor(class)); err != nil {
		return "", err
	}
	return encodeRequestItem(request, item)
}

// decodeRequestItem は --request の入力を読み込み、CommonServiceItem の
// オブジェクトとして展開します。
func decodeRequestItem(input string) (map[string]json.RawMessage, map[string]json.RawMessage, error) {
	var request map[string]json.RawMessage
	if err := core.DecodeRequest(input, &request); err != nil {
		return nil, nil, err
	}
	var item map[string]json.RawMessage
	if err := json.Unmarshal(request["CommonServiceItem"], &item); err != nil {
		return nil, nil, fmt.Errorf("decode CommonServiceItem: %w", err)
	}
	if item == nil {
		return nil, nil, fmt.Errorf("decode CommonServiceItem: expected JSON object")
	}
	return request, item, nil
}

// serviceClassFor は種別に対応する ServiceClass を返します。ServiceClass は作成
// リクエストの必須項目で、種別ごとに値が決まっています。
func serviceClassFor(class v1.CommonServiceItemProviderClass) string {
	switch class {
	case v1.CommonServiceItemProviderClassSaknoticedestination:
		return string(v1.PostCommonServiceItemRequestCommonServiceItemServiceClassCloudSaknoticedestination2)
	case v1.CommonServiceItemProviderClassSaknoticegroup:
		return string(v1.PostCommonServiceItemRequestCommonServiceItemServiceClassCloudSaknoticegroup2)
	default:
		return string(v1.PostCommonServiceItemRequestCommonServiceItemServiceClassCloudSaknoticerouting2)
	}
}

// setRequestItemProvider は CommonServiceItem の Provider の Class を指定した種別で上書きし、
// ServiceClass も設定します。リクエスト JSON に種別を複写させる代わりに、
// --provider-class の値を API のリクエストに反映します。
func setRequestItemProvider(item map[string]json.RawMessage, class v1.CommonServiceItemProviderClass, serviceClass string) error {
	// Class だけを設定します。Provider の他の項目は残し、後続の未知フィールドの検査に委ねます。
	provider, err := core.SetJSONObjectField(item["Provider"], "Class", class)
	if err != nil {
		return fmt.Errorf("encode notification provider: %w", err)
	}
	item["Provider"] = provider
	item["ServiceClass"] = json.RawMessage(marshalString(serviceClass))
	return nil
}

// encodeRequestItem は CommonServiceItem をリクエスト JSON に戻します。
func encodeRequestItem(request map[string]json.RawMessage, item map[string]json.RawMessage) (string, error) {
	encoded, err := json.Marshal(item)
	if err != nil {
		return "", fmt.Errorf("encode CommonServiceItem: %w", err)
	}
	request["CommonServiceItem"] = encoded
	data, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("encode request JSON: %w", err)
	}
	return string(data), nil
}

func marshalString(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		// 文字列の JSON への変換で失敗しないため、この分岐は実行されません。
		return `""`
	}
	return string(data)
}
