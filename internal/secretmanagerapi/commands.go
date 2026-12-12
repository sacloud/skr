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

// Package secretmanagerapi はさくらのクラウド シークレットマネージャーの
// コマンド実装を提供します。
package secretmanagerapi

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	secretmanager "github.com/sacloud/sacloud-sdk-go/api/secretmanager"
	v1 "github.com/sacloud/sacloud-sdk-go/api/secretmanager/apis/v1"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

// Commands は secretmanager-api のコマンド群です。operationId 派生名への移行 (ADR 0074) に合わせ、
// vault / secret のグループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
type Commands struct {
	Vault  VaultCommands  `embed:""`
	Secret SecretCommands `embed:""`
}

// SecretCreateInput は Create の入力です。値を引数や --request の JSON で受け取らないため、
// --value-file のファイルまたは標準入力から読み込みます。
type SecretCreateInput struct {
	core.NoRequestJSON
	VaultID   string  `arg:"" help:"シークレットを作成する Vault のリソース ID。"`
	Name      *string `name:"name" required:"" help:"必須: シークレット名 (1〜255 文字)。例: db-password"`
	ValueFile *string `name:"value-file" required:"" help:"必須: シークレットの値のファイル。- の場合は標準入力から読み込みます。前後の空白は除去されます。値を直接引数に指定することはできません。"`
}

// Request は、--value-file から値を読み込み、作成リクエストを組み立てます。
func (in SecretCreateInput) Request() (*secretmanager.CreateSecretParams, error) {
	if in.Name == nil {
		return nil, fmt.Errorf("--name が必要です")
	}
	if in.ValueFile == nil {
		return nil, fmt.Errorf("--value-file が必要です")
	}
	data, err := readSecretFile(*in.ValueFile)
	if err != nil {
		return nil, err
	}
	value, err := secretValue(data)
	if err != nil {
		return nil, err
	}
	return &secretmanager.CreateSecretParams{Name: *in.Name, Value: value}, nil
}

// Call はシークレットを作成または更新します。
func (in SecretCreateInput) Call(ctx context.Context, api SecretAPI, request *secretmanager.CreateSecretParams) (any, error) {
	return api.Create(ctx, in.VaultID, *request)
}

// SecretUnveilInput は Unveil の入力です。値をそのまま標準出力へ出力するため、
// --query と --query-raw は適用されません。
type SecretUnveilInput struct {
	core.NoRequestJSON
	VaultID string `arg:"" help:"シークレットが属する Vault のリソース ID。"`
	Name    string `arg:"" help:"取得するシークレット名。"`
	Version *int   `name:"secret-version" help:"任意: 取得するバージョン番号。省略すると最新バージョンを取得します。"`
}

// Request は API へ渡すリクエストを持たないため、何もしません。
func (in SecretUnveilInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はシークレットの値を取得します。値は加工せず、そのまま標準出力へ書き出します。
func (in SecretUnveilInput) Call(ctx context.Context, api SecretAPI, _ core.NoRequest) (any, error) {
	result, err := api.Unveil(ctx, in.VaultID, in.Name, in.Version)
	if err != nil {
		return nil, err
	}
	return core.RawOutput(result.Value), nil
}

// secretOp は Vault のリソース ID をメソッド引数で受け取り、SDK の SecretOp を
// 生成して委譲する SecretAPI 実装です。SDK の Secret 操作は Vault スコープの
// クライアント (NewSecretOp) で提供されるため、Vault ID をコマンドの位置引数で
// 受け付けるためにこのアダプタを介します。
type secretOp struct {
	client *v1.Client
}

func (op *secretOp) List(ctx context.Context, vaultID string, count, from *int) ([]v1.SecretResponse, error) {
	return secretmanager.NewSecretOp(op.client, vaultID).List(ctx, count, from)
}

func (op *secretOp) Create(ctx context.Context, vaultID string, request secretmanager.CreateSecretParams) (*v1.CreateSecretResponse, error) {
	return secretmanager.NewSecretOp(op.client, vaultID).Create(ctx, request)
}

func (op *secretOp) Delete(ctx context.Context, vaultID string, name string) error {
	return secretmanager.NewSecretOp(op.client, vaultID).Delete(ctx, name)
}

func (op *secretOp) Unveil(ctx context.Context, vaultID string, name string, version *int) (*v1.UnveilResponse, error) {
	return secretmanager.NewSecretOp(op.client, vaultID).Unveil(ctx, secretmanager.UnveilParams{Name: name, Version: version})
}

// NewVaultAPI は Vault コマンド用の API を構築します。
func NewVaultAPI(trace bool) (VaultAPI, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	smClient, err := secretmanager.NewClient(client)
	if err != nil {
		return nil, err
	}
	return secretmanager.NewVaultOp(smClient), nil
}

// NewSecretAPI は Secret コマンド用の API を構築します。
func NewSecretAPI(trace bool) (SecretAPI, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	smClient, err := secretmanager.NewClient(client)
	if err != nil {
		return nil, err
	}
	return &secretOp{client: smClient}, nil
}

// secretValue はシークレットの値を正規化します。前後の空白は除去します。
func secretValue(data []byte) (string, error) {
	value := strings.TrimSpace(string(data))
	if value == "" {
		return "", fmt.Errorf("secret value file is empty")
	}
	return value, nil
}

func readSecretFile(path string) ([]byte, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read secret from standard input: %w", err)
		}
		return data, nil
	}
	//nolint:gosec // パスは --value-file 経由でユーザーが明示的に指定したものです。
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read secret file: %w", err)
	}
	return data, nil
}
