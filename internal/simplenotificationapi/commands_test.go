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
	"errors"
	"os"
	"path/filepath"
	"testing"

	v1 "github.com/sacloud/sacloud-sdk-go/api/simple-notification/apis/v1"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// unsupportedCommonServiceItemOp は CommonServiceItemAPI のみを実装し、種別固有の
// 操作を持たないモックです。
type unsupportedCommonServiceItemOp struct {
	CommonServiceItemAPI
}

// commonServiceItemAPIMock は CommonServiceItemAPI の任意のメソッドを差し替えるモックです。
type commonServiceItemAPIMock struct {
	CommonServiceItemAPI
	create      func(context.Context, v1.PostCommonServiceItemRequest) (*v1.CreateCommonServiceItemCreated, error)
	update      func(context.Context, string, v1.PutCommonServiceItemRequest) (*v1.UpdateCommonServiceItemOK, error)
	sendMessage func(context.Context, string, v1.SendNotificationRequest) (*v1.SendNotificationResponse, error)
	readStatus  func(context.Context, string) (*v1.CheckDestinationStatusResponse, error)
	reorder     func(context.Context, v1.ReorderNotificationRoutingRequest) (*v1.ReorderNotificationRoutingAccepted, error)
	listSource  func(context.Context) (*v1.ListNotificationSourcesResponse, error)
}

func (m commonServiceItemAPIMock) Create(ctx context.Context, request v1.PostCommonServiceItemRequest) (*v1.CreateCommonServiceItemCreated, error) {
	return m.create(ctx, request)
}

func (m commonServiceItemAPIMock) Update(ctx context.Context, id string, request v1.PutCommonServiceItemRequest) (*v1.UpdateCommonServiceItemOK, error) {
	return m.update(ctx, id, request)
}

func (m commonServiceItemAPIMock) SendMessage(ctx context.Context, id string, request v1.SendNotificationRequest) (*v1.SendNotificationResponse, error) {
	return m.sendMessage(ctx, id, request)
}

func (m commonServiceItemAPIMock) ReadStatus(ctx context.Context, id string) (*v1.CheckDestinationStatusResponse, error) {
	return m.readStatus(ctx, id)
}

func (m commonServiceItemAPIMock) Reorder(ctx context.Context, request v1.ReorderNotificationRoutingRequest) (*v1.ReorderNotificationRoutingAccepted, error) {
	return m.reorder(ctx, request)
}

func (m commonServiceItemAPIMock) ListSource(ctx context.Context) (*v1.ListNotificationSourcesResponse, error) {
	return m.listSource(ctx)
}

func TestParseProviderClassAcceptsKnownClassesOnly(t *testing.T) {
	for _, test := range []struct {
		value string
		want  v1.CommonServiceItemProviderClass
	}{
		{value: "saknoticedestination", want: v1.CommonServiceItemProviderClassSaknoticedestination},
		{value: "saknoticegroup", want: v1.CommonServiceItemProviderClassSaknoticegroup},
		{value: "saknoticerouting", want: v1.CommonServiceItemProviderClassSaknoticerouting},
	} {
		t.Run(test.value, func(t *testing.T) {
			class, err := parseProviderClass(test.value)
			require.NoError(t, err)
			require.Equal(t, test.want, class)
		})
	}
	t.Run("unknown class", func(t *testing.T) {
		_, err := parseProviderClass("unknown")
		require.Error(t, err)
		require.Contains(t, err.Error(), "saknoticedestination")
	})
}

