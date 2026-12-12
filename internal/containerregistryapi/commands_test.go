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
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	sdk "github.com/sacloud/sacloud-sdk-go/service/iaas/containerregistry"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// fakeAPI は API の呼び出しを記録する fake です。
type fakeAPI struct {
	users           []User
	updatedUserName string
	updateUser      *iaas.ContainerRegistryUserUpdateRequest
	addUser         *iaas.ContainerRegistryUserCreateRequest
	deletedUser     string
	deleted         bool
}

func (f *fakeAPI) Find(context.Context, *sdk.FindRequest) ([]*iaas.ContainerRegistry, error) {
	return []*iaas.ContainerRegistry{{ID: 1, Name: "example"}}, nil
}

func (f *fakeAPI) Read(_ context.Context, request *sdk.ReadRequest) (*iaas.ContainerRegistry, error) {
	return &iaas.ContainerRegistry{ID: request.ID}, nil
}

func (f *fakeAPI) Create(_ context.Context, request *sdk.CreateRequest) (*iaas.ContainerRegistry, error) {
	return &iaas.ContainerRegistry{ID: 1, Name: request.Name}, nil
}

func (f *fakeAPI) Update(_ context.Context, request *sdk.UpdateRequest) (*iaas.ContainerRegistry, error) {
	return &iaas.ContainerRegistry{ID: request.ID}, nil
}

func (f *fakeAPI) Delete(context.Context, *sdk.DeleteRequest) error {
	f.deleted = true
	return nil
}

func (f *fakeAPI) ListUsers(context.Context, types.ID) ([]User, error) {
	return f.users, nil
}

func (f *fakeAPI) AddUser(_ context.Context, _ types.ID, request *iaas.ContainerRegistryUserCreateRequest) error {
	f.addUser = request
	return nil
}

func (f *fakeAPI) UpdateUser(_ context.Context, _ types.ID, userName string, request *iaas.ContainerRegistryUserUpdateRequest) error {
	f.updatedUserName = userName
	f.updateUser = request
	return nil
}

func (f *fakeAPI) DeleteUser(_ context.Context, _ types.ID, userName string) error {
	f.deletedUser = userName
	return nil
}

// 入力の型はフラグの値を持つだけの構造体なので、kong を使わずに値を設定して確認します。

func requestFlag(json string) core.PlainRequestFlag {
	return core.PlainRequestFlag{Request: &json}
}

func writeSecretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestRegistryListRequest(t *testing.T) {
	request, err := RegistryListInput{}.Request()
	require.NoError(t, err)
	require.Empty(t, request.Names)

	request, err = RegistryListInput{PlainRequestFlag: requestFlag(`{"Names":["example"]}`)}.Request()
	require.NoError(t, err)
	require.Equal(t, []string{"example"}, request.Names)
}

func TestRegistryCreateRequestFromFlagsMatchesJSON(t *testing.T) {
	fromFlags, err := RegistryCreateInput{
		Name:          new("example-registry"),
		Description:   new("test"),
		IconID:        new(types.ID(5)),
		VirtualDomain: new("registry.example.test"),
	}.Request()
	require.NoError(t, err)
	fromJSON, err := RegistryCreateInput{
		PlainRequestFlag: requestFlag(`{"Name":"example-registry","Description":"test","IconID":5,"VirtualDomain":"registry.example.test"}`),
	}.Request()
	require.NoError(t, err)
	require.Equal(t, fromJSON, fromFlags)
	// 作成時のレジストリ接続名は Name と同じ値になります
	require.Equal(t, "example-registry", fromFlags.SubDomainLabel)
}

func TestRegistryCreateRequestKeepsExplicitZeroValues(t *testing.T) {
	fromFlags, err := RegistryCreateInput{
		Name:          new("example-registry"),
		Description:   new(""),
		VirtualDomain: new(""),
	}.Request()
	require.NoError(t, err)
	fromJSON, err := RegistryCreateInput{
		PlainRequestFlag: requestFlag(`{"Name":"example-registry","Description":"","VirtualDomain":""}`),
	}.Request()
	require.NoError(t, err)
	require.Equal(t, fromJSON, fromFlags)
}

