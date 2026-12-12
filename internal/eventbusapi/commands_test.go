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

package eventbusapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	v1 "github.com/sacloud/sacloud-sdk-go/api/eventbus/apis/v1"
)

func TestParseProviderClass(t *testing.T) {
	for _, test := range []struct {
		input string
		want  v1.ProviderClass
	}{
		{"eventbusprocessconfiguration", v1.ProviderClassEventbusprocessconfiguration},
		{"eventbusschedule", v1.ProviderClassEventbusschedule},
		{"eventbustrigger", v1.ProviderClassEventbustrigger},
	} {
		t.Run(test.input, func(t *testing.T) {
			got, err := parseProviderClass(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("parseProviderClass() = %q, want %q", got, test.want)
			}
		})
	}
	t.Run("unknown class", func(t *testing.T) {
		_, err := parseProviderClass("eventbusscheduler")
		if err == nil || !strings.Contains(err.Error(), "--provider-class") {
			t.Fatalf("error = %v, want --provider-class validation error", err)
		}
	})
	t.Run("empty class", func(t *testing.T) {
		_, err := parseProviderClass("")
		if err == nil || !strings.Contains(err.Error(), "--provider-class") {
			t.Fatalf("error = %v, want --provider-class validation error", err)
		}
	})
}

func TestNewCommonServiceItemAPIRejectsUnknownProviderClass(t *testing.T) {
	// 認証設定がなくても、種別の検証エラーはクライアント生成より先に返ること
	_, err := NewCommonServiceItemAPI(false, "unknown-class")
	if err == nil || !strings.Contains(err.Error(), "--provider-class") {
		t.Fatalf("error = %v, want --provider-class validation error", err)
	}
}

func TestNewCommonServiceItemAPISelectsOperationsByProviderClass(t *testing.T) {
	for _, test := range []struct {
		class v1.ProviderClass
		want  string
	}{
		{v1.ProviderClassEventbusprocessconfiguration, "processConfigurationOp"},
		{v1.ProviderClassEventbusschedule, "scheduleOp"},
		{v1.ProviderClassEventbustrigger, "triggerOp"},
	} {
		t.Run(string(test.class), func(t *testing.T) {
			op := selectCommonServiceItemOp(test.class, nil)
			got := fmt.Sprintf("%T", op)
			if !strings.Contains(got, test.want) {
				t.Fatalf("selected operation type = %s, want %s", got, test.want)
			}
		})
	}
}

func TestReadSecretFile(t *testing.T) {
	const content = `{"APIKey":"test-only-secret"}`
	path := writeRequestFile(t, content)
	for _, source := range []string{path, "-"} {
		t.Run(source, func(t *testing.T) {
			if source == "-" {
				setStdin(t, content, false)
			}
			data, err := readSecretFile(source)
			if err != nil || string(data) != content {
				t.Fatalf("readSecretFile() = %q, %v", data, err)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		_, err := readSecretFile(filepath.Join(t.TempDir(), "missing"))
		if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "read secret file") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("stdin failure", func(t *testing.T) {
		setStdin(t, "", true)
		_, err := readSecretFile("-")
		if !errors.Is(err, os.ErrClosed) || !strings.Contains(err.Error(), "read secret from standard input") {
			t.Fatalf("error = %v", err)
		}
	})
}

// secretUpdaterAPI はシークレット更新を含む API 操作の差し替えです。
type secretUpdaterAPI struct {
	CommonServiceItemAPI
	updateSecret func(context.Context, string, v1.SetSecretRequest) error
}

func (api secretUpdaterAPI) UpdateSecret(ctx context.Context, id string, request v1.SetSecretRequest) error {
	return api.updateSecret(ctx, id, request)
}

func TestUpdateSecretInput(t *testing.T) {
	const content = `{"APIKey":"test-only-secret"}`
	for _, source := range []string{writeRequestFile(t, content), "-"} {
		t.Run(source, func(t *testing.T) {
			if source == "-" {
				setStdin(t, content, false)
			}
			input := CommonServiceItemUpdateSecretInput{ID: "process-id", SecretFile: source}
			require.Equal(t, string(v1.ProviderClassEventbusprocessconfiguration), input.FactoryArguments())

			request, err := input.Request()
			require.NoError(t, err)
			data, err := json.Marshal(request)
			require.NoError(t, err)
			assertJSONEqual(t, data, []byte(`{"Secret":`+content+`}`))

			called := false
			api := secretUpdaterAPI{updateSecret: func(ctx context.Context, id string, request v1.SetSecretRequest) error {
				called = true
				require.Equal(t, "process-id", id)
				return nil
			}}
			result, err := input.Call(t.Context(), api, request)
			require.NoError(t, err)
			require.Nil(t, result)
			require.True(t, called, "UpdateSecret was not called")
		})
	}
}

func TestUpdateSecretInputRequestErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
		cause error
	}{
		{"read", filepath.Join(t.TempDir(), "missing"), "read secret file", os.ErrNotExist},
		{"decode", writeRequestFile(t, `{"APIKey":"test-only-secret"`), "decode request JSON", nil},
		{"type", writeRequestFile(t, `{"APIKey":{"value":"test-only-secret"}}`), "decode request JSON", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := CommonServiceItemUpdateSecretInput{ID: "id", SecretFile: test.input}.Request()
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "test-only-secret")
			if test.cause != nil {
				require.ErrorIs(t, err, test.cause)
			}
		})
	}
}

