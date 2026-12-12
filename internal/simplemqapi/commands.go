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
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/api/simplemq"
	"github.com/sacloud/sacloud-sdk-go/api/simplemq/apis/v1/queue"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

// Commands は SimpleMQ のコマンド集合です。operationId 派生名への移行 (ADR 0074) に合わせ、
// リソース別のグループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
type Commands struct {
	Queue   QueueCommands   `embed:""`
	Message MessageCommands `embed:""`
}

// QueueCreateInput は Create の入力です。
// リクエストに秘密情報を含まないため、--request の JSON を直接指定できます。
type QueueCreateInput struct {
	core.PlainRequestFlag `set:"request_help=CommonServiceItem.Name は5〜64文字の英数字またはハイフンです。Provider.Class は simplemq に設定します。Tags と Icon は JSON で指定します。例: --request='{\"CommonServiceItem\":{\"Name\":\"sample-queue\"}}'"`
	Name                  *string `help:"必須: キュー名 (5〜64文字の英数字またはハイフン)。例: sample-queue"`
	Description           *string `help:"任意: キューの説明。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in QueueCreateInput) Request() (queue.CreateQueueRequest, error) {
	var request queue.CreateQueueRequest
	flagsSet := in.Name != nil || in.Description != nil
	decoded, err := in.DecodeAdjustedRequest(addSimpleMQProvider, &request, flagsSet)
	if err != nil {
		return queue.CreateQueueRequest{}, err
	}
	if decoded {
		return request, nil
	}
	if in.Name == nil || *in.Name == "" {
		return queue.CreateQueueRequest{}, fmt.Errorf("--name が必要です (--request JSON も指定できます)")
	}
	request.CommonServiceItem.Name = queue.QueueName(*in.Name)
	if in.Description != nil {
		request.CommonServiceItem.Description = queue.NewOptString(*in.Description)
	}
	return request, nil
}

// addSimpleMQProvider は、--request の JSON の CommonServiceItem に SimpleMQ のプロバイダークラスを設定します。
// API のリクエスト型は Provider を必須として読み込むため、JSON で Provider を省略した場合も設定が必要です。
// 指定された Provider の Class は SimpleMQ に置き換えます。
func addSimpleMQProvider(input string) (string, error) {
	var request map[string]json.RawMessage
	if err := core.DecodeRequest(input, &request); err != nil {
		return "", err
	}
	if request == nil {
		return "", fmt.Errorf("--request の JSON はオブジェクトで指定してください")
	}
	item := map[string]json.RawMessage{}
	if raw, ok := request["CommonServiceItem"]; ok {
		if err := json.Unmarshal(raw, &item); err != nil {
			return "", fmt.Errorf("decode CommonServiceItem: %w", err)
		}
		if item == nil {
			item = map[string]json.RawMessage{}
		}
	}
	// Class だけを SimpleMQ に設定します。Provider の他の項目は残し、後続の未知フィールドの検査に委ねます。
	providerItem := map[string]json.RawMessage{}
	if raw, ok := item["Provider"]; ok {
		if err := json.Unmarshal(raw, &providerItem); err != nil {
			return "", fmt.Errorf("decode Provider: %w", err)
		}
		if providerItem == nil {
			providerItem = map[string]json.RawMessage{}
		}
	}
	class, err := json.Marshal(queue.CreateQueueRequestCommonServiceItemProviderClassSimplemq)
	if err != nil {
		return "", fmt.Errorf("encode SimpleMQ provider class: %w", err)
	}
	providerItem["Class"] = class
	provider, err := json.Marshal(providerItem)
	if err != nil {
		return "", fmt.Errorf("encode SimpleMQ provider: %w", err)
	}
	item["Provider"] = provider
	raw, err := json.Marshal(item)
	if err != nil {
		return "", fmt.Errorf("encode CommonServiceItem: %w", err)
	}
	request["CommonServiceItem"] = raw
	data, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("encode create request: %w", err)
	}
	return string(data), nil
}

// Call はキューを作成します。
func (in QueueCreateInput) Call(ctx context.Context, api QueueAPI, request queue.CreateQueueRequest) (any, error) {
	return api.Create(ctx, request)
}

// QueueConfigInput は Config の入力です。
// リクエストに秘密情報を含まないため、--request の JSON を直接指定できます。
type QueueConfigInput struct {
	core.PlainRequestFlag    `set:"request_help=Description、Tags、Icon など追加項目は JSON で指定します。例: --request='{\"CommonServiceItem\":{\"Settings\":{\"VisibilityTimeoutSeconds\":30,\"ExpireSeconds\":345600}}}'"`
	ID                       string `arg:"" name:"id" help:"設定を変更するキュー ID。"`
	VisibilityTimeoutSeconds *int   `name:"visibility-timeout-seconds" help:"必須: 可視性タイムアウト秒数 (5〜900)。API の CommonServiceItem.Settings.VisibilityTimeoutSeconds に対応します。--expire-seconds と併せて指定します。"`
	ExpireSeconds            *int   `name:"expire-seconds" help:"必須: メッセージ保存期間秒数 (60〜1209600)。API の CommonServiceItem.Settings.ExpireSeconds に対応します。--visibility-timeout-seconds と併せて指定します。"`
}

// Request は、--request の JSON または個別フラグから設定リクエストを組み立てます。
// 個別フラグで設定する場合は、2 つの項目を両方指定します。0 は明示的な値として扱います。
func (in QueueConfigInput) Request() (queue.ConfigQueueRequest, error) {
	var request queue.ConfigQueueRequest
	flagsSet := in.VisibilityTimeoutSeconds != nil || in.ExpireSeconds != nil
	decoded, err := in.DecodeRequest(&request, flagsSet)
	if err != nil {
		return queue.ConfigQueueRequest{}, err
	}
	if decoded {
		return request, nil
	}
	if in.VisibilityTimeoutSeconds == nil || in.ExpireSeconds == nil {
		var missing []string
		if in.VisibilityTimeoutSeconds == nil {
			missing = append(missing, "--visibility-timeout-seconds")
		}
		if in.ExpireSeconds == nil {
			missing = append(missing, "--expire-seconds")
		}
		return queue.ConfigQueueRequest{}, fmt.Errorf("%s が必要です (--request JSON も指定できます)", strings.Join(missing, " と "))
	}
	request.CommonServiceItem.Settings = queue.Settings{
		VisibilityTimeoutSeconds: queue.VisibilityTimeoutSeconds(*in.VisibilityTimeoutSeconds),
		ExpireSeconds:            queue.ExpireSeconds(*in.ExpireSeconds),
	}
	return request, nil
}

// Call はキューの設定を更新します。
func (in QueueConfigInput) Call(ctx context.Context, api QueueAPI, request queue.ConfigQueueRequest) (any, error) {
	return api.Config(ctx, in.ID, request)
}

// QueueCountMessagesInput は CountMessages の入力です。
type QueueCountMessagesInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"メッセージ数を取得するキュー ID。"`
}