func TestRegistryCreateRequestValidation(t *testing.T) {
	_, err := RegistryCreateInput{}.Request()
	require.ErrorContains(t, err, "--name または --request が必要です")

	_, err = RegistryCreateInput{PlainRequestFlag: requestFlag(`{}`)}.Request()
	require.ErrorContains(t, err, "レジストリ名は")

	_, err = RegistryCreateInput{Name: new("Invalid_Name")}.Request()
	require.ErrorContains(t, err, "レジストリ名は")

	_, err = RegistryCreateInput{PlainRequestFlag: requestFlag(`{"Name":"registry"}`), Name: new("registry")}.Request()
	require.ErrorContains(t, err, "併用できません")

	// API リクエストにない Users は受け付けず、入力された値も表示しません
	_, err = RegistryCreateInput{PlainRequestFlag: requestFlag(`{"Name":"registry","Users":[{"Password":"secret"}]}`)}.Request()
	require.ErrorContains(t, err, "Users")
	require.NotContains(t, err.Error(), "secret")
}

func TestRegistryUpdateRequest(t *testing.T) {
	_, err := RegistryUpdateInput{ID: 123}.Request()
	require.ErrorContains(t, err, "--request が必要です")

	request, err := RegistryUpdateInput{ID: 123, PlainRequestFlag: requestFlag(`{"Description":"updated"}`)}.Request()
	require.NoError(t, err)
	require.EqualValues(t, 123, request.ID)
	require.NotNil(t, request.Description)
	require.Equal(t, "updated", *request.Description)
	// 省略した項目は nil のままにし、変更しません
	require.Nil(t, request.Tags)
	require.Nil(t, request.IconID)
	require.Nil(t, request.VirtualDomain)

	// 作成後に変更できない Name は更新の JSON で受け付けません
	_, err = RegistryUpdateInput{ID: 123, PlainRequestFlag: requestFlag(`{"Name":"other"}`)}.Request()
	require.ErrorContains(t, err, "Name")
}

func TestRegistryCallsAPI(t *testing.T) {
	ctx := context.Background()
	api := &fakeAPI{}

	created, err := RegistryCreateInput{}.Call(ctx, api, &sdk.CreateRequest{Name: "example-registry"})
	require.NoError(t, err)
	require.Equal(t, "example-registry", created.(*iaas.ContainerRegistry).Name)

	read, err := RegistryReadInput{ID: 123}.Call(ctx, api, &sdk.ReadRequest{ID: 123})
	require.NoError(t, err)
	require.EqualValues(t, 123, read.(*iaas.ContainerRegistry).ID)

	output, err := RegistryDeleteInput{ID: 123}.Call(ctx, api, &sdk.DeleteRequest{ID: 123})
	require.NoError(t, err)
	require.Nil(t, output)
	require.True(t, api.deleted)
}

func TestUserListCallReturnsUsersWithoutPassword(t *testing.T) {
	api := &fakeAPI{users: []User{{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadWrite}}}
	output, err := UserListInput{RegistryID: 123}.Call(context.Background(), api, core.NoRequest{})
	require.NoError(t, err)
	require.Equal(t, []User{{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadWrite}}, output)
}

func TestUserAddRequest(t *testing.T) {
	passwordFile := writeSecretFile(t, "pass.word-123\n")

	request, err := UserAddInput{UserName: "builder", PasswordFile: passwordFile, Permission: "readwrite"}.Request()
	require.NoError(t, err)
	require.Equal(t, "pass.word-123", request.Password)
	require.Equal(t, "builder", request.UserName)
	require.Equal(t, types.ContainerRegistryPermissions.ReadWrite, request.Permission)

	_, err = UserAddInput{UserName: "bad name", PasswordFile: passwordFile, Permission: "readwrite"}.Request()
	require.ErrorContains(t, err, "ユーザー名は")

	_, err = UserAddInput{UserName: "builder", PasswordFile: passwordFile, Permission: "invalid"}.Request()
	require.ErrorContains(t, err, "権限は")

	_, err = UserAddInput{UserName: "builder", PasswordFile: filepath.Join(t.TempDir(), "missing"), Permission: "readwrite"}.Request()
	require.Error(t, err)

	// パスワードの値はエラーに含めません
	invalidPasswordFile := writeSecretFile(t, "bad password!")
	_, err = UserAddInput{UserName: "builder", PasswordFile: invalidPasswordFile, Permission: "readwrite"}.Request()
	require.ErrorContains(t, err, "パスワードファイルには")
	require.NotContains(t, err.Error(), "bad password")
}

