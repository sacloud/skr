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

package kmsapi

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/api/kms"
	v1 "github.com/sacloud/sacloud-sdk-go/api/kms/apis/v1"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

type Commands struct {
	// Key は KMS キーの生成・手書きコマンド集合です。operationId 派生名への移行 (ADR 0074) に合わせ、
	// key グループ階層を Kong の embed で展開して 1 階層のフラット構造にしています。
	Key KeyCommands `embed:""`
}

// KeyCreateInput は Create の入力です。
// リクエストは BYOK の秘密鍵 (PlainKey) を含められるため、--request の JSON の直接指定を受け付けません。
type KeyCreateInput struct {
	core.ProtectedRequestFlag `set:"request_help=PlainKey (BYOK の秘密鍵) を含められます。Name、Description、Tags、PlainKey を指定できます。"`
	Name                      *string `help:"必須: キー名 (1〜255 文字)。例: my-key"`
	Description               *string `help:"任意: キーの説明。"`
	PlainKeyFile              *string `name:"plain-key-file" help:"任意: BYOK モードでインポートする秘密鍵。256 bit の対称鍵を base64 エンコードした内容のファイルを指定し、- の場合は標準入力から読み込みます。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in KeyCreateInput) Request() (*kms.CreateParams, error) {
	var request kms.CreateParams
	flagsSet := in.Name != nil || in.Description != nil || in.PlainKeyFile != nil
	decoded, err := in.DecodeRequest(&request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &request, nil
	}
	if in.Name == nil || *in.Name == "" {
		return nil, fmt.Errorf("--name が必要です (--request JSON も指定できます)")
	}
	request.Name = *in.Name
	request.Description = in.Description
	if in.PlainKeyFile != nil {
		data, err := readSecretFile(*in.PlainKeyFile)
		if err != nil {
			return nil, err
		}
		plainKey := strings.TrimSpace(string(data))
		if plainKey == "" {
			return nil, fmt.Errorf("plain key file is empty")
		}
		request.PlainKey = &plainKey
	}
	return &request, nil
}

// Call は KMS キーを作成します。
func (in KeyCreateInput) Call(ctx context.Context, api KeyAPI, request *kms.CreateParams) (any, error) {
	return api.Create(ctx, *request)
}

// KeyChangeStatusInput は ChangeStatus の入力です。
type KeyChangeStatusInput struct {
	core.NoRequestJSON
	ID     string `arg:"" help:"状態を変更する KMS キー ID。"`
	Status string `name:"status" required:"" help:"必須: 設定する状態。active (有効: 暗号化・復号可)、restricted (制限中: 復号のみ可)、suspended (一時停止中: 操作不可) のいずれか。"`
}

// Request は、--status の値を API の状態へ変換します。
func (in KeyChangeStatusInput) Request() (v1.ChangeKeyStateRequestStatus, error) {
	return changeKeyStateStatus(in.Status)
}

// Call は KMS キーの状態を変更します。
func (in KeyChangeStatusInput) Call(ctx context.Context, api KeyAPI, status v1.ChangeKeyStateRequestStatus) (any, error) {
	return api.ChangeStatus(ctx, in.ID, status)
}

// KeyEncryptInput は Encrypt の入力です。
type KeyEncryptInput struct {
	core.NoRequestJSON
	ID        string `arg:"" help:"暗号化に使う KMS キー ID。"`
	PlainFile string `name:"plain-file" required:"" help:"必須: 暗号化する平文のファイル。- の場合は標準入力から読み込みます。平文は API 向けに base64 エンコードされて送信されます。"`
	Algo      string `name:"algo" help:"任意: 暗号化アルゴリズム。aes-256-gcm (既定)、aes-256-cbc、aes-256-kw のいずれか。"`
}

// KeyEncryptRequest は、暗号化する平文とアルゴリズムです。
type KeyEncryptRequest struct {
	Plain []byte
	Algo  v1.EncryptionRequestAlgo
}

// Request は、平文をファイルまたは標準入力から読み込み、アルゴリズムを検証します。
func (in KeyEncryptInput) Request() (KeyEncryptRequest, error) {
	algo, err := encryptionRequestAlgo(in.Algo)
	if err != nil {
		return KeyEncryptRequest{}, err
	}
	plain, err := readSecretFile(in.PlainFile)
	if err != nil {
		return KeyEncryptRequest{}, err
	}
	if len(plain) == 0 {
		return KeyEncryptRequest{}, fmt.Errorf("plain file is empty")
	}
	return KeyEncryptRequest{Plain: plain, Algo: algo}, nil
}

// Call は平文を暗号化し、暗号文 (base64 テキスト) を返します。
func (in KeyEncryptInput) Call(ctx context.Context, api KeyAPI, request KeyEncryptRequest) (any, error) {
	return api.Encrypt(ctx, in.ID, request.Plain, request.Algo)
}

// KeyDecryptInput は Decrypt の入力です。
type KeyDecryptInput struct {
	core.NoRequestJSON
	ID         string `arg:"" help:"復号に使う KMS キー ID。"`
	CipherFile string `name:"cipher-file" required:"" help:"必須: encrypt-data-with-key が出力した暗号文 (base64 テキスト) のファイル。- の場合は標準入力から読み込みます。encrypt-data-with-key の JSON 出力をリダイレクトしたファイルもそのまま使えます。復号した平文はバイト列のまま標準出力に出力され、--query と --query-raw は適用されません。"`
}

// Request は、暗号文をファイルまたは標準入力から読み込みます。
func (in KeyDecryptInput) Request() (string, error) {
	data, err := readSecretFile(in.CipherFile)
	if err != nil {
		return "", err
	}
	return decodeCipherText(data)
}

// Call は暗号文を復号します。平文は加工せず、そのまま標準出力へ書き出します。
func (in KeyDecryptInput) Call(ctx context.Context, api KeyAPI, cipher string) (any, error) {
	plain, err := api.Decrypt(ctx, in.ID, cipher)
	if err != nil {
		return nil, err
	}
	return core.RawOutput(plain), nil
}

func NewKeyAPI(trace bool) (KeyAPI, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	kmsClient, err := kms.NewClient(client)
	if err != nil {
		return nil, err
	}
	return kms.NewKeyOp(kmsClient), nil
}

// changeKeyStateStatus は状態の選択値を検証します。
func changeKeyStateStatus(value string) (v1.ChangeKeyStateRequestStatus, error) {
	status := v1.ChangeKeyStateRequestStatus(value)
	switch status {
	case v1.ChangeKeyStateRequestStatusActive, v1.ChangeKeyStateRequestStatusRestricted, v1.ChangeKeyStateRequestStatusSuspended:
		return status, nil
	default:
		return "", fmt.Errorf("--status には active、restricted、suspended のいずれかを指定してください")
	}
}

// encryptionRequestAlgo は暗号化アルゴリズムの選択値を検証します。未指定の場合は
// API の既定値 aes-256-gcm を返します。
func encryptionRequestAlgo(value string) (v1.EncryptionRequestAlgo, error) {
	if value == "" {
		return v1.EncryptionRequestAlgoAes256Gcm, nil
	}
	algo := v1.EncryptionRequestAlgo(value)
	switch algo {
	case v1.EncryptionRequestAlgoAes256Gcm, v1.EncryptionRequestAlgoAes256Cbc, v1.EncryptionRequestAlgoAes256Kw:
		return algo, nil
	default:
		return "", fmt.Errorf("--algo には aes-256-gcm、aes-256-cbc、aes-256-kw のいずれかを指定してください")
	}
}

// decodeCipherText は暗号文の入力を正規化します。encrypt-data-with-key の JSON 出力を
// リダイレクトしたファイル (引用符付き) と、引用符のない base64 テキストの
// 両方を受け付けます。
func decodeCipherText(data []byte) (string, error) {
	cipher := strings.TrimSpace(string(data))
	cipher = strings.Trim(cipher, "\"")
	if cipher == "" {
		return "", fmt.Errorf("cipher file is empty")
	}
	return cipher, nil
}

func readSecretFile(path string) ([]byte, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read secret from standard input: %w", err)
		}
		return data, nil
	}
	//nolint:gosec // パスは --plain-key-file、--plain-file、--cipher-file 経由でユーザーが明示的に指定したものです。
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read secret file: %w", err)
	}
	return data, nil
}