func TestDestinationCreateInputSetsProviderAndPreservesSettings(t *testing.T) {
	requestJSON := `{"CommonServiceItem":{"Name":"test-destination","Provider":{"Class":"saknoticegroup"},"Settings":{"Type":"email","Value":"example@example.test"}}}`
	requestFile := filepath.Join(t.TempDir(), "destination.json")
	require.NoError(t, os.WriteFile(requestFile, []byte(requestJSON), 0o600))
	requestInput := "@" + requestFile
	input := CommonServiceItemCreateInput{ProviderClass: "saknoticedestination"}
	input.PlainRequestFlag.Request = &requestInput

	gotRequest, err := input.Request()

	require.NoError(t, err)
	require.Equal(t, v1.PostCommonServiceItemRequestCommonServiceItemProviderClassSaknoticedestination, gotRequest.CommonServiceItem.Provider.Class)
	require.Equal(t, v1.PostCommonServiceItemRequestCommonServiceItemServiceClassCloudSaknoticedestination2, gotRequest.CommonServiceItem.ServiceClass)
	require.Equal(t, "", gotRequest.CommonServiceItem.Description, "omitted Description should be filled with the default")
	require.Equal(t, []string{}, gotRequest.CommonServiceItem.Tags, "omitted Tags should be filled with the default")
	require.True(t, gotRequest.CommonServiceItem.Icon.IsNull(), "omitted Icon should be represented as null")
	settings, ok := gotRequest.CommonServiceItem.Settings.GetCommonServiceItemDestinationSettings()
	require.True(t, ok, "Settings is not a destination settings variant")
	require.Equal(t, v1.CommonServiceItemDestinationSettingsTypeEmail, settings.Type)
	require.Equal(t, "example@example.test", settings.Value)
}

func TestCreateCommandRejectsInlineDestinationRequest(t *testing.T) {
	input := `{"CommonServiceItem":{"Name":"test"}}`
	command := CommonServiceItemCreateInput{ProviderClass: "saknoticedestination"}
	command.PlainRequestFlag.Request = &input

	_, err := command.Request()

	require.ErrorContains(t, err, "@path.json")
}

func TestSendMessageFlagAndJSONInputs(t *testing.T) {
	const message = "test notification"
	requestJSON := `{"Message":"test notification"}`
	flag := message
	for _, test := range []struct {
		name    string
		request *string
		flag    *string
	}{
		{name: "flag", flag: &flag},
		{name: "JSON", request: &requestJSON},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := CommonServiceItemSendMessageInput{ID: "group-123", Message: test.flag}
			input.PlainRequestFlag.Request = test.request
			request, err := input.Request()
			require.NoError(t, err)
			require.Equal(t, message, request.Message)

			called := false
			api := commonServiceItemAPIMock{sendMessage: func(ctx context.Context, id string, request v1.SendNotificationRequest) (*v1.SendNotificationResponse, error) {
				called = true
				require.Equal(t, "group-123", id)
				require.Equal(t, message, request.Message)
				return &v1.SendNotificationResponse{IsOk: true}, nil
			}}
			_, err = input.Call(t.Context(), api, request)
			require.NoError(t, err)
			require.True(t, called, "SendMessage was not called")
		})
	}
}

