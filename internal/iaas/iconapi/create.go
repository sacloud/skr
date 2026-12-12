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

package iconapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
)

// CreateInput は Create の入力です。
type CreateInput struct {
	core.PlainRequestFlag `set:"request_help=CreateRequest JSON を直接または @path.json で指定します。必須: Name、Base64 形式の Image。任意: Tags 配列。個別フラグとは併用できません。例: --request @icon-create.json"`
	Name                  *string   `name:"name" help:"必須: 作成するアイコンの名前。"`
	ImageFile             *string   `name:"image-file" help:"必須: PNG または JPEG の画像ファイル。API 用に Base64 形式へ変換します。画像データを引数に直接指定しないでください。"`
	Tags                  *[]string `name:"tags" sep:"," help:"任意: タグ。カンマ区切りで指定します。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
// 個別フラグを使う場合は、画像ファイルを読み込んで Base64 形式に変換します。
func (in CreateInput) Request() (*CreateRequest, error) {
	request := &CreateRequest{}
	flagsSet := in.Name != nil || in.ImageFile != nil || in.Tags != nil
	decoded, err := in.DecodeRequest(request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, nil
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name が必要です (--request JSON も指定できます)")
	}
	if in.ImageFile == nil {
		return nil, fmt.Errorf("--image-file が必要です (--request JSON も指定できます)")
	}
	image, err := readImageFile(*in.ImageFile)
	if err != nil {
		return nil, err
	}
	request.Name = *in.Name
	request.Image = image
	if in.Tags != nil {
		request.Tags = types.Tags(*in.Tags)
	}
	return request, nil
}

// Call はアイコンを作成します。
func (in CreateInput) Call(ctx context.Context, api API, request *CreateRequest) (any, error) {
	return api.CreateWithContext(ctx, request)
}

func readImageFile(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 画像パスはユーザーからの明示的な CLI 入力である。
	if err != nil {
		return "", fmt.Errorf("read icon image file: %w", err)
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
