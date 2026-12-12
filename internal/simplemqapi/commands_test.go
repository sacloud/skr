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

package simplemqapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/queue"
	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/core"
)

// fakeQueueAPI は、手書きの操作が呼び出す API の値を記録する QueueAPI です。
type fakeQueueAPI struct {
	QueueAPI
	createRequest queue.CreateQueueRequest
	configID      string
	configRequest queue.ConfigQueueRequest
	count         int
	apiKey        string
	err           error
}

func (f *fakeQueueAPI) Create(_ context.Context, request queue.CreateQueueRequest) (*queue.CommonServiceItem, error) {
	f.createRequest = request
	return &queue.CommonServiceItem{}, f.err
}

func (f *fakeQueueAPI) Config(_ context.Context, id string, request queue.ConfigQueueRequest) (*queue.CommonServiceItem, error) {
	f.configID = id
	f.configRequest = request
	return &queue.CommonServiceItem{}, f.err
}

func (f *fakeQueueAPI) CountMessages(_ context.Context, _ string) (int, error) {
	return f.count, f.err
}

func (f *fakeQueueAPI) RotateAPIKey(_ context.Context, _ string) (string, error) {
	return f.apiKey, f.err
}

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestQueueCreateInputRequest(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		request, err := QueueCreateInput{Name: new("sample-queue"), Description: new("test queue")}.Request()
		require.NoError(t, err)
		require.Equal(t, queue.QueueName("sample-queue"), request.CommonServiceItem.Name)
		require.True(t, request.CommonServiceItem.Description.IsSet())
		require.Equal(t, "test queue", request.CommonServiceItem.Description.Value)
	})

	t.Run("missing name", func(t *testing.T) {
		_, err := QueueCreateInput{}.Request()
		require.ErrorContains(t, err, "--name が必要です")
	})

	t.Run("empty name", func(t *testing.T) {
		_, err := QueueCreateInput{Name: new("")}.Request()
		require.ErrorContains(t, err, "--name が必要です")
	})

	t.Run("request json from file", func(t *testing.T) {
		path := writeTempFile(t, `{"CommonServiceItem":{"Name":"json-queue"}}`)
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new("@" + path)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, queue.QueueName("json-queue"), request.CommonServiceItem.Name)
	})

	t.Run("request json sets simplemq provider", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Name":"json-queue","Provider":{"Class":"other"}}}`)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, queue.QueueName("json-queue"), request.CommonServiceItem.Name)
		require.Equal(t, queue.CreateQueueRequestCommonServiceItemProviderClassSimplemq, request.CommonServiceItem.Provider.Class)
	})

	t.Run("request json inline", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Name":"inline-queue"}}`)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, queue.QueueName("inline-queue"), request.CommonServiceItem.Name)
	})

	t.Run("request and flags are exclusive", func(t *testing.T) {
		input := QueueCreateInput{Name: new("sample-queue")}
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Name":"json-queue"}}`)
		_, err := input.Request()
		require.ErrorContains(t, err, "併用できません")
	})

	t.Run("rejects top-level null", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new("null")
		_, err := input.Request()
		require.ErrorContains(t, err, "オブジェクトで指定してください")
	})

	t.Run("rejects unknown field inside provider", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Name":"json-queue","Provider":{"Class":"other","Unknown":1}}}`)
		// Provider の Class を補正しても、他の未知の項目は検査の対象に残します
		_, err := input.Request()
		require.ErrorContains(t, err, "--allow-unknown-fields")
	})

	t.Run("unknown field is rejected unless allowed", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Name":"json-queue","Unknown":1}}`)
		_, err := input.Request()
		require.ErrorContains(t, err, "--allow-unknown-fields")

		input.PlainRequestFlag.AllowUnknownFields = true
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, queue.QueueName("json-queue"), request.CommonServiceItem.Name)
	})

	t.Run("missing request file", func(t *testing.T) {
		var input QueueCreateInput
		input.PlainRequestFlag.Request = new("@" + filepath.Join(t.TempDir(), "missing.json"))
		_, err := input.Request()
		require.Error(t, err)
	})
}

func TestQueueCreateInputCall(t *testing.T) {
	api := &fakeQueueAPI{}
	request := queue.CreateQueueRequest{CommonServiceItem: queue.CreateQueueRequestCommonServiceItem{Name: "sample-queue"}}
	_, err := QueueCreateInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, request, api.createRequest)

	api.err = errors.New("create failed")
	_, err = QueueCreateInput{}.Call(context.Background(), api, request)
	require.ErrorIs(t, err, api.err)
}