func TestSendMessageRejectsMissingOrMixedInput(t *testing.T) {
	const message = "test"
	requestJSON := `{"Message":"test"}`
	flag := message
	for _, test := range []struct {
		name    string
		request *string
		message *string
		want    string
	}{
		{name: "missing input", want: "--request または個別フラグが必要です"},
		{name: "mixed input", request: &requestJSON, message: &flag, want: "--request と個別フラグは併用できません"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := CommonServiceItemSendMessageInput{Message: test.message}
			input.PlainRequestFlag.Request = test.request
			_, err := input.Request()
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestResourceSpecificCommandsRejectOpsWithoutSupport(t *testing.T) {
	unsupported := unsupportedCommonServiceItemOp{}
	for _, test := range []struct {
		name string
		call func() error
		want string
	}{
		{
			name: "read status",
			call: func() error {
				_, err := CommonServiceItemReadStatusInput{ID: "id"}.Call(t.Context(), unsupported, core.NoRequest{})
				return err
			},
			want: "ステータスの確認は通知先",
		},
		{
			name: "send message",
			call: func() error {
				_, err := CommonServiceItemSendMessageInput{ID: "id"}.Call(t.Context(), unsupported, &v1.SendNotificationRequest{Message: "test"})
				return err
			},
			want: "メッセージの送信は通知先グループ",
		},
		{
			name: "reorder",
			call: func() error {
				_, err := CommonServiceItemReorderInput{}.Call(t.Context(), unsupported, &v1.ReorderNotificationRoutingRequest{})
				return err
			},
			want: "順序の変更はルーティング設定",
		},
		{
			name: "list source",
			call: func() error {
				_, err := CommonServiceItemListSourceInput{}.Call(t.Context(), unsupported, core.NoRequest{})
				return err
			},
			want: "通知元の一覧はルーティング設定",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.ErrorContains(t, test.call(), test.want)
		})
	}
}

func TestResourceSpecificCommandsCallOps(t *testing.T) {
	statusCalled := false
	reorderCalled := false
	sourceCalled := false
	api := commonServiceItemAPIMock{
		readStatus: func(ctx context.Context, id string) (*v1.CheckDestinationStatusResponse, error) {
			statusCalled = true
			require.Equal(t, "destination-id", id)
			return &v1.CheckDestinationStatusResponse{}, nil
		},
		reorder: func(ctx context.Context, request v1.ReorderNotificationRoutingRequest) (*v1.ReorderNotificationRoutingAccepted, error) {
			reorderCalled = true
			return &v1.ReorderNotificationRoutingAccepted{}, nil
		},
		listSource: func(ctx context.Context) (*v1.ListNotificationSourcesResponse, error) {
			sourceCalled = true
			return &v1.ListNotificationSourcesResponse{}, nil
		},
	}
	_, err := CommonServiceItemReadStatusInput{ID: "destination-id"}.Call(t.Context(), api, core.NoRequest{})
	require.NoError(t, err)
	_, err = CommonServiceItemReorderInput{}.Call(t.Context(), api, &v1.ReorderNotificationRoutingRequest{})
	require.NoError(t, err)
	_, err = CommonServiceItemListSourceInput{}.Call(t.Context(), api, core.NoRequest{})
	require.NoError(t, err)
	require.True(t, statusCalled, "ReadStatus was not called")
	require.True(t, reorderCalled, "Reorder was not called")
	require.True(t, sourceCalled, "ListSource was not called")
}

func TestDestinationUpdateRequiresFileForSettings(t *testing.T) {
	const webhookURL = "https://example.test/secret"
	for _, test := range []struct {
		name        string
		input       string
		wantError   bool
		wantMessage string
	}{
		{
			name:        "settings update",
			input:       `{"CommonServiceItem":{"Name":"destination","Description":"","Tags":[],"Icon":null,"Settings":{"Type":"webhook","Value":"` + webhookURL + `"}}}`,
			wantError:   true,
			wantMessage: "@path.json",
		},
		{
			name:      "metadata update",
			input:     `{"CommonServiceItem":{"Name":"destination","Description":"","Tags":[],"Icon":null}}`,
			wantError: false,
		},
		{
			name:        "malformed update reports decode error without values",
			input:       `{"CommonServiceItem":{"Name":"destination","Settings":{"Type":"webhook","Value":"` + webhookURL + `"}}`,
			wantError:   true,
			wantMessage: "decode request JSON",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := CommonServiceItemUpdateInput{ProviderClass: "saknoticedestination", ID: "123456789012"}
			command.PlainRequestFlag.Request = &test.input

			request, err := command.Request()

			if test.wantError {
				require.Error(t, err)
				require.Contains(t, err.Error(), test.wantMessage)
				require.NotContains(t, err.Error(), webhookURL, "error must not contain the protected address")
				return
			}
			require.NoError(t, err)
			require.Equal(t, "destination", request.CommonServiceItem.Name)
		})
	}
}

func TestDestinationUpdateProtectsDecodeErrorsAndPreservesCause(t *testing.T) {
	// Settings を持つ通知先更新は @path.json に限定されるため、デコードエラーが発生するのは
	// Settings を含むファイル入力か、Settings を含まないメタデータ更新のみです。
	// メタデータ更新の入力にはメールアドレスや Webhook URL が含まれないため、
	// デコードエラーはそのまま返します。
	input := `{"CommonServiceItem":{"Name":123}}`
	command := CommonServiceItemUpdateInput{ProviderClass: "saknoticedestination", ID: "123456789012"}
	command.PlainRequestFlag.Request = &input
	_, err := command.Request()
	require.ErrorContains(t, err, "decode request JSON")

	// Settings を含むファイル入力のデコードエラーは、入力値を含まないメッセージへ変換します。
	settingsInput := `{"CommonServiceItem":{"Name":"destination","Settings":{"Type":"webhook","Value":"https://example.test/secret"}}}`
	settingsFile := filepath.Join(t.TempDir(), "destination.json")
	require.NoError(t, os.WriteFile(settingsFile, []byte(settingsInput), 0o600))
	fileInput := "@" + settingsFile
	command.PlainRequestFlag.Request = &fileInput
	_, err = command.Request()
	require.Error(t, err)
	require.NotContains(t, err.Error(), "https://", "error must not contain request values")
	require.Contains(t, err.Error(), "通知先リクエストを読み込めません")
	require.NotNil(t, errors.Unwrap(err), "decode error cause should be preserved")
}

func TestUpdateInputPassesRequestThrough(t *testing.T) {
	input := `{"CommonServiceItem":{"Name":"updated-group","Description":"kept description","Tags":["kept-tag"],"Icon":null,"Settings":{"Destinations":["123456789012"]}}}`
	command := CommonServiceItemUpdateInput{ProviderClass: "saknoticegroup", ID: "123456789013"}
	command.PlainRequestFlag.Request = &input

	gotRequest, err := command.Request()

	require.NoError(t, err)
	require.Equal(t, "updated-group", gotRequest.CommonServiceItem.Name)
	require.Equal(t, []string{"kept-tag"}, gotRequest.CommonServiceItem.Tags)
	require.True(t, gotRequest.CommonServiceItem.Icon.IsNull())
	settings, ok := gotRequest.CommonServiceItem.Settings.Get()
	require.True(t, ok)
	groupSettings, ok := settings.GetCommonServiceItemGroupSettings()
	require.True(t, ok)
	require.Equal(t, []string{"123456789012"}, groupSettings.Destinations)
}

func TestCreateCommandSupportsFileAndPreservesFields(t *testing.T) {
	input := `{"CommonServiceItem":{"Name":"test-group","Description":"kept description","Tags":["kept-tag"],"Provider":{"Class":"wrong"},"ServiceClass":"wrong","Settings":{"Destinations":["123456789012"]}}}`
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(input), 0o600))
	fileInput := "@" + path

	command := CommonServiceItemCreateInput{ProviderClass: "saknoticegroup"}
	command.PlainRequestFlag.Request = &fileInput
	request, err := command.Request()
	require.NoError(t, err)
	item := request.CommonServiceItem
	require.Equal(t, "test-group", item.Name)
	require.Equal(t, "kept description", item.Description)
	require.Equal(t, v1.PostCommonServiceItemRequestCommonServiceItemProviderClassSaknoticegroup, item.Provider.Class)
	require.Equal(t, v1.PostCommonServiceItemRequestCommonServiceItemServiceClassCloudSaknoticegroup2, item.ServiceClass)
	require.Equal(t, []string{"kept-tag"}, item.Tags)
	require.True(t, item.Icon.IsNull(), "omitted Icon should be represented as null")
	settings, ok := item.Settings.GetCommonServiceItemGroupSettings()
	require.True(t, ok)
	require.Equal(t, []string{"123456789012"}, settings.Destinations)
}

