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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/api/iam"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/folder"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/group"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/organization"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/project"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/projectapikey"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/user"
	v1 "github.com/sacloud/sacloud-sdk-go/api/iam/apis/v1"
	"github.com/sacloud/skr/internal/core"
	clientconfig "github.com/sacloud/skr/internal/saclient"
)

type Commands struct {
	// operationId 派生名への移行 (ADR 0074) に合わせ、グループ階層を Kong の embed で
	// 展開して 1 階層のフラット構造にしています。
	User             UserCommands             `embed:""`
	Group            GroupCommands            `embed:""`
	Policy           PolicyCommands           `embed:""`
	Auth             AuthCommands             `embed:""`
	Folder           FolderCommands           `embed:""`
	IAMRole          IAMRoleCommands          `embed:"" name:"iam-role"`
	IDPolicy         IDPolicyCommands         `embed:"" name:"id-policy"`
	IDRole           IDRoleCommands           `embed:"" name:"id-role"`
	Organization     OrganizationCommands     `embed:""`
	Project          ProjectCommands          `embed:""`
	ProjectAPIKey    ProjectAPIKeyCommands    `embed:"" name:"project-api-key"`
	SCIM             ScimCommands             `embed:""`
	ServicePolicy    ServicePolicyCommands    `embed:"" name:"service-policy"`
	ServicePrincipal ServicePrincipalCommands `embed:"" name:"service-principal"`
	SSO              SSOCommands              `embed:""`
	User2FA          User2FACommands          `embed:"" name:"user-2fa"`
}

// UserListInput は List の入力です。
type UserListInput struct {
	Page     *int    `name:"page" help:"任意: 取得するページ番号（1 開始）。"`
	PerPage  *int    `name:"per-page" help:"任意: 1 ページあたりの取得件数。"`
	Ordering *string `name:"ordering" help:"任意: 並び順。code または -code を指定します。"`
	core.NoRequestJSON
}

// Request は、個別フラグから一覧の検索条件を組み立てます。
func (in UserListInput) Request() (*user.ListParams, error) {
	params := user.ListParams{Page: in.Page, PerPage: in.PerPage}
	if in.Ordering != nil {
		ordering := v1.ListUsersOrdering(*in.Ordering)
		params.Ordering = &ordering
	}
	return &params, nil
}

// Call は IAM ユーザーの一覧を取得します。
func (in UserListInput) Call(ctx context.Context, api UserAPI, request *user.ListParams) (any, error) {
	return api.List(ctx, *request)
}

// UserCreateInput は Create の入力です。
type UserCreateInput struct {
	Name         *string `name:"name" help:"必須: ユーザー名。"`
	Code         *string `name:"code" help:"必須: ユーザーコード。"`
	Description  *string `name:"description" help:"必須: ユーザーの説明。空文字列も指定できます。"`
	Email        *string `name:"email" help:"任意: SSO プロファイル有効時に外部 IdP のログインで利用するメールアドレス。ユーザーの通知用メールアドレスは register-email で登録します。"`
	PasswordFile string  `name:"password-file" help:"必須: パスワードを記載したファイル。- の場合は標準入力から読み込みます。パスワードは英数字と ASCII 記号のみで、英字と数字を必ず含めます。組織のパスワードポリシーに従います。"`
	core.NoRequestJSON
}

// Request は、個別フラグから作成リクエストを組み立てます。パスワードはファイルまたは標準入力から読み込みます。
func (in UserCreateInput) Request() (*user.CreateParams, error) {
	if in.Name == nil || *in.Name == "" {
		return nil, fmt.Errorf("--name が必要です")
	}
	if in.Code == nil || *in.Code == "" {
		return nil, fmt.Errorf("--code が必要です")
	}
	if in.Description == nil {
		return nil, fmt.Errorf("--description が必要です（空文字列は --description '' と指定します）")
	}
	password, err := readPassword(in.PasswordFile)
	if err != nil {
		return nil, err
	}
	return &user.CreateParams{
		Name:        *in.Name,
		Password:    password,
		Code:        *in.Code,
		Description: *in.Description,
		Email:       in.Email,
	}, nil
}

// Call は IAM ユーザーを作成します。
func (in UserCreateInput) Call(ctx context.Context, api UserAPI, request *user.CreateParams) (any, error) {
	return api.Create(ctx, *request)
}

