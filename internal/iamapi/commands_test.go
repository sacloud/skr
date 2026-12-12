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
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/folder"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/organization"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/project"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/projectapikey"
	v1 "github.com/sacloud/sacloud-sdk-go/api/iam/apis/v1"
	"github.com/stretchr/testify/require"
)

func TestDecodeFolderCreateRequestUsesAPIFieldNames(t *testing.T) {
	var request folder.CreateParams
	require.NoError(t, DecodeRequest(`{"name":"team-folder","description":"test","parent_id":12345}`, &request))
	require.Equal(t, "team-folder", request.Name)
	require.NotNil(t, request.Description)
	require.Equal(t, "test", *request.Description)
	require.NotNil(t, request.ParentID)
	require.Equal(t, 12345, *request.ParentID)

	// 未知のフィールドは拒否します (ADR 0085)
	var unknown folder.CreateParams
	err := DecodeRequest(`{"name":"n","parent_id":1,"unknown_key":"x"}`, &unknown)
	require.Error(t, err)
	require.Contains(t, err.Error(), "decode request JSON")

	// 有効な JSON の後ろに余分なデータがあっても拒否します
	var trailing folder.CreateParams
	err = DecodeRequest(`{"name":"n"}{"extra":1}`, &trailing)
	require.Error(t, err)
	require.Contains(t, err.Error(), "decode request JSON")
}

func TestDecodeProjectCreateRequestUsesAPIFieldNames(t *testing.T) {
	var request project.CreateParams
	require.NoError(t, DecodeRequest(`{"code":"proj","name":"team-project","description":"test","parent_folder_id":54321}`, &request))
	require.Equal(t, "proj", request.Code)
	require.Equal(t, "team-project", request.Name)
	require.Equal(t, "test", request.Description)
	require.NotNil(t, request.ParentFolderID)
	require.Equal(t, 54321, *request.ParentFolderID)

	// snake_case 以外のキー (parentFolderID など) は拒否されます
	var unknown project.CreateParams
	err := DecodeRequest(`{"code":"proj","name":"n","parentFolderID":1}`, &unknown)
	require.Error(t, err)
	require.Contains(t, err.Error(), "decode request JSON")
}

