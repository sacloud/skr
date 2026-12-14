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

	v1 "github.com/sacloud/sacloud-sdk-go/api/iam/apis/v1"
	"github.com/stretchr/testify/require"
)

func TestReadTextInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assertion.txt")
	require.NoError(t, os.WriteFile(path, []byte("  assertion-value\n"), 0o600))
	value, err := readTextInput(path, "--assertion-file")
	require.NoError(t, err)
	require.Equal(t, "assertion-value", value)

	_, err = readTextInput("", "--assertion-file")
	require.ErrorContains(t, err, "--assertion-file に")

	_, err = readTextInput(filepath.Join(t.TempDir(), "missing.txt"), "--assertion-file")
	require.ErrorIs(t, err, os.ErrNotExist)

	emptyPath := filepath.Join(t.TempDir(), "empty.txt")
	require.NoError(t, os.WriteFile(emptyPath, []byte(" \n"), 0o600))
	_, err = readTextInput(emptyPath, "--assertion-file")
	require.EqualError(t, err, "--assertion-file: 内容が空です")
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

	password, err := readTextInput("-", "--password-file")
	require.NoError(t, err)
	require.Equal(t, "Password-Stdin-1234", password)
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