// UserUpdateInput は Update の入力です。
type UserUpdateInput struct {
	ID           int     `arg:"" help:"更新するユーザー ID。"`
	Name         *string `name:"name" help:"必須: ユーザー名。"`
	Description  *string `name:"description" help:"必須: ユーザーの説明。空文字列も指定できます。"`
	PasswordFile *string `name:"password-file" help:"任意: 変更後のパスワードを記載したファイル。- の場合は標準入力から読み込みます。未指定のときはパスワードを変更しません。"`
	core.NoRequestJSON
}

// Request は、個別フラグから更新リクエストを組み立てます。--password-file を指定したときだけパスワードを含めます。
func (in UserUpdateInput) Request() (*user.UpdateParams, error) {
	if in.Name == nil || *in.Name == "" {
		return nil, fmt.Errorf("--name が必要です")
	}
	if in.Description == nil {
		return nil, fmt.Errorf("--description が必要です（空文字列は --description '' と指定します）")
	}
	params := user.UpdateParams{Name: *in.Name, Description: *in.Description}
	if in.PasswordFile != nil {
		password, err := readPassword(*in.PasswordFile)
		if err != nil {
			return nil, err
		}
		params.Password = &password
	}
	return &params, nil
}

// Call は IAM ユーザーを更新します。
func (in UserUpdateInput) Call(ctx context.Context, api UserAPI, request *user.UpdateParams) (any, error) {
	return api.Update(ctx, in.ID, *request)
}

// GroupListInput は List の入力です。
type GroupListInput struct {
	Page     *int    `name:"page" help:"任意: 取得するページ番号（1 開始）。"`
	PerPage  *int    `name:"per-page" help:"任意: 1 ページあたりの取得件数。"`
	Ordering *string `name:"ordering" help:"任意: 並び順。name または -name を指定します。"`
	UserID   *int    `name:"user-id" help:"任意: 指定したユーザーが所属するグループに絞り込みます。"`
	core.NoRequestJSON
}

// Request は、個別フラグから一覧の検索条件を組み立てます。
func (in GroupListInput) Request() (*group.ListParams, error) {
	params := group.ListParams{Page: in.Page, PerPage: in.PerPage}
	if in.Ordering != nil {
		ordering := v1.ListGroupsOrdering(*in.Ordering)
		params.Ordering = &ordering
	}
	if in.UserID != nil {
		params.User = &v1.User{ID: *in.UserID}
	}
	return &params, nil
}

// Call は IAM グループの一覧を取得します。
func (in GroupListInput) Call(ctx context.Context, api GroupAPI, request *group.ListParams) (any, error) {
	return api.List(ctx, *request)
}

// userAPI は SDK の UserAPI をラップし、一覧出力を items 配列にします。
// SDK は items とともにページング情報（count、next、previous）を返しますが、
// skr は他のドメインと同様に一覧出力を単純な JSON 配列に保ちます。
type userAPI struct{ user.UserAPI }

func (a userAPI) List(ctx context.Context, params user.ListParams) ([]v1.User, error) {
	result, err := a.UserAPI.List(ctx, params)
	if err != nil {
		return nil, err
	}
	return result.Items, nil
}

// groupAPI は SDK の GroupAPI をラップし、一覧出力を items 配列にします。
type groupAPI struct{ group.GroupAPI }

func (a groupAPI) List(ctx context.Context, params group.ListParams) ([]v1.Group, error) {
	result, err := a.GroupAPI.List(ctx, params)
	if err != nil {
		return nil, err
	}
	return result.Items, nil
}

func NewUserAPI(trace bool) (UserAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return userAPI{user.NewUserOp(client)}, nil
}

func NewGroupAPI(trace bool) (GroupAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return groupAPI{group.NewGroupOp(client)}, nil
}

func NewPolicyAPI(trace bool) (PolicyAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewIAMPolicyOp(client), nil
}

func NewAuthAPI(trace bool) (AuthAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewAuthOp(client), nil
}

func NewFolderAPI(trace bool) (FolderAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewFolderOp(client), nil
}

func NewIAMRoleAPI(trace bool) (IAMRoleAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewIAMRoleOp(client), nil
}

func NewIDPolicyAPI(trace bool) (IDPolicyAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewIDPolicyOp(client), nil
}

func NewIDRoleAPI(trace bool) (IDRoleAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewIDRoleOp(client), nil
}

