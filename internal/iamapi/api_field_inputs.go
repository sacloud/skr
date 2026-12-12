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

package iamapi

import (
	"context"
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/folder"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/organization"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/project"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/projectapikey"
	v1 "github.com/sacloud/sacloud-sdk-go/api/iam/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

// このファイルの入力の型は、--request の JSON を API のフィールド名 (parent_id など) で受け取ります。
// リクエストの型が json タグを持たず、そのままデコードすると API のフィールド名を受け取れないため、
// 入力の型を手書きにしています。JSON は API のフィールド名のタグを付けた構造体へ共通の処理でデコードし、
// リクエストの型へ詰め替えます。リクエストの型にフィールドが増えたときは、構造体と詰め替えの両方に追加します。

// folderCreateBody は、フォルダ作成の JSON を API のフィールド名で受け取ります。
type folderCreateBody struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	ParentID    *int    `json:"parent_id"`
}

// FolderCreateInput は Create の入力です。
type FolderCreateInput struct {
	core.PlainRequestFlag `set:"request_help=フォルダ名、説明、任意の親フォルダ ID を含む JSON。直接指定するか @path.json で読み込みます。"`
	Name                  *string `name:"name" help:"必須: フォルダ名。"`
	Description           *string `name:"description" help:"任意: フォルダの説明。"`
	ParentID              *int    `name:"parent-id" help:"任意: 親フォルダ ID。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in FolderCreateInput) Request() (*folder.CreateParams, error) {
	flagsSet := in.Name != nil || in.Description != nil || in.ParentID != nil
	var body folderCreateBody
	decoded, err := in.DecodeRequest(&body, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &folder.CreateParams{Name: body.Name, Description: body.Description, ParentID: body.ParentID}, nil
	}
	if !flagsSet {
		return nil, fmt.Errorf("--request または個別フラグが必要です")
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name が必要です")
	}
	return &folder.CreateParams{Name: *in.Name, Description: in.Description, ParentID: in.ParentID}, nil
}

// Call は IAM フォルダを作成します。
func (in FolderCreateInput) Call(ctx context.Context, api FolderAPI, request *folder.CreateParams) (any, error) {
	return api.Create(ctx, *request)
}

// projectCreateBody は、プロジェクト作成の JSON を API のフィールド名で受け取ります。
type projectCreateBody struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	ParentFolderID *int   `json:"parent_folder_id"`
}

// ProjectCreateInput は Create の入力です。
type ProjectCreateInput struct {
	core.PlainRequestFlag `set:"request_help=プロジェクトコード、名前、説明を含む JSON。直接指定するか @path.json で読み込みます。コード、名前、説明は必須です。"`
	Code                  *string `name:"code" help:"必須: プロジェクトコード。"`
	Name                  *string `name:"name" help:"必須: プロジェクト名。"`
	Description           *string `name:"description" help:"必須: プロジェクトの説明。"`
	ParentFolderID        *int    `name:"parent-folder-id" help:"任意: 親フォルダ ID。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in ProjectCreateInput) Request() (*project.CreateParams, error) {
	flagsSet := in.Code != nil || in.Name != nil || in.Description != nil || in.ParentFolderID != nil
	var body projectCreateBody
	decoded, err := in.DecodeRequest(&body, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &project.CreateParams{
			Code:           body.Code,
			Name:           body.Name,
			Description:    body.Description,
			ParentFolderID: body.ParentFolderID,
		}, nil
	}
	if !flagsSet {
		return nil, fmt.Errorf("--request または個別フラグが必要です")
	}
	if in.Code == nil {
		return nil, fmt.Errorf("--code が必要です")
	}
	if in.Name == nil {
		return nil, fmt.Errorf("--name が必要です")
	}
	if in.Description == nil {
		return nil, fmt.Errorf("--description が必要です")
	}
	return &project.CreateParams{
		Code:           *in.Code,
		Name:           *in.Name,
		Description:    *in.Description,
		ParentFolderID: in.ParentFolderID,
	}, nil
}

// Call は IAM プロジェクトを作成します。
func (in ProjectCreateInput) Call(ctx context.Context, api ProjectAPI, request *project.CreateParams) (any, error) {
	return api.Create(ctx, *request)
}

// servicePolicyFilterBody は、サービス利用ポリシーの絞り込み条件の JSON を API のフィールド名で受け取ります。
type servicePolicyFilterBody struct {
	IsActive *bool                                 `json:"is_active"`
	IsDryRun *bool                                 `json:"is_dry_run"`
	Name     *string                               `json:"name"`
	Code     *string                               `json:"code"`
	Type     *v1.ReadOrganizationServicePolicyType `json:"type"`
}