func TestQueueConfigInputRequest(t *testing.T) {
	settings := queue.Settings{VisibilityTimeoutSeconds: 30, ExpireSeconds: 345600}

	t.Run("flags", func(t *testing.T) {
		request, err := QueueConfigInput{VisibilityTimeoutSeconds: new(30), ExpireSeconds: new(345600)}.Request()
		require.NoError(t, err)
		require.Equal(t, settings, request.CommonServiceItem.Settings)
	})

	t.Run("explicit zero is kept", func(t *testing.T) {
		request, err := QueueConfigInput{VisibilityTimeoutSeconds: new(0), ExpireSeconds: new(345600)}.Request()
		require.NoError(t, err)
		require.Equal(t, queue.VisibilityTimeoutSeconds(0), request.CommonServiceItem.Settings.VisibilityTimeoutSeconds)
	})

	t.Run("missing flags", func(t *testing.T) {
		_, err := QueueConfigInput{}.Request()
		require.ErrorContains(t, err, "--visibility-timeout-seconds と --expire-seconds が必要です")

		_, err = QueueConfigInput{VisibilityTimeoutSeconds: new(30)}.Request()
		require.ErrorContains(t, err, "--expire-seconds が必要です")

		_, err = QueueConfigInput{ExpireSeconds: new(345600)}.Request()
		require.ErrorContains(t, err, "--visibility-timeout-seconds が必要です")
	})

	t.Run("request json", func(t *testing.T) {
		var input QueueConfigInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Settings":{"VisibilityTimeoutSeconds":30,"ExpireSeconds":345600}}}`)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, settings, request.CommonServiceItem.Settings)
	})

	t.Run("request and flags are exclusive", func(t *testing.T) {
		input := QueueConfigInput{ExpireSeconds: new(345600)}
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Settings":{"VisibilityTimeoutSeconds":30,"ExpireSeconds":345600}}}`)
		_, err := input.Request()
		require.ErrorContains(t, err, "併用できません")
	})

	t.Run("unknown field is rejected", func(t *testing.T) {
		var input QueueConfigInput
		input.PlainRequestFlag.Request = new(`{"CommonServiceItem":{"Settings":{"VisibilityTimeoutSeconds":30,"ExpireSeconds":345600,"Unknown":1}}}`)
		_, err := input.Request()
		require.ErrorContains(t, err, "--allow-unknown-fields")
	})
}

func TestQueueConfigInputCall(t *testing.T) {
	api := &fakeQueueAPI{}
	request := queue.ConfigQueueRequest{CommonServiceItem: queue.ConfigQueueRequestCommonServiceItem{
		Settings: queue.Settings{VisibilityTimeoutSeconds: 30, ExpireSeconds: 345600},
	}}
	_, err := QueueConfigInput{ID: "queue-id"}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, "queue-id", api.configID)
	require.Equal(t, request, api.configRequest)
}

func TestQueueCountMessagesInputCall(t *testing.T) {
	_, err := QueueCountMessagesInput{ID: "queue-id"}.Request()
	require.NoError(t, err)

	output, err := QueueCountMessagesInput{ID: "queue-id"}.Call(context.Background(), &fakeQueueAPI{count: 3}, core.NoRequest{})
	require.NoError(t, err)
	require.Equal(t, map[string]int{"Count": 3}, output)

	_, err = QueueCountMessagesInput{ID: "queue-id"}.Call(context.Background(), &fakeQueueAPI{err: errors.New("count failed")}, core.NoRequest{})
	require.Error(t, err)
}

func TestQueueRotateAPIKeyInputCall(t *testing.T) {
	output, err := QueueRotateAPIKeyInput{ID: "queue-id"}.Call(context.Background(), &fakeQueueAPI{apiKey: "issued-key"}, core.NoRequest{})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"APIKey": "issued-key"}, output)

	_, err = QueueRotateAPIKeyInput{ID: "queue-id"}.Call(context.Background(), &fakeQueueAPI{err: errors.New("rotate failed")}, core.NoRequest{})
	require.Error(t, err)
}

func TestNewMessageAPIReadsAPIKeyFile(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		_, err := NewMessageAPI("queue", filepath.Join(t.TempDir(), "missing.key"), false)
		require.ErrorContains(t, err, "read secret file")
	})

	t.Run("blank file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "blank.key")
		require.NoError(t, os.WriteFile(path, []byte(" \n"), 0o600))
		_, err := NewMessageAPI("queue", path, false)
		require.ErrorContains(t, err, "API key file is empty")
	})
}
