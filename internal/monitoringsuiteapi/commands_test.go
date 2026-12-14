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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	v1 "github.com/sacloud/sacloud-sdk-go/api/monitoring-suite/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

// fakeAlertProjectAPI は ListHistories の引数を記録するテストダブルです。
type fakeAlertProjectAPI struct {
	AlertProjectAPI

	gotProjectID string
	gotCount     *int
	gotFrom      *int
	gotOpen      *bool
	gotSeverity  *string
	gotStartsAt  *time.Time
	histories    []v1.History
}

func (f *fakeAlertProjectAPI) ListHistories(_ context.Context, projectID string, count, from *int, open *bool, severity *string, startsAt *time.Time) ([]v1.History, error) {
	f.gotProjectID = projectID
	f.gotCount = count
	f.gotFrom = from
	f.gotOpen = open
	f.gotSeverity = severity
	f.gotStartsAt = startsAt
	return f.histories, nil
}

func TestAlertProjectListHistoriesInputPassesFiltersToAPI(t *testing.T) {
	startsAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	in := AlertProjectListHistoriesInput{
		ProjectID: "1",
		Count:     new(10),
		From:      new(20),
		Open:      new(true),
		Severity:  new("critical"),
		StartsAt:  &startsAt,
	}

	request, err := in.Request()
	require.NoError(t, err)
	require.Equal(t, core.NoRequest{}, request)

	fake := &fakeAlertProjectAPI{histories: []v1.History{{}}}
	result, err := in.Call(context.Background(), fake, request)
	require.NoError(t, err)
	require.Equal(t, fake.histories, result)

	require.Equal(t, "1", fake.gotProjectID)
	require.Equal(t, new(10), fake.gotCount)
	require.Equal(t, new(20), fake.gotFrom)
	require.Equal(t, new(true), fake.gotOpen)
	require.Equal(t, new("critical"), fake.gotSeverity)
	require.Equal(t, &startsAt, fake.gotStartsAt)
}

func TestAlertProjectListHistoriesInputOmitsUnsetFilters(t *testing.T) {
	in := AlertProjectListHistoriesInput{ProjectID: "1"}

	fake := &fakeAlertProjectAPI{}
	_, err := in.Call(context.Background(), fake, core.NoRequest{})
	require.NoError(t, err)

	require.Equal(t, "1", fake.gotProjectID)
	require.Nil(t, fake.gotCount)
	require.Nil(t, fake.gotFrom)
	require.Nil(t, fake.gotOpen)
	require.Nil(t, fake.gotSeverity)
	require.Nil(t, fake.gotStartsAt)
}

func TestNotificationTargetCreateInputRequestFromFlags(t *testing.T) {
	in := NotificationTargetCreateInput{
		ProjectID:   "1",
		ServiceType: new("SAKURA_SIMPLE_NOTICE"),
		URL:         new("https://example.test/hook"),
		Description: new("test target"),
	}

	request, err := in.Request()
	require.NoError(t, err)
	require.Equal(t, NotificationTargetCreateRequest{
		ServiceType: "SAKURA_SIMPLE_NOTICE",
		URL:         "https://example.test/hook",
		Description: new("test target"),
	}, request)
}