func TestCreateCommandInputErrors(t *testing.T) {
	for _, test := range []struct {
		name          string
		providerClass string
		input         string
		want          string
	}{
		{name: "malformed", providerClass: "saknoticegroup", input: `{"CommonServiceItem":`, want: "decode request JSON"},
		{name: "trailing data", providerClass: "saknoticegroup", input: `{"CommonServiceItem":{}} {}`, want: "decode request JSON"},
		{name: "missing item", providerClass: "saknoticegroup", input: `{}`, want: "decode CommonServiceItem"},
		{name: "null item", providerClass: "saknoticegroup", input: `{"CommonServiceItem":null}`, want: "expected JSON object"},
		{name: "missing file", providerClass: "saknoticegroup", input: "@" + filepath.Join(t.TempDir(), "missing.json"), want: "read request file"},
		{name: "unknown provider class", providerClass: "unknown", input: `{}`, want: "--provider-class"},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := CommonServiceItemCreateInput{ProviderClass: test.providerClass}
			command.PlainRequestFlag.Request = &test.input

			_, err := command.Request()

			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestReorderCommandRequiresRequest(t *testing.T) {
	_, err := CommonServiceItemReorderInput{}.Request()
	require.ErrorContains(t, err, "--request が必要です")
}

func TestCreateInputProtectsDestinationDecodeErrors(t *testing.T) {
	// 不正な型でデコードエラーを起こし、通知先だけエラーを入力値を含まないメッセージへ変換することを確認します。
	const body = `{"CommonServiceItem":{"Name":"test","Settings":["https://example.test/secret"]}}`
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	fileInput := "@" + path

	destination := CommonServiceItemCreateInput{ProviderClass: "saknoticedestination"}
	destination.PlainRequestFlag.Request = &fileInput
	_, err := destination.Request()
	require.ErrorContains(t, err, "通知先リクエストを読み込めません")
	require.NotContains(t, err.Error(), "https://")
	require.NotNil(t, errors.Unwrap(err), "decode error cause should be preserved")

	group := CommonServiceItemCreateInput{ProviderClass: "saknoticegroup"}
	group.PlainRequestFlag.Request = &fileInput
	_, err = group.Request()
	require.ErrorContains(t, err, "decode request JSON")
}

func TestDestinationInputsReportUnknownFieldsByName(t *testing.T) {
	// API リクエストにないフィールドのエラーは、名前だけを含むため通知先でも変換せず、回避方法を案内します。
	const webhookURL = "https://example.test/secret"
	body := `{"CommonServiceItem":{"Name":"destination","Description":"","Tags":[],"Icon":null,"Settings":{"Type":"webhook","Value":"` + webhookURL + `"},"Unknown":"x"}}`
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	fileInput := "@" + path

	create := CommonServiceItemCreateInput{ProviderClass: "saknoticedestination"}
	create.PlainRequestFlag.Request = &fileInput
	_, err := create.Request()
	require.ErrorContains(t, err, "CommonServiceItem.Unknown")
	require.ErrorContains(t, err, "--allow-unknown-fields")
	require.NotContains(t, err.Error(), webhookURL)

	update := CommonServiceItemUpdateInput{ProviderClass: "saknoticedestination", ID: "123456789012"}
	update.PlainRequestFlag.Request = &fileInput
	_, err = update.Request()
	require.ErrorContains(t, err, "CommonServiceItem.Unknown")
	require.NotContains(t, err.Error(), webhookURL)

	update.AllowUnknownFields = true
	request, err := update.Request()
	require.NoError(t, err)
	require.Equal(t, "destination", request.CommonServiceItem.Name)
}

func TestCreateInputReportsUnknownFieldInsideProvider(t *testing.T) {
	// Provider の Class を --provider-class で上書きしても、他の未知の項目は検査の対象に残します。
	body := `{"CommonServiceItem":{"Name":"group","Description":"","Tags":[],"Icon":null,"Settings":{"Destinations":[]},"Provider":{"Class":"saknoticegroup","Clas":"typo"}}}`
	create := CommonServiceItemCreateInput{ProviderClass: "saknoticegroup"}
	create.PlainRequestFlag.Request = &body
	_, err := create.Request()
	require.ErrorContains(t, err, "--allow-unknown-fields")
}

func TestResourceSpecificInputsFixProviderClass(t *testing.T) {
	require.Equal(t, string(v1.CommonServiceItemProviderClassSaknoticedestination), CommonServiceItemReadStatusInput{}.FactoryArguments())
	require.Equal(t, string(v1.CommonServiceItemProviderClassSaknoticegroup), CommonServiceItemSendMessageInput{}.FactoryArguments())
	require.Equal(t, string(v1.CommonServiceItemProviderClassSaknoticerouting), CommonServiceItemReorderInput{}.FactoryArguments())
	require.Equal(t, string(v1.CommonServiceItemProviderClassSaknoticerouting), CommonServiceItemListSourceInput{}.FactoryArguments())
}
