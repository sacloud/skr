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

package eventbus

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	v1 "github.com/sacloud/sacloud-sdk-go/api/eventbus/apis/v1"
	"github.com/stretchr/testify/require"
)

func ptr[T any](value T) *T { return &value }

func TestProcessCreateInputRequest(t *testing.T) {
	t.Run("宛先のパラメーターを設定する", func(t *testing.T) {
		input := ProcessCreateInput{
			Name:        "process",
			Description: ptr("説明"),
			Destination: "simplemq",
			QueueName:   ptr("queue"),
			Content:     ptr("hello"),
		}

		request, err := input.Request()

		require.NoError(t, err)
		require.Equal(t, "process", request.Name)
		require.Equal(t, "説明", request.Description)
		require.Equal(t, "simplemq", request.Settings.Destination)
		require.Equal(t, ptr("queue"), request.Settings.QueueName)
		require.Equal(t, ptr("hello"), request.Settings.Content)
		require.Nil(t, request.Settings.GroupID)
	})

	t.Run("説明が未指定なら空文字列にする", func(t *testing.T) {
		request, err := ProcessCreateInput{Name: "process", Destination: "simplemq"}.Request()

		require.NoError(t, err)
		require.Empty(t, request.Description)
	})
}

func TestProcessUpdateInputRequestKeepsOmittedFieldsNil(t *testing.T) {
	request, err := ProcessUpdateInput{ID: "123", Name: ptr("renamed")}.Request()

	require.NoError(t, err)
	require.Equal(t, "123", request.ID)
	require.Equal(t, ptr("renamed"), request.Name)
	require.Nil(t, request.Description)
	require.Nil(t, request.Destination)
}

func TestProcessSetSecretInputRequest(t *testing.T) {
	t.Run("ファイルから secret を読み込む", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "secret.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"APIKey":"SECRET-VALUE"}`), 0o600))

		request, err := ProcessSetSecretInput{ID: "123", SecretFile: "@" + path}.Request()

		require.NoError(t, err)
		require.Equal(t, "123", request.ID)
		require.NotNil(t, request.Secret)
	})

	t.Run("開けないファイルをエラーにする", func(t *testing.T) {
		_, err := ProcessSetSecretInput{ID: "123", SecretFile: "@" + filepath.Join(t.TempDir(), "missing.json")}.Request()

		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("値の直接指定を拒否し、値を表示しない", func(t *testing.T) {
		inline := `{"APIKey":"SECRET-VALUE"}` // #nosec G101 -- テスト用のダミー値
		_, err := ProcessSetSecretInput{ID: "123", SecretFile: inline}.Request()

		require.Error(t, err)
		require.NotContains(t, err.Error(), "SECRET-VALUE")
	})
}

func TestScheduleCreateInputRequest(t *testing.T) {
	t.Run("開始日時を解析する", func(t *testing.T) {
		input := ScheduleCreateInput{
			Name:                   "schedule",
			ProcessConfigurationID: "123",
			StartsAt:               "2030-01-10T09:00:00+09:00",
			RecurringStep:          ptr(5),
			RecurringUnit:          ptr("hour"),
		}

		request, err := input.Request()

		require.NoError(t, err)
		require.EqualValues(t, 1894233600000, request.Settings.StartsAt.UnixMilli())
		require.Equal(t, "123", request.Settings.ProcessConfigurationID)
		require.Equal(t, ptr(5), request.Settings.RecurringStep)
		require.Equal(t, ptr("hour"), request.Settings.RecurringUnit)
		require.Nil(t, request.Settings.Crontab)
	})

	for _, startsAt := range []string{"", "2030/01/10"} {
		t.Run("RFC3339 でない開始日時 "+startsAt, func(t *testing.T) {
			_, err := ScheduleCreateInput{Name: "schedule", ProcessConfigurationID: "123", StartsAt: startsAt}.Request()

			require.ErrorContains(t, err, "RFC3339")
		})
	}
}

func TestScheduleUpdateInputRequest(t *testing.T) {
	t.Run("開始日時が未指定なら nil のままにする", func(t *testing.T) {
		request, err := ScheduleUpdateInput{ID: "123", Crontab: ptr("0 9 * * *")}.Request()

		require.NoError(t, err)
		require.Nil(t, request.StartsAt)
		require.Equal(t, ptr("0 9 * * *"), request.Crontab)
	})

	t.Run("RFC3339 でない開始日時", func(t *testing.T) {
		_, err := ScheduleUpdateInput{ID: "123", StartsAt: ptr("invalid")}.Request()

		require.ErrorContains(t, err, "RFC3339")
	})
}

func TestTriggerInputRequestParsesConditions(t *testing.T) {
	t.Run("作成", func(t *testing.T) {
		input := TriggerCreateInput{
			Name:                   "trigger",
			Source:                 "//eventbus.sakura.ad.jp/eventlog",
			Type:                   []string{"created"},
			Condition:              []string{"key=zone,op=eq,value=is1b"},
			ProcessConfigurationID: "123",
		}

		request, err := input.Request()

		require.NoError(t, err)
		require.Equal(t, "//eventbus.sakura.ad.jp/eventlog", request.Settings.Source)
		require.Equal(t, []string{"created"}, request.Settings.Types)
		require.Len(t, request.Settings.Conditions, 1)
	})

	t.Run("更新", func(t *testing.T) {
		request, err := TriggerUpdateInput{ID: "123", Condition: []string{"key=zone,op=in,value=is1b"}}.Request()

		require.NoError(t, err)
		require.Equal(t, "123", request.ID)
		require.Len(t, request.Conditions, 1)
		require.Nil(t, request.Name)
	})

	for _, test := range []struct {
		name      string
		condition string
		want      string
	}{
		{"必須キーの不足", "key=zone,op=eq", "--condition: 必須キーがありません: value"},
		{"不正な形式", "zone", "--condition"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := TriggerCreateInput{Name: "trigger", Condition: []string{test.condition}}.Request()
			require.ErrorContains(t, err, test.want)

			_, err = TriggerUpdateInput{ID: "123", Condition: []string{test.condition}}.Request()
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestProjectionError(t *testing.T) {
	cause := errors.New("projection failed")

	t.Run("対象が分からなければ ID を含めない", func(t *testing.T) {
		err := projectionError(nil, cause)

		require.ErrorIs(t, err, cause)
		require.NotContains(t, err.Error(), "ID:")
	})

	t.Run("変更の成功と ID を伝える", func(t *testing.T) {
		err := projectionError(&v1.CommonServiceItem{ID: "123"}, cause)

		require.ErrorIs(t, err, cause)
		require.ErrorContains(t, err, "API 操作は成功しましたが")
		require.ErrorContains(t, err, "ID: 123")
	})
}