func NewOrganizationAPI(trace bool) (OrganizationAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewOrganizationOp(client), nil
}

func NewProjectAPI(trace bool) (ProjectAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewProjectOp(client), nil
}

func NewProjectAPIKeyAPI(trace bool) (ProjectAPIKeyAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewProjectAPIKeyOp(client), nil
}

func NewSCIMAPI(trace bool) (ScimAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewScimOp(client), nil
}

func NewServicePolicyAPI(trace bool) (ServicePolicyAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewServicePolicyOp(client), nil
}

func NewServicePrincipalAPI(trace bool) (ServicePrincipalAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewServicePrincipalOp(client), nil
}

func NewSSOAPI(trace bool) (SSOAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewSSOOp(client), nil
}

func NewUser2FAAPI(trace bool, userID int) (User2FAAPI, error) {
	client, err := newIAMClient(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewUser2FAOp(client, &v1.User{ID: userID}), nil
}

func newIAMClient(trace bool) (*v1.Client, error) {
	client, err := clientconfig.New(trace)
	if err != nil {
		return nil, err
	}
	return iam.NewClient(client)
}

// ServicePrincipalIssueTokenInput は IssueToken の入力です。
type ServicePrincipalIssueTokenInput struct {
	AssertionFile string `name:"assertion-file" required:"" help:"必須: アサーションを記載したファイル。- の場合は標準入力から読み込みます。"`
	core.NoRequestJSON
}

// Request は、アサーションファイルを読み込みます。
func (in ServicePrincipalIssueTokenInput) Request() (string, error) {
	return readAssertion(in.AssertionFile)
}

// Call はアクセストークンを発行します。
func (in ServicePrincipalIssueTokenInput) Call(ctx context.Context, api ServicePrincipalAPI, assertion string) (any, error) {
	return api.IssueToken(ctx, assertion)
}

// ServicePrincipalUploadKeyInput は UploadKey の入力です。
type ServicePrincipalUploadKeyInput struct {
	ID            int    `arg:"" name:"id" help:"公開鍵を登録するサービスプリンシパル ID。"`
	PublicKeyFile string `name:"public-key-file" required:"" help:"必須: 公開鍵ファイル。- の場合は標準入力から読み込みます。"`
	core.NoRequestJSON
}

// Request は、公開鍵ファイルを読み込みます。
func (in ServicePrincipalUploadKeyInput) Request() (v1.ServiceprincipalKeyPublicKey, error) {
	publicKey, err := readTextInput(in.PublicKeyFile, "--public-key-file", "public key")
	if err != nil {
		return "", err
	}
	return v1.ServiceprincipalKeyPublicKey(publicKey), nil
}

// Call は公開鍵を登録します。
func (in ServicePrincipalUploadKeyInput) Call(ctx context.Context, api ServicePrincipalAPI, publicKey v1.ServiceprincipalKeyPublicKey) (any, error) {
	return api.UploadKey(ctx, in.ID, publicKey)
}

func readAssertion(path string) (string, error) {
	return readTextInput(path, "--assertion-file", "assertion")
}

func readTextInput(path, flag, subject string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%s が必要です（標準入力を使う場合は - を指定します）", flag)
	}
	var data []byte
	if path == "-" {
		var err error
		data, err = io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read %s from standard input: %w", subject, err)
		}
	} else {
		var err error
		//nolint:gosec // パスはユーザーが明示的に指定したものです。
		data, err = os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s file: %w", subject, err)
		}
	}
	value := strings.TrimSpace(string(data))
	if value == "" {
		return "", fmt.Errorf("%s is empty", subject)
	}
	return value, nil
}

// decodeStrictRequest は未知のフィールドと末尾の余分なデータを拒否して JSON をデコードします。
// json タグを持たない SDK params 型への明示変換で使います (ADR 0085)。
func decodeStrictRequest(data []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode request JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode request JSON: unexpected data after JSON object")
	}
	return nil
}

