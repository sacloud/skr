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

package containerregistryapi

import (
	"context"
	"fmt"
	"os"
	"regexp"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	sdk "github.com/sacloud/sacloud-sdk-go/service/iaas/containerregistry"
	"github.com/sacloud/skr/internal/core"
)

// API は Container Registry の操作を公開するサービスのインターフェースです。
type API interface {
	Find(context.Context, *sdk.FindRequest) ([]*iaas.ContainerRegistry, error)
	Read(context.Context, *sdk.ReadRequest) (*iaas.ContainerRegistry, error)
	Create(context.Context, *sdk.CreateRequest) (*iaas.ContainerRegistry, error)
	Update(context.Context, *sdk.UpdateRequest) (*iaas.ContainerRegistry, error)
	Delete(context.Context, *sdk.DeleteRequest) error
	ListUsers(context.Context, types.ID) ([]User, error)
	AddUser(context.Context, types.ID, *iaas.ContainerRegistryUserCreateRequest) error
	UpdateUser(context.Context, types.ID, string, *iaas.ContainerRegistryUserUpdateRequest) error
	DeleteUser(context.Context, types.ID, string) error
}

// APIFactory は API クライアントを構築する関数です。
type APIFactory func() (API, error)

// Commands は container-registry-api のコマンドです。各コマンドは、入力の型を
// core.Command に渡して定義します。入力の型が、リクエストの組み立てと API の呼び出しを実装します。
type Commands struct {
	Registry RegistryCommands `cmd:"" help:"コンテナレジストリと、その認証に使うユーザーを管理します。"`
}

// RegistryCommands はコンテナレジストリのコマンド群です。
type RegistryCommands struct {
	List   core.Command[API, *sdk.FindRequest, RegistryListInput]     `cmd:"" help:"コンテナレジストリを検索します。検索条件は --request の JSON で指定します。例: skr container-registry-api registry list --request '{\"Names\":[\"example-registry\"]}'"`
	Create core.Command[API, *sdk.CreateRequest, RegistryCreateInput] `cmd:"" help:"コンテナレジストリを作成します。--name と --request のどちらかで指定します。例: skr container-registry-api registry create --name example-registry"`
	Read   core.Command[API, *sdk.ReadRequest, RegistryReadInput]     `cmd:"" help:"ID を指定してコンテナレジストリを読み取ります。例: skr container-registry-api registry read 123456789012"`
	Update core.Command[API, *sdk.UpdateRequest, RegistryUpdateInput] `cmd:"" help:"コンテナレジストリの説明、タグ、アイコン、独自ドメインを更新します。指定したフィールドだけを更新し、省略したフィールドは変更しません。例: skr container-registry-api registry update 123456789012 --request @registry-update.json"`
	Delete core.Command[API, *sdk.DeleteRequest, RegistryDeleteInput] `cmd:"" help:"ID を指定してコンテナレジストリを削除します。"`
	User   UserCommands                                               `cmd:"" help:"コンテナレジストリの認証ユーザーを管理します。"`
}