func TestDecodeProjectAPIKeyRequestUsesAPIFieldNames(t *testing.T) {
	createJSON := `{"project_id":7,"name":"test-key","description":"test","server_resource_id":"srv-1","iam_roles":["resource-viewer"],"zone_id":"is1a"}`
	var create projectapikey.CreateParams
	if err := DecodeRequest(createJSON, &create); err != nil {
		t.Fatal(err)
	}
	if create.ProjectID != 7 || create.Name != "test-key" || len(create.IamRoles) != 1 || create.IamRoles[0] != "resource-viewer" {
		t.Fatalf("decoded create request = %#v", create)
	}
	if create.ServerResourceID == nil || *create.ServerResourceID != "srv-1" || create.Zone == nil || *create.Zone != "is1a" {
		t.Fatalf("decoded optional create fields = %#v", create)
	}

	updatePath := filepath.Join(t.TempDir(), "api-key-update.json")
	if err := os.WriteFile(updatePath, []byte(`{"name":"updated-key","description":"updated","iam_roles":["resource-editor"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var update projectapikey.UpdateParams
	if err := DecodeRequest("@"+updatePath, &update); err != nil {
		t.Fatal(err)
	}
	if update.Name != "updated-key" || len(update.IamRoles) != 1 || update.IamRoles[0] != "resource-editor" {
		t.Fatalf("decoded update request = %#v", update)
	}
}

func TestDecodeOrganizationServicePolicyRequestUsesAPIFieldNames(t *testing.T) {
	var request organization.GetServicePolicyParams
	if err := DecodeRequest(`{"is_active":false,"is_dry_run":true,"name":"service","code":"svc","type":"bool"}`, &request); err != nil {
		t.Fatal(err)
	}
	if request.IsActive == nil || *request.IsActive {
		t.Errorf("IsActive = %v, want explicit false", request.IsActive)
	}
	if request.IsDryRun == nil || !*request.IsDryRun {
		t.Errorf("IsDryRun = %v, want explicit true", request.IsDryRun)
	}
	if request.Name == nil || *request.Name != "service" {
		t.Errorf("Name = %v, want service", request.Name)
	}
	if request.Code == nil || *request.Code != "svc" {
		t.Errorf("Code = %v, want svc", request.Code)
	}
	if request.Type == nil || *request.Type != v1.ReadOrganizationServicePolicyType("bool") {
		t.Errorf("Type = %v, want bool", request.Type)
	}

	if err := DecodeRequest("{}", &request); err != nil {
		t.Fatal(err)
	}
	if request.IsActive != nil || request.IsDryRun != nil || request.Name != nil || request.Code != nil || request.Type != nil {
		t.Fatalf("empty request populated omitted filters: %#v", request)
	}
}

func TestDecodeRequestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memberships.json")
	if err := os.WriteFile(path, []byte("[1,2,3]"), 0o600); err != nil {
		t.Fatal(err)
	}
	var value []int
	if err := DecodeRequest("@"+path, &value); err != nil {
		t.Fatal(err)
	}
	if len(value) != 3 || value[0] != 1 || value[2] != 3 {
		t.Fatalf("decoded %#v, want [1 2 3]", value)
	}
	if err := DecodeRequest("@/missing/memberships.json", &value); err == nil {
		t.Error("DecodeRequest(@missing) succeeded, want an error")
	}
	if err := DecodeRequest("{invalid", &value); err == nil {
		t.Error("DecodeRequest(invalid JSON) succeeded, want an error")
	}
}

func TestReadTextInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assertion.txt")
	require.NoError(t, os.WriteFile(path, []byte("  assertion-value\n"), 0o600))
	value, err := readTextInput(path, "--assertion-file", "assertion")
	require.NoError(t, err)
	require.Equal(t, "assertion-value", value)

	_, err = readTextInput("", "--assertion-file", "assertion")
	require.ErrorContains(t, err, "--assertion-file が必要です")

	_, err = readTextInput(filepath.Join(t.TempDir(), "missing.txt"), "--assertion-file", "assertion")
	require.ErrorContains(t, err, "read assertion file")

	emptyPath := filepath.Join(t.TempDir(), "empty.txt")
	require.NoError(t, os.WriteFile(emptyPath, []byte(" \n"), 0o600))
	_, err = readTextInput(emptyPath, "--assertion-file", "assertion")
	require.EqualError(t, err, "assertion is empty")
}

func TestReadPasswordFromStdin(t *testing.T) {
	read, write, err := os.Pipe()
	require.NoError(t, err)
	_, err = write.WriteString("Password-Stdin-1234\n")
	require.NoError(t, err)
	require.NoError(t, write.Close())
	stdin := os.Stdin
	os.Stdin = read
	t.Cleanup(func() {
		os.Stdin = stdin
		require.NoError(t, read.Close())
	})

	password, err := readPassword("-")
	require.NoError(t, err)
	require.Equal(t, "Password-Stdin-1234", password)
}

func TestReadPasswordErrors(t *testing.T) {
	_, err := readPassword("")
	require.ErrorContains(t, err, "--password-file が必要です")

	_, err = readPassword(filepath.Join(t.TempDir(), "missing.txt"))
	require.ErrorContains(t, err, "read password file")

	blank := filepath.Join(t.TempDir(), "blank.txt")
	require.NoError(t, os.WriteFile(blank, []byte(" \n"), 0o600))
	_, err = readPassword(blank)
	require.EqualError(t, err, "password is empty")
}

func TestUserCreateInputRequest(t *testing.T) {
	passwordFile := filepath.Join(t.TempDir(), "password.txt")
	require.NoError(t, os.WriteFile(passwordFile, []byte(" Password-Test-1234\n"), 0o600))
	name, code, description := "mock-user", "mock-user-code", "test"

	request, err := UserCreateInput{Name: &name, Code: &code, Description: &description, PasswordFile: passwordFile}.Request()
	require.NoError(t, err)
	require.Equal(t, "mock-user", request.Name)
	require.Equal(t, "mock-user-code", request.Code)
	require.Equal(t, "test", request.Description)
	require.Equal(t, "Password-Test-1234", request.Password)
	require.Nil(t, request.Email)

	empty := ""
	for _, input := range []UserCreateInput{
		{Code: &code, Description: &description, PasswordFile: passwordFile},
		{Name: &name, Description: &description, PasswordFile: passwordFile},
		{Name: &name, Code: &empty, Description: &description, PasswordFile: passwordFile},
		{Name: &name, Code: &code, PasswordFile: passwordFile},
		{Name: &name, Code: &code, Description: &description},
		{Name: &name, Code: &code, Description: &description, PasswordFile: filepath.Join(t.TempDir(), "missing.txt")},
	} {
		_, err := input.Request()
		require.Error(t, err)
	}
}

func TestUserUpdateInputRequest(t *testing.T) {
	name, description := "renamed-user", "updated"
	request, err := UserUpdateInput{ID: 1, Name: &name, Description: &description}.Request()
	require.NoError(t, err)
	require.Equal(t, "renamed-user", request.Name)
	require.Equal(t, "updated", request.Description)
	require.Nil(t, request.Password, "password must not be changed when --password-file is omitted")

	passwordFile := filepath.Join(t.TempDir(), "password.txt")
	require.NoError(t, os.WriteFile(passwordFile, []byte("Password-Update-1234"), 0o600))
	withPassword, err := UserUpdateInput{ID: 1, Name: &name, Description: &description, PasswordFile: &passwordFile}.Request()
	require.NoError(t, err)
	require.NotNil(t, withPassword.Password)
	require.Equal(t, "Password-Update-1234", *withPassword.Password)

	_, err = UserUpdateInput{ID: 1, Description: &description}.Request()
	require.ErrorContains(t, err, "--name が必要です")
	_, err = UserUpdateInput{ID: 1, Name: &name}.Request()
	require.ErrorContains(t, err, "--description が必要です")
}

func TestUserListInputRequestOrdering(t *testing.T) {
	page, ordering := 2, "-code"
	request, err := UserListInput{Page: &page, Ordering: &ordering}.Request()
	require.NoError(t, err)
	require.Equal(t, 2, *request.Page)
	require.NotNil(t, request.Ordering)
	require.Equal(t, v1.ListUsersOrdering("-code"), *request.Ordering)
}

func TestGroupListInputRequestUserID(t *testing.T) {
	userID := 42
	request, err := GroupListInput{UserID: &userID}.Request()
	require.NoError(t, err)
	require.NotNil(t, request.User)
	require.Equal(t, 42, request.User.ID)
	require.Nil(t, request.Ordering)
}

type issueTokenTestAPI struct {
	ServicePrincipalAPI
	assertion string
	publicKey v1.ServiceprincipalKeyPublicKey
}

func (a *issueTokenTestAPI) IssueToken(_ context.Context, assertion string) (*v1.ServicePrincipalOAuth2AccessToken, error) {
	a.assertion = assertion
	return &v1.ServicePrincipalOAuth2AccessToken{AccessToken: "secret-access-token"}, nil
}

func (a *issueTokenTestAPI) UploadKey(_ context.Context, _ int, publicKey v1.ServiceprincipalKeyPublicKey) (*v1.ServicePrincipalKey, error) {
	a.publicKey = publicKey
	return &v1.ServicePrincipalKey{}, nil
}

func TestServicePrincipalIssueTokenInputRequestAndCall(t *testing.T) {
	assertionFile := filepath.Join(t.TempDir(), "assertion.txt")
	require.NoError(t, os.WriteFile(assertionFile, []byte(" signed-assertion \n"), 0o600))

	input := ServicePrincipalIssueTokenInput{AssertionFile: assertionFile}
	assertion, err := input.Request()
	require.NoError(t, err)
	require.Equal(t, "signed-assertion", assertion)

	api := &issueTokenTestAPI{}
	result, err := input.Call(context.Background(), api, assertion)
	require.NoError(t, err)
	require.Equal(t, "signed-assertion", api.assertion)
	token, ok := result.(*v1.ServicePrincipalOAuth2AccessToken)
	require.True(t, ok)
	require.Equal(t, "secret-access-token", token.AccessToken)

	_, err = ServicePrincipalIssueTokenInput{AssertionFile: filepath.Join(t.TempDir(), "missing.txt")}.Request()
	require.Error(t, err)
}

func TestServicePrincipalUploadKeyInputRequest(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(keyFile, []byte("\n-----BEGIN PUBLIC KEY-----\nkey\n-----END PUBLIC KEY-----\n"), 0o600))

	input := ServicePrincipalUploadKeyInput{ID: 1, PublicKeyFile: keyFile}
	publicKey, err := input.Request()
	require.NoError(t, err)
	require.Equal(t, v1.ServiceprincipalKeyPublicKey("-----BEGIN PUBLIC KEY-----\nkey\n-----END PUBLIC KEY-----"), publicKey)

	api := &issueTokenTestAPI{}
	_, err = input.Call(context.Background(), api, publicKey)
	require.NoError(t, err)
	require.Equal(t, publicKey, api.publicKey)

	_, err = ServicePrincipalUploadKeyInput{ID: 1, PublicKeyFile: filepath.Join(t.TempDir(), "missing.pem")}.Request()
	require.Error(t, err)
}