// Request は入力を検証して API リクエストを組み立てます。
func (in QueueCountMessagesInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はメッセージ数を取得し、{"Count": 件数} の形で出力します。
func (in QueueCountMessagesInput) Call(ctx context.Context, api QueueAPI, _ core.NoRequest) (any, error) {
	count, err := api.CountMessages(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return map[string]int{"Count": count}, nil
}

// QueueRotateAPIKeyInput は RotateAPIKey の入力です。
type QueueRotateAPIKeyInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"キーを発行するキュー ID。"`
}

// Request は入力を検証して API リクエストを組み立てます。
func (in QueueRotateAPIKeyInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は API キーを発行し、{"APIKey": キー} の形で出力します。
func (in QueueRotateAPIKeyInput) Call(ctx context.Context, api QueueAPI, _ core.NoRequest) (any, error) {
	apiKey, err := api.RotateAPIKey(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return map[string]string{"APIKey": apiKey}, nil
}

func NewQueueAPI(trace bool) (QueueAPI, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	queueClient, err := simplemq.NewQueueClient(client)
	if err != nil {
		return nil, err
	}
	return simplemq.NewQueueOp(queueClient), nil
}

func NewMessageAPI(queueName, apiKeyFile string, trace bool) (MessageAPI, error) {
	data, err := readSecretFile(apiKeyFile)
	if err != nil {
		return nil, err
	}
	apiKey := strings.TrimSpace(string(data))
	if apiKey == "" {
		return nil, fmt.Errorf("API key file is empty")
	}

	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	messageClient, err := simplemq.NewMessageClient(apiKey, client)
	if err != nil {
		return nil, err
	}
	return simplemq.NewMessageOp(messageClient, queueName), nil
}

func readSecretFile(path string) ([]byte, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read secret from standard input: %w", err)
		}
		return data, nil
	}
	//nolint:gosec // パスは --api-key-file 経由でユーザーが明示的に指定したものです。
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read secret file: %w", err)
	}
	return data, nil
}