// UserCommands はコンテナレジストリの認証ユーザーのコマンド群です。
type UserCommands struct {
	List   core.Command[API, core.NoRequest, UserListInput]                             `cmd:"" help:"コンテナレジストリのユーザーを一覧表示します。"`
	Add    core.Command[API, *iaas.ContainerRegistryUserCreateRequest, UserAddInput]    `cmd:"" help:"認証ユーザーを追加します。パスワードは保護されたファイルまたは標準入力から読み込みます。"`
	Update core.Command[API, *iaas.ContainerRegistryUserUpdateRequest, UserUpdateInput] `cmd:"" help:"認証ユーザーのパスワードまたは権限を更新します。"`
	Delete core.Command[API, core.NoRequest, UserDeleteInput]                           `cmd:"" help:"認証ユーザーを削除します。"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory APIFactory) Commands {
	var commands Commands
	core.Bind(&commands.Registry.List, runtime, factory)
	core.Bind(&commands.Registry.Create, runtime, factory)
	core.Bind(&commands.Registry.Read, runtime, factory)
	core.Bind(&commands.Registry.Update, runtime, factory)
	core.Bind(&commands.Registry.Delete, runtime, factory)
	core.Bind(&commands.Registry.User.List, runtime, factory)
	core.Bind(&commands.Registry.User.Add, runtime, factory)
	core.Bind(&commands.Registry.User.Update, runtime, factory)
	core.Bind(&commands.Registry.User.Delete, runtime, factory)
	return commands
}

// User は認証ユーザーの一覧に表示する項目です。パスワードは含みません。
type User struct {
	UserName   string                             `json:"UserName"`
	Permission types.EContainerRegistryPermission `json:"Permission"`
}

// RegistryListInput はコンテナレジストリを検索します。
type RegistryListInput struct {
	core.PlainRequestFlag `set:"request_help=省略できます。検索条件の JSON で、Names、Tags、Sort、Count、From を指定できます。例: --request='{\"Names\":[\"example-registry\"]}'"`
}

// Request は検索条件を組み立てます。
func (in RegistryListInput) Request() (*sdk.FindRequest, error) {
	request := &sdk.FindRequest{}
	if _, err := in.DecodeRequest(request, false); err != nil {
		return nil, err
	}
	return request, nil
}

// Call はコンテナレジストリを検索します。
func (RegistryListInput) Call(ctx context.Context, api API, request *sdk.FindRequest) (any, error) {
	return api.Find(ctx, request)
}

// registryCreateJSON は --request で受け付ける作成リクエストの項目です。
// SDK の CreateRequest の全項目ではなく、利用者に公開する項目だけを持ちます。
type registryCreateJSON struct {
	Name          string     `json:"Name"`
	Description   string     `json:"Description"`
	Tags          types.Tags `json:"Tags"`
	IconID        types.ID   `json:"IconID"`
	VirtualDomain string     `json:"VirtualDomain"`
}

// RegistryCreateInput はコンテナレジストリを作成します。
type RegistryCreateInput struct {
	core.PlainRequestFlag `set:"request_help=Name は必須で、レジストリ接続名にも使われます。Description、Tags、IconID、VirtualDomain を指定できます。Tags は JSON 専用です。Users、パスワード、廃止された公開設定は指定できません。例: --request @registry.json"`
	Name                  *string   `name:"name" help:"フラグ入力では必須: コンテナレジストリの名前であり、レジストリ接続名にも使われます。小文字英字から始まり英数字で終わる小文字英数字・ハイフンの名前です。他ユーザーと重複できず、作成後は変更できません。"`
	Description           *string   `name:"description" help:"任意: 説明。最大512文字です。"`
	IconID                *types.ID `name:"icon-id" help:"任意: アイコン ID。"`
	VirtualDomain         *string   `name:"virtual-domain" help:"任意: 独自ドメイン。対応する CNAME を設定してください。"`
}

// Request は作成リクエストを組み立てます。
// --request と個別フラグは同時に指定できず、どちらかで Name を指定します。
func (in RegistryCreateInput) Request() (*sdk.CreateRequest, error) {
	var input registryCreateJSON
	flagsSet := in.Name != nil || in.Description != nil || in.IconID != nil || in.VirtualDomain != nil
	decoded, err := in.DecodeRequest(&input, flagsSet)
	if err != nil {
		return nil, err
	}
	if !decoded {
		if in.Name == nil {
			return nil, fmt.Errorf("--name または --request が必要です")
		}
		input.Name = *in.Name
		if in.Description != nil {
			input.Description = *in.Description
		}
		if in.IconID != nil {
			input.IconID = *in.IconID
		}
		if in.VirtualDomain != nil {
			input.VirtualDomain = *in.VirtualDomain
		}
	}
	if err := validateRegistryName(input.Name); err != nil {
		return nil, err
	}
	return &sdk.CreateRequest{
		Name:           input.Name,
		Description:    input.Description,
		Tags:           input.Tags,
		IconID:         input.IconID,
		VirtualDomain:  input.VirtualDomain,
		SubDomainLabel: input.Name,
	}, nil
}

// Call はコンテナレジストリを作成します。
func (RegistryCreateInput) Call(ctx context.Context, api API, request *sdk.CreateRequest) (any, error) {
	return api.Create(ctx, request)
}

// registryUpdateJSON は --request で受け付ける更新リクエストの項目です。
// nil の項目は変更しません。
type registryUpdateJSON struct {
	Description   *string     `json:"Description"`
	Tags          *types.Tags `json:"Tags"`
	IconID        *types.ID   `json:"IconID"`
	VirtualDomain *string     `json:"VirtualDomain"`
}

// RegistryReadInput は ID を指定してコンテナレジストリを読み取ります。
type RegistryReadInput struct {
	core.NoRequestJSON
	ID types.ID `arg:"" name:"id" help:"読み取るコンテナレジストリ ID。"`
}

// Request は読み取り対象を組み立てます。
func (in RegistryReadInput) Request() (*sdk.ReadRequest, error) {
	return &sdk.ReadRequest{ID: in.ID}, nil
}

// Call はコンテナレジストリを読み取ります。
func (RegistryReadInput) Call(ctx context.Context, api API, request *sdk.ReadRequest) (any, error) {
	return api.Read(ctx, request)
}

// RegistryUpdateInput は ID を指定してコンテナレジストリを更新します。
type RegistryUpdateInput struct {
	core.PlainRequestFlag `set:"request_help=必須です。Description、Tags、IconID、VirtualDomain を指定できます。指定したフィールドだけを更新し、省略したフィールドは変更しません。Name は作成後に変更できません。独自ドメインを使う場合は対応する CNAME も設定します。例: --request @registry-update.json"`
	ID                    types.ID `arg:"" name:"id" help:"更新するコンテナレジストリ ID。"`
}

// Request は更新リクエストを組み立てます。--request は必須です。
func (in RegistryUpdateInput) Request() (*sdk.UpdateRequest, error) {
	var input registryUpdateJSON
	decoded, err := in.DecodeRequest(&input, false)
	if err != nil {
		return nil, err
	}
	if !decoded {
		return nil, fmt.Errorf("--request が必要です")
	}
	return &sdk.UpdateRequest{
		ID:            in.ID,
		Description:   input.Description,
		Tags:          input.Tags,
		IconID:        input.IconID,
		VirtualDomain: input.VirtualDomain,
	}, nil
}

// Call はコンテナレジストリを更新します。
func (RegistryUpdateInput) Call(ctx context.Context, api API, request *sdk.UpdateRequest) (any, error) {
	return api.Update(ctx, request)
}

// RegistryDeleteInput は ID を指定してコンテナレジストリを削除します。
type RegistryDeleteInput struct {
	core.NoRequestJSON
	ID types.ID `arg:"" name:"id" help:"削除するコンテナレジストリ ID。"`
}

// Request は削除対象を組み立てます。
func (in RegistryDeleteInput) Request() (*sdk.DeleteRequest, error) {
	return &sdk.DeleteRequest{ID: in.ID}, nil
}

// Call はコンテナレジストリを削除します。結果は出力しません。
func (RegistryDeleteInput) Call(ctx context.Context, api API, request *sdk.DeleteRequest) (any, error) {
	return nil, api.Delete(ctx, request)
}

// UserListInput はコンテナレジストリの認証ユーザーを一覧表示します。
type UserListInput struct {
	core.NoRequestJSON
	RegistryID types.ID `arg:"" name:"registry-id" help:"ユーザーを一覧表示するコンテナレジストリ ID。"`
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (UserListInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call はユーザーを一覧表示します。
func (in UserListInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return api.ListUsers(ctx, in.RegistryID)
}

// UserAddInput は認証ユーザーを追加します。パスワードはファイルまたは標準入力から読み込みます。
type UserAddInput struct {
	core.NoRequestJSON
	RegistryID   types.ID `arg:"" name:"registry-id" help:"ユーザーを追加するコンテナレジストリ ID。"`
	UserName     string   `name:"user-name" required:"" help:"必須: 1〜63文字。英数字と - + . @ _ を指定できます。"`
	PasswordFile string   `name:"password-file" required:"" help:"必須: 1〜63文字のパスワードが入った保護されたファイル。- を指定すると標準入力から読み込みます。秘密情報を引数に直接指定しないでください。"`
	Permission   string   `name:"permission" required:"" help:"必須: all、readwrite、readonly のいずれか。"`
}

// Request は入力を検証し、パスワードを読み込んで API リクエストを組み立てます。
func (in UserAddInput) Request() (*iaas.ContainerRegistryUserCreateRequest, error) {
	if err := validateUserName(in.UserName); err != nil {
		return nil, err
	}
	permission, err := parsePermission(in.Permission)
	if err != nil {
		return nil, err
	}
	data, err := passwordFile.Read(in.PasswordFile, os.Stdin)
	if err != nil {
		return nil, err
	}
	password := string(data)
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	return &iaas.ContainerRegistryUserCreateRequest{
		UserName:   in.UserName,
		Password:   password,
		Permission: permission,
	}, nil
}

// Call はユーザーを追加します。結果は出力しません。
func (in UserAddInput) Call(ctx context.Context, api API, request *iaas.ContainerRegistryUserCreateRequest) (any, error) {
	return nil, api.AddUser(ctx, in.RegistryID, request)
}

// UserUpdateInput は認証ユーザーのパスワードまたは権限を更新します。
type UserUpdateInput struct {
	core.NoRequestJSON
	RegistryID   types.ID `arg:"" name:"registry-id" help:"ユーザーを更新するコンテナレジストリ ID。"`
	UserName     string   `arg:"" name:"user-name" help:"更新するユーザー名。"`
	PasswordFile *string  `name:"password-file" help:"任意: 新しい1〜63文字のパスワードが入った保護されたファイル。- を指定すると標準入力から読み込みます。秘密情報を引数に直接指定しないでください。"`
	Permission   *string  `name:"permission" help:"任意: 変更後の権限 all、readwrite、readonly。"`
}

// Request は入力を検証し、パスワードを読み込んで API リクエストを組み立てます。
// 権限を指定しない場合の現在の権限は Call で読み取ります。
func (in UserUpdateInput) Request() (*iaas.ContainerRegistryUserUpdateRequest, error) {
	if err := validateUserName(in.UserName); err != nil {
		return nil, err
	}
	if in.PasswordFile == nil && in.Permission == nil {
		return nil, fmt.Errorf("--password-file または --permission が必要です")
	}
	request := &iaas.ContainerRegistryUserUpdateRequest{}
	if in.PasswordFile != nil {
		data, err := passwordFile.Read(*in.PasswordFile, os.Stdin)
		if err != nil {
			return nil, err
		}
		password := string(data)
		if err := validatePassword(password); err != nil {
			return nil, err
		}
		request.Password = password
	}
	if in.Permission != nil {
		permission, err := parsePermission(*in.Permission)
		if err != nil {
			return nil, err
		}
		request.Permission = permission
	}
	return request, nil
}

// Call はユーザーを更新します。権限を指定しない場合は、現在の権限を読み取って保持します。
func (in UserUpdateInput) Call(ctx context.Context, api API, request *iaas.ContainerRegistryUserUpdateRequest) (any, error) {
	if in.Permission == nil {
		permission, err := currentPermission(ctx, api, in.RegistryID, in.UserName)
		if err != nil {
			return nil, err
		}
		request.Permission = permission
	}
	return nil, api.UpdateUser(ctx, in.RegistryID, in.UserName, request)
}

// currentPermission は対象ユーザーの現在の権限を返します。
// ユーザーが見つからない場合と重複する場合はエラーにします。
func currentPermission(ctx context.Context, api API, registryID types.ID, userName string) (types.EContainerRegistryPermission, error) {
	users, err := api.ListUsers(ctx, registryID)
	if err != nil {
		return "", err
	}
	var matched []User
	for _, user := range users {
		if user.UserName == userName {
			matched = append(matched, user)
		}
	}
	switch len(matched) {
	case 0:
		return "", fmt.Errorf("対象ユーザーが見つかりません")
	case 1:
		return parsePermission(string(matched[0].Permission))
	default:
		return "", fmt.Errorf("対象ユーザーが重複しています")
	}
}

// UserDeleteInput は認証ユーザーを削除します。
type UserDeleteInput struct {
	core.NoRequestJSON
	RegistryID types.ID `arg:"" name:"registry-id" help:"ユーザーを削除するコンテナレジストリ ID。"`
	UserName   string   `arg:"" name:"user-name" help:"削除するユーザー名。"`
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (in UserDeleteInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, validateUserName(in.UserName)
}

// Call はユーザーを削除します。結果は出力しません。
func (in UserDeleteInput) Call(ctx context.Context, api API, _ core.NoRequest) (any, error) {
	return nil, api.DeleteUser(ctx, in.RegistryID, in.UserName)
}

var (
	registryNamePattern = regexp.MustCompile(`^[a-z](?:[a-z0-9-]*[a-z0-9])?$`)
	userNamePattern     = regexp.MustCompile(`^[A-Za-z0-9.+@_-]{1,63}$`)
	passwordPattern     = regexp.MustCompile(`^[A-Za-z0-9.@_*-]{1,63}$`)
)

func validateUserName(name string) error {
	if !userNamePattern.MatchString(name) {
		return fmt.Errorf("ユーザー名は1〜63文字で、英数字と - + . @ _ のみ指定できます")
	}
	return nil
}

func validateRegistryName(name string) error {
	if !registryNamePattern.MatchString(name) {
		return fmt.Errorf("レジストリ名は小文字英字で始まり、小文字英数字またはハイフンで構成し、英数字で終わる形式にしてください")
	}
	return nil
}

func validatePassword(password string) error {
	if !passwordPattern.MatchString(password) {
		return fmt.Errorf("パスワードファイルには1〜63文字の英数字または - . @ _ * のみ指定できます")
	}
	return nil
}

func parsePermission(value string) (types.EContainerRegistryPermission, error) {
	switch permission := types.EContainerRegistryPermission(value); permission {
	case types.ContainerRegistryPermissions.All, types.ContainerRegistryPermissions.ReadWrite, types.ContainerRegistryPermissions.ReadOnly:
		return permission, nil
	default:
		return "", fmt.Errorf("権限は all、readwrite、readonly のいずれかを指定してください")
	}
}