// OrganizationReadServicePolicyInput は ReadServicePolicy の入力です。
type OrganizationReadServicePolicyInput struct {
	core.PlainRequestFlag `set:"request_help=サービス利用ポリシーの絞り込み条件 JSON。省略すると既定の条件で取得します。直接指定するか @path.json で読み込みます。--request と個別フラグは併用できません。"`
	IsActive              *bool   `name:"is-active" help:"任意: 有効状態で絞り込みます。"`
	IsDryRun              *bool   `name:"is-dry-run" help:"任意: ドライラン状態で絞り込みます。"`
	Name                  *string `name:"name" help:"任意: サービス名で絞り込みます。"`
	Code                  *string `name:"code" help:"任意: サービスコードで絞り込みます。"`
	Type                  *string `name:"type" help:"任意: サービスポリシーの型で絞り込みます。"`
}

// Request は、--request の JSON または個別フラグから絞り込み条件を組み立てます。どちらも省略できます。
func (in OrganizationReadServicePolicyInput) Request() (*organization.GetServicePolicyParams, error) {
	flagsSet := in.IsActive != nil || in.IsDryRun != nil || in.Name != nil || in.Code != nil || in.Type != nil
	var body servicePolicyFilterBody
	decoded, err := in.DecodeRequest(&body, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &organization.GetServicePolicyParams{
			IsActive: body.IsActive,
			IsDryRun: body.IsDryRun,
			Name:     body.Name,
			Code:     body.Code,
			Type:     body.Type,
		}, nil
	}
	request := &organization.GetServicePolicyParams{
		IsActive: in.IsActive,
		IsDryRun: in.IsDryRun,
		Name:     in.Name,
		Code:     in.Code,
	}
	if in.Type != nil {
		value := v1.ReadOrganizationServicePolicyType(*in.Type)
		request.Type = &value
	}
	return request, nil
}

// Call は組織のサービス利用ポリシーを取得します。
func (in OrganizationReadServicePolicyInput) Call(ctx context.Context, api OrganizationAPI, request *organization.GetServicePolicyParams) (any, error) {
	return api.ReadServicePolicy(ctx, *request)
}

// apiKeyCreateBody は、API キー作成の JSON を API のフィールド名で受け取ります。
type apiKeyCreateBody struct {
	ProjectID        int      `json:"project_id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	ServerResourceID *string  `json:"server_resource_id"`
	IamRoles         []string `json:"iam_roles"`
	Zone             *string  `json:"zone_id"`
}

// ProjectAPIKeyCreateInput は Create の入力です。
type ProjectAPIKeyCreateInput struct {
	core.PlainRequestFlag `set:"request_help=API キー作成リクエスト全体を JSON で指定します。必須の project_id、name、description、IAM ロール配列 iam_roles を含めてください。シングルサーバコントロールパネルで使うキーは server_resource_id と zone_id も指定します（https://manual.sakura.ad.jp/cloud/api/apikey.html）。直接指定するか @path.json で読み込みます。レスポンスには秘密情報（アクセストークンとシークレット）が含まれるため、出力を安全に保管してください。"`
}

// Request は、--request の JSON から作成リクエストを組み立てます。
func (in ProjectAPIKeyCreateInput) Request() (*projectapikey.CreateParams, error) {
	var body apiKeyCreateBody
	decoded, err := in.DecodeRequest(&body, false)
	if err != nil {
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return &projectapikey.CreateParams{
		ProjectID:        body.ProjectID,
		Name:             body.Name,
		Description:      body.Description,
		ServerResourceID: body.ServerResourceID,
		IamRoles:         body.IamRoles,
		Zone:             body.Zone,
	}, nil
}

// Call はプロジェクト API キーを作成します。
func (in ProjectAPIKeyCreateInput) Call(ctx context.Context, api ProjectAPIKeyAPI, request *projectapikey.CreateParams) (any, error) {
	return api.Create(ctx, *request)
}

// apiKeyUpdateBody は、API キー更新の JSON を API のフィールド名で受け取ります。
type apiKeyUpdateBody struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	ServerResourceID *string  `json:"server_resource_id"`
	IamRoles         []string `json:"iam_roles"`
	Zone             *string  `json:"zone_id"`
}

// ProjectAPIKeyUpdateInput は Update の入力です。
type ProjectAPIKeyUpdateInput struct {
	ID                    int `arg:"" name:"id" help:"更新する API キー ID。"`
	core.PlainRequestFlag `set:"request_help=変更後の API キー設定全体を含む JSON。直接指定するか @path.json で読み込みます。"`
}

// Request は、--request の JSON から更新リクエストを組み立てます。
func (in ProjectAPIKeyUpdateInput) Request() (*projectapikey.UpdateParams, error) {
	var body apiKeyUpdateBody
	decoded, err := in.DecodeRequest(&body, false)
	if err != nil {
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return &projectapikey.UpdateParams{
		Name:             body.Name,
		Description:      body.Description,
		ServerResourceID: body.ServerResourceID,
		IamRoles:         body.IamRoles,
		Zone:             body.Zone,
	}, nil
}

// Call はプロジェクト API キーを更新します。
func (in ProjectAPIKeyUpdateInput) Call(ctx context.Context, api ProjectAPIKeyAPI, request *projectapikey.UpdateParams) (any, error) {
	return api.Update(ctx, in.ID, *request)
}