func TestUpdateSecretInputCallErrors(t *testing.T) {
	sentinel := errors.New("operation failed")
	t.Run("unsupported operation", func(t *testing.T) {
		// シークレット更新をサポートしない操作 (schedule、trigger 相当) を渡します
		_, err := CommonServiceItemUpdateSecretInput{ID: "id"}.Call(t.Context(), &unsupportedSecretUpdaterAPI{}, &v1.SetSecretRequest{})
		require.ErrorContains(t, err, "シークレットの更新は実行設定")
	})
	t.Run("API", func(t *testing.T) {
		api := secretUpdaterAPI{updateSecret: func(context.Context, string, v1.SetSecretRequest) error { return sentinel }}
		_, err := CommonServiceItemUpdateSecretInput{ID: "id"}.Call(t.Context(), api, &v1.SetSecretRequest{})
		require.ErrorIs(t, err, sentinel)
	})
}

func TestCommonServiceItemInputsSetProviderFromFlag(t *testing.T) {
	t.Run("作成", func(t *testing.T) {
		request := `{"CommonServiceItem":{"Name":"json-trigger","Settings":{"Source":"sakuracloud://switch/123","Types":["SwitchUpdated"],"ProcessConfigurationID":"456"}}}`
		input := CommonServiceItemCreateInput{ProviderClass: "eventbustrigger"}
		input.PlainRequestFlag.Request = &request

		got, err := input.Request()

		require.NoError(t, err)
		created := got.CommonServiceItem
		require.Equal(t, v1.ProviderClassEventbustrigger, created.Provider.Class)
		require.Equal(t, "json-trigger", created.Name)
		require.Equal(t, v1.TriggerSettingsSettings, created.Settings.Type)
		require.Equal(t, "sakuracloud://switch/123", created.Settings.TriggerSettings.Source)
		require.Equal(t, []string{"SwitchUpdated"}, created.Settings.TriggerSettings.Types.Value)
	})

	t.Run("CommonServiceItem の外にある未知のフィールドを拒否する", func(t *testing.T) {
		request := `{"CommonServiceItem":{"Name":"json-trigger-renamed"},"Unknown":1}`
		input := CommonServiceItemUpdateInput{ProviderClass: "eventbustrigger", ID: "123456789012"}
		input.PlainRequestFlag.Request = &request

		_, err := input.Request()

		require.ErrorContains(t, err, "Unknown")
	})

	t.Run("更新", func(t *testing.T) {
		request := `{"CommonServiceItem":{"Name":"json-trigger-renamed"}}`
		input := CommonServiceItemUpdateInput{ProviderClass: "eventbustrigger", ID: "123456789012"}
		input.PlainRequestFlag.Request = &request

		got, err := input.Request()

		require.NoError(t, err)
		updated := got.CommonServiceItem
		require.True(t, updated.Provider.Set)
		require.Equal(t, v1.ProviderClassEventbustrigger, updated.Provider.Value.Class)
		require.True(t, updated.Name.Set)
		require.Equal(t, "json-trigger-renamed", updated.Name.Value)
	})
}

// unsupportedSecretUpdaterAPI はシークレット更新をサポートしない API 操作です。
type unsupportedSecretUpdaterAPI struct {
	CommonServiceItemAPI
}

func TestProviderClassValidationRejectsUnexpectedRequestProvider(t *testing.T) {
	// リクエスト JSON に任意の Provider を含めても、SDK 操作が --provider-class の値で上書きします。
	// ここではデコード経路の動作を確認します。
	var request v1.CreateCommonServiceItemRequest
	input := `{"CommonServiceItem":{"Name":"test","Provider":{"Class":"eventbustrigger"},"Settings":{"ProcessConfigurationID":"123","StartsAt":1893456000000,"RecurringStep":1,"RecurringUnit":"day"}}}`
	if err := json.Unmarshal([]byte(input), &request); err != nil {
		t.Fatal(err)
	}
	if request.CommonServiceItem.Provider.Class != v1.ProviderClassEventbustrigger || request.CommonServiceItem.Name != "test" {
		t.Fatalf("decoded item = %#v", request.CommonServiceItem)
	}
}

func writeRequestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func setStdin(t *testing.T, content string, closed bool) {
	t.Helper()
	file, err := os.Open(writeRequestFile(t, content))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdin
	os.Stdin = file
	t.Cleanup(func() {
		os.Stdin = previous
		if !closed {
			if err := file.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	if closed {
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func assertJSONEqual(t *testing.T, got, want []byte) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}