// DecodeRequest は --request の JSON をデコードし、@path.json 形式もサポートします。
func DecodeRequest(input string, destination any) error {
	var data []byte
	if strings.HasPrefix(input, "@") {
		var err error
		data, err = os.ReadFile(strings.TrimPrefix(input, "@"))
		if err != nil {
			return fmt.Errorf("read request file: %w", err)
		}
	} else {
		data = []byte(input)
	}
	switch request := destination.(type) {
	case *folder.CreateParams:
		// folder.CreateParams は json タグを持たないため、API の wire 名タグ付き中間構造体で
		// 明示変換します。未知のフィールドは拒否し、SDK が params 型にフィールドを追加した
		// ときの追従漏れをエラーとして顕在化させます (ADR 0085)。
		var apiRequest struct {
			Name        string  `json:"name"`
			Description *string `json:"description"`
			ParentID    *int    `json:"parent_id"`
		}
		if err := decodeStrictRequest(data, &apiRequest); err != nil {
			return err
		}
		*request = folder.CreateParams{
			Name:        apiRequest.Name,
			Description: apiRequest.Description,
			ParentID:    apiRequest.ParentID,
		}
		return nil
	case *project.CreateParams:
		// project.CreateParams も folder.CreateParams と同じ理由で明示変換します (ADR 0085)。
		var apiRequest struct {
			Code           string `json:"code"`
			Name           string `json:"name"`
			Description    string `json:"description"`
			ParentFolderID *int   `json:"parent_folder_id"`
		}
		if err := decodeStrictRequest(data, &apiRequest); err != nil {
			return err
		}
		*request = project.CreateParams{
			Code:           apiRequest.Code,
			Name:           apiRequest.Name,
			Description:    apiRequest.Description,
			ParentFolderID: apiRequest.ParentFolderID,
		}
		return nil
	case *organization.GetServicePolicyParams:
		var apiRequest struct {
			IsActive *bool                                 `json:"is_active"`
			IsDryRun *bool                                 `json:"is_dry_run"`
			Name     *string                               `json:"name"`
			Code     *string                               `json:"code"`
			Type     *v1.ReadOrganizationServicePolicyType `json:"type"`
		}
		if err := json.Unmarshal(data, &apiRequest); err != nil {
			return fmt.Errorf("decode request JSON: %w", err)
		}
		*request = organization.GetServicePolicyParams{
			IsActive: apiRequest.IsActive,
			IsDryRun: apiRequest.IsDryRun,
			Name:     apiRequest.Name,
			Code:     apiRequest.Code,
			Type:     apiRequest.Type,
		}
		return nil
	case *projectapikey.CreateParams:
		var apiRequest struct {
			ProjectID        int      `json:"project_id"`
			Name             string   `json:"name"`
			Description      string   `json:"description"`
			ServerResourceID *string  `json:"server_resource_id"`
			IamRoles         []string `json:"iam_roles"`
			Zone             *string  `json:"zone_id"`
		}
		if err := json.Unmarshal(data, &apiRequest); err != nil {
			return fmt.Errorf("decode request JSON: %w", err)
		}
		*request = projectapikey.CreateParams{
			ProjectID:        apiRequest.ProjectID,
			Name:             apiRequest.Name,
			Description:      apiRequest.Description,
			ServerResourceID: apiRequest.ServerResourceID,
			IamRoles:         apiRequest.IamRoles,
			Zone:             apiRequest.Zone,
		}
		return nil
	case *projectapikey.UpdateParams:
		var apiRequest struct {
			Name             string   `json:"name"`
			Description      string   `json:"description"`
			ServerResourceID *string  `json:"server_resource_id"`
			IamRoles         []string `json:"iam_roles"`
			Zone             *string  `json:"zone_id"`
		}
		if err := json.Unmarshal(data, &apiRequest); err != nil {
			return fmt.Errorf("decode request JSON: %w", err)
		}
		*request = projectapikey.UpdateParams{
			Name:             apiRequest.Name,
			Description:      apiRequest.Description,
			ServerResourceID: apiRequest.ServerResourceID,
			IamRoles:         apiRequest.IamRoles,
			Zone:             apiRequest.Zone,
		}
		return nil
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return fmt.Errorf("decode request JSON: %w", err)
	}
	return nil
}

// readPassword はファイルまたは標準入力からパスワードを読み込みます。
func readPassword(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("--password-file が必要です（標準入力を使う場合は - を指定します）")
	}
	var data []byte
	if path == "-" {
		var err error
		data, err = io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read password from standard input: %w", err)
		}
	} else {
		var err error
		//nolint:gosec // パスは --password-file 経由でユーザーが明示的に指定したものです。
		data, err = os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read password file: %w", err)
		}
	}
	password := strings.TrimSpace(string(data))
	if password == "" {
		return "", fmt.Errorf("password is empty")
	}
	return password, nil
}