func TestUserAddCallDoesNotOutput(t *testing.T) {
	api := &fakeAPI{}
	request := &iaas.ContainerRegistryUserCreateRequest{UserName: "builder", Password: "pass", Permission: types.ContainerRegistryPermissions.ReadOnly}

	output, err := UserAddInput{RegistryID: 123}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Nil(t, output)
	require.Equal(t, request, api.addUser)
}

func TestUserUpdateRequestRequiresPasswordOrPermission(t *testing.T) {
	_, err := UserUpdateInput{UserName: "builder"}.Request()
	require.ErrorContains(t, err, "--password-file または --permission が必要です")

	_, err = UserUpdateInput{UserName: "bad name", Permission: new("readonly")}.Request()
	require.ErrorContains(t, err, "ユーザー名は")
}

func TestUserUpdateCallPermissionOnly(t *testing.T) {
	api := &fakeAPI{users: []User{{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadWrite}}}
	input := UserUpdateInput{RegistryID: 123, UserName: "builder", Permission: new("readonly")}

	request, err := input.Request()
	require.NoError(t, err)
	_, err = input.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, "builder", api.updatedUserName)
	require.Equal(t, types.ContainerRegistryPermissions.ReadOnly, api.updateUser.Permission)
	require.Empty(t, api.updateUser.Password)
}

func TestUserUpdateCallPasswordOnlyKeepsCurrentPermission(t *testing.T) {
	api := &fakeAPI{users: []User{{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadWrite}}}
	input := UserUpdateInput{RegistryID: 123, UserName: "builder", PasswordFile: new(writeSecretFile(t, "pass.word-123\n"))}

	request, err := input.Request()
	require.NoError(t, err)
	_, err = input.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, types.ContainerRegistryPermissions.ReadWrite, api.updateUser.Permission)
	require.Equal(t, "pass.word-123", api.updateUser.Password)
}

func TestUserUpdateCallRejectsMissingOrAmbiguousUser(t *testing.T) {
	for _, test := range []struct {
		name    string
		users   []User
		wantErr string
	}{
		{name: "対象ユーザーがいない", users: nil, wantErr: "対象ユーザーが見つかりません"},
		{name: "同名のユーザーが重複する", users: []User{
			{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadOnly},
			{UserName: "builder", Permission: types.ContainerRegistryPermissions.ReadOnly},
		}, wantErr: "対象ユーザーが重複しています"},
		{name: "現在の権限が不正", users: []User{{UserName: "builder", Permission: ""}}, wantErr: "権限は"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &fakeAPI{users: test.users}
			input := UserUpdateInput{RegistryID: 123, UserName: "builder", PasswordFile: new(writeSecretFile(t, "password"))}
			request, err := input.Request()
			require.NoError(t, err)

			_, err = input.Call(context.Background(), api, request)
			require.ErrorContains(t, err, test.wantErr)
			// 権限を確認できない場合は更新 API を呼び出しません
			require.Nil(t, api.updateUser)
		})
	}
}

func TestUserDeleteRequestAndCall(t *testing.T) {
	_, err := UserDeleteInput{UserName: "bad name"}.Request()
	require.ErrorContains(t, err, "ユーザー名は")

	api := &fakeAPI{}
	input := UserDeleteInput{RegistryID: 123, UserName: "builder"}
	_, err = input.Request()
	require.NoError(t, err)
	output, err := input.Call(context.Background(), api, core.NoRequest{})
	require.NoError(t, err)
	require.Nil(t, output)
	require.Equal(t, "builder", api.deletedUser)
}