func TestNotificationTargetCreateInputRequestErrors(t *testing.T) {
	tests := []struct {
		name    string
		in      NotificationTargetCreateInput
		wantErr string
	}{
		{
			name:    "service-type が未指定",
			in:      NotificationTargetCreateInput{ProjectID: "1", URL: new("https://example.test/hook")},
			wantErr: "--service-type が必要です",
		},
		{
			name:    "url が未指定",
			in:      NotificationTargetCreateInput{ProjectID: "1", ServiceType: new("SAKURA_SIMPLE_NOTICE")},
			wantErr: "--url が必要です",
		},
		{
			name: "--request と個別フラグは併用できない",
			in: NotificationTargetCreateInput{
				ProjectID:            "1",
				URL:                  new("https://example.test/hook"),
				ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new("@missing.json")},
			},
			wantErr: "併用できません",
		},
		{
			name: "--request のファイルが存在しない",
			in: NotificationTargetCreateInput{
				ProjectID:            "1",
				ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new("@" + filepath.Join(t.TempDir(), "missing.json"))},
			},
			wantErr: "read request file",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.in.Request()
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestNotificationTargetCreateInputRequestFromFile(t *testing.T) {
	writeRequest := func(t *testing.T, body string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "request.json")
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
		return "@" + path
	}

	t.Run("正常な JSON", func(t *testing.T) {
		in := NotificationTargetCreateInput{
			ProjectID:            "1",
			ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new(writeRequest(t, `{"ServiceType":"SAKURA_SIMPLE_NOTICE","URL":"https://example.test/hook","Description":"from file"}`))},
		}
		request, err := in.Request()
		require.NoError(t, err)
		require.Equal(t, NotificationTargetCreateRequest{
			ServiceType: "SAKURA_SIMPLE_NOTICE",
			URL:         "https://example.test/hook",
			Description: new("from file"),
		}, request)
	})

	errorCases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "API リクエストにないフィールドを拒否する",
			body:    `{"ServiceType":"SAKURA_SIMPLE_NOTICE","URL":"https://example.test/hook","Endpoint":"https://example.test/typo"}`,
			wantErr: "API リクエストにないフィールド",
		},
		{
			name:    "JSON の後ろの余分なデータを拒否する",
			body:    `{"ServiceType":"SAKURA_SIMPLE_NOTICE","URL":"https://example.test/hook"} {}`,
			wantErr: "余分なデータ",
		},
		{
			name:    "ServiceType がない",
			body:    `{"URL":"https://example.test/hook"}`,
			wantErr: "ServiceType は必須です",
		},
		{
			name:    "URL がない",
			body:    `{"ServiceType":"SAKURA_SIMPLE_NOTICE"}`,
			wantErr: "URL は必須です",
		},
		{
			name:    "型が一致しない",
			body:    `{"ServiceType":"SAKURA_SIMPLE_NOTICE","URL":123}`,
			wantErr: "decode request JSON",
		},
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			in := NotificationTargetCreateInput{
				ProjectID:            "1",
				ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new(writeRequest(t, tt.body))},
			}
			_, err := in.Request()
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// fakeNotificationTargetAPI は Create の引数を記録するテストダブルです。
type fakeNotificationTargetAPI struct {
	NotificationTargetAPI

	gotProjectID   string
	gotServiceType string
	gotURL         string
	gotDescription *string
}

func (f *fakeNotificationTargetAPI) Create(_ context.Context, projectID, serviceType, rawURL string, description *string) (*v1.NotificationTarget, error) {
	f.gotProjectID = projectID
	f.gotServiceType = serviceType
	f.gotURL = rawURL
	f.gotDescription = description
	return &v1.NotificationTarget{}, nil
}

func TestNotificationTargetCreateInputCallPassesRequestToAPI(t *testing.T) {
	in := NotificationTargetCreateInput{ProjectID: "1"}
	request := NotificationTargetCreateRequest{
		ServiceType: "SAKURA_SIMPLE_NOTICE",
		URL:         "https://example.test/hook",
		Description: new("test target"),
	}

	fake := &fakeNotificationTargetAPI{}
	result, err := in.Call(context.Background(), fake, request)
	require.NoError(t, err)
	require.IsType(t, &v1.NotificationTarget{}, result)

	require.Equal(t, "1", fake.gotProjectID)
	require.Equal(t, "SAKURA_SIMPLE_NOTICE", fake.gotServiceType)
	require.Equal(t, "https://example.test/hook", fake.gotURL)
	require.Equal(t, new("test target"), fake.gotDescription)
}

func TestParseNotificationTargetURL(t *testing.T) {
	parsed, err := parseNotificationTargetURL("https://example.test/hook")
	require.NoError(t, err)
	require.Equal(t, "example.test", parsed.Host)

	tests := []struct {
		name    string
		rawURL  string
		wantErr string
	}{
		{name: "解析できない", rawURL: "://invalid", wantErr: "--url"},
		{name: "スキームがない", rawURL: "example.test/hook", wantErr: "スキームとホストを含む URL"},
		{name: "ホストがない", rawURL: "https:///hook", wantErr: "スキームとホストを含む URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseNotificationTargetURL(tt.rawURL)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestNotificationTargetAPIRejectsInvalidURLBeforeCallingSDK(t *testing.T) {
	// 検証で拒否する場合は SDK の操作を呼び出さないため、埋め込む操作は未設定のままにします。
	api := &notificationTargetAPI{}

	_, err := api.Create(context.Background(), "1", "SAKURA_SIMPLE_NOTICE", "://invalid", nil)
	require.ErrorContains(t, err, "--url")
}

// 通知先 URL は秘密情報になり得るため、--request の JSON の直接指定を拒否します。
// エラーメッセージには入力の値を含めません。
func TestNotificationTargetCreateInputRejectsInlineRequest(t *testing.T) {
	_, err := NotificationTargetCreateInput{
		ProjectID:            "1",
		ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new(`{"ServiceType":"SAKURA_SIMPLE_NOTICE","URL":"https://example.test/hook/inline-secret"}`)},
	}.Request()
	require.ErrorContains(t, err, "@path")
	require.NotContains(t, err.Error(), "inline-secret")
}
