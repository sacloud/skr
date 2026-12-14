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
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/folder"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/organization"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/project"
	"github.com/sacloud/sacloud-sdk-go/api/iam/apis/projectapikey"
	v1 "github.com/sacloud/sacloud-sdk-go/api/iam/apis/v1"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func requestFlag(input string) core.PlainRequestFlag {
	return core.PlainRequestFlag{Request: &input}
}

func TestFolderCreateInputRequest(t *testing.T) {
	t.Run("JSON は API のフィールド名で受け取る", func(t *testing.T) {
		request, err := FolderCreateInput{
			PlainRequestFlag: requestFlag(`{"name":"team-folder","description":"test","parent_id":12345}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &folder.CreateParams{Name: "team-folder", Description: new("test"), ParentID: new(12345)}, request)
	})
	t.Run("リクエストの型のフィールド名は API のフィールド名として受け取らない", func(t *testing.T) {
		_, err := FolderCreateInput{PlainRequestFlag: requestFlag(`{"name":"n","ParentID":1}`)}.Request()
		require.ErrorContains(t, err, `"ParentID"`)
	})
	t.Run("--allow-unknown-fields を指定すると API にないフィールドを無視する", func(t *testing.T) {
		flag := requestFlag(`{"name":"n","parent_id":1,"id":99}`)
		flag.AllowUnknownFields = true
		request, err := FolderCreateInput{PlainRequestFlag: flag}.Request()
		require.NoError(t, err)
		require.Equal(t, &folder.CreateParams{Name: "n", ParentID: new(1)}, request)
	})
	t.Run("個別フラグから組み立てる", func(t *testing.T) {
		request, err := FolderCreateInput{Name: new("n"), ParentID: new(7)}.Request()
		require.NoError(t, err)
		require.Equal(t, &folder.CreateParams{Name: "n", ParentID: new(7)}, request)
	})
	t.Run("入力の不足と併用はエラー", func(t *testing.T) {
		_, err := FolderCreateInput{}.Request()
		require.EqualError(t, err, "--request または個別フラグが必要です")
		_, err = FolderCreateInput{Description: new("d")}.Request()
		require.EqualError(t, err, "--name が必要です")
		_, err = FolderCreateInput{PlainRequestFlag: requestFlag(`{"name":"n"}`), Name: new("n")}.Request()
		require.ErrorContains(t, err, "併用できません")
	})
}

func TestProjectCreateInputRequest(t *testing.T) {
	t.Run("JSON は API のフィールド名で受け取る", func(t *testing.T) {
		request, err := ProjectCreateInput{
			PlainRequestFlag: requestFlag(`{"code":"proj","name":"team-project","description":"test","parent_folder_id":54321}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &project.CreateParams{Code: "proj", Name: "team-project", Description: "test", ParentFolderID: new(54321)}, request)
	})
	t.Run("API のフィールド名と異なる表記はエラー", func(t *testing.T) {
		_, err := ProjectCreateInput{PlainRequestFlag: requestFlag(`{"code":"proj","name":"n","parentFolderID":1}`)}.Request()
		require.ErrorContains(t, err, `"parentFolderID"`)
	})
	t.Run("個別フラグから組み立てる", func(t *testing.T) {
		request, err := ProjectCreateInput{Code: new("c"), Name: new("n"), Description: new("")}.Request()
		require.NoError(t, err)
		require.Equal(t, &project.CreateParams{Code: "c", Name: "n"}, request)
	})
	t.Run("必須のフラグがなければエラー", func(t *testing.T) {
		_, err := ProjectCreateInput{}.Request()
		require.EqualError(t, err, "--request または個別フラグが必要です")
		_, err = ProjectCreateInput{Name: new("n"), Description: new("d")}.Request()
		require.EqualError(t, err, "--code が必要です")
		_, err = ProjectCreateInput{Code: new("c"), Description: new("d")}.Request()
		require.EqualError(t, err, "--name が必要です")
		_, err = ProjectCreateInput{Code: new("c"), Name: new("n")}.Request()
		require.EqualError(t, err, "--description が必要です")
	})
}

func TestOrganizationReadServicePolicyInputRequest(t *testing.T) {
	t.Run("JSON は API のフィールド名で受け取り、明示した false を保持する", func(t *testing.T) {
		request, err := OrganizationReadServicePolicyInput{
			PlainRequestFlag: requestFlag(`{"is_active":false,"is_dry_run":true,"name":"service","code":"svc","type":"bool"}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &organization.GetServicePolicyParams{
			IsActive: new(false),
			IsDryRun: new(true),
			Name:     new("service"),
			Code:     new("svc"),
			Type:     new(v1.ReadOrganizationServicePolicyType("bool")),
		}, request)
	})
	t.Run("省略した条件は設定しない", func(t *testing.T) {
		request, err := OrganizationReadServicePolicyInput{PlainRequestFlag: requestFlag(`{}`)}.Request()
		require.NoError(t, err)
		require.Equal(t, &organization.GetServicePolicyParams{}, request)

		request, err = OrganizationReadServicePolicyInput{}.Request()
		require.NoError(t, err)
		require.Equal(t, &organization.GetServicePolicyParams{}, request)
	})
	t.Run("個別フラグから組み立てる", func(t *testing.T) {
		request, err := OrganizationReadServicePolicyInput{IsActive: new(true), Type: new("bool")}.Request()
		require.NoError(t, err)
		require.Equal(t, &organization.GetServicePolicyParams{
			IsActive: new(true),
			Type:     new(v1.ReadOrganizationServicePolicyType("bool")),
		}, request)
	})
	t.Run("API にないフィールドはエラー", func(t *testing.T) {
		_, err := OrganizationReadServicePolicyInput{PlainRequestFlag: requestFlag(`{"isActive":true}`)}.Request()
		require.ErrorContains(t, err, `"isActive"`)
	})
}

func TestProjectAPIKeyInputRequest(t *testing.T) {
	t.Run("作成の JSON は API のフィールド名で受け取る", func(t *testing.T) {
		request, err := ProjectAPIKeyCreateInput{
			PlainRequestFlag: requestFlag(`{"project_id":7,"name":"test-key","description":"test","server_resource_id":"srv-1","iam_roles":["resource-viewer"],"zone_id":"is1a"}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &projectapikey.CreateParams{
			ProjectID:        7,
			Name:             "test-key",
			Description:      "test",
			ServerResourceID: new("srv-1"),
			IamRoles:         []string{"resource-viewer"},
			Zone:             new("is1a"),
		}, request)
	})
	t.Run("更新の JSON は API のフィールド名で受け取る", func(t *testing.T) {
		request, err := ProjectAPIKeyUpdateInput{
			ID:               1,
			PlainRequestFlag: requestFlag(`{"name":"updated-key","description":"updated","iam_roles":["resource-editor"],"zone_id":"is1b"}`),
		}.Request()
		require.NoError(t, err)
		require.Equal(t, &projectapikey.UpdateParams{
			Name:        "updated-key",
			Description: "updated",
			IamRoles:    []string{"resource-editor"},
			Zone:        new("is1b"),
		}, request)
	})
	t.Run("API にないフィールドはエラー", func(t *testing.T) {
		_, err := ProjectAPIKeyCreateInput{PlainRequestFlag: requestFlag(`{"project_id":7,"Zone":"is1a"}`)}.Request()
		require.ErrorContains(t, err, `"Zone"`)
		_, err = ProjectAPIKeyUpdateInput{PlainRequestFlag: requestFlag(`{"name":"n","project_id":7}`)}.Request()
		require.ErrorContains(t, err, `"project_id"`)
	})
	t.Run("--request がなければエラー", func(t *testing.T) {
		_, err := ProjectAPIKeyCreateInput{}.Request()
		require.EqualError(t, err, "--request が必要です")
		_, err = ProjectAPIKeyUpdateInput{}.Request()
		require.EqualError(t, err, "--request が必要です")
	})
}
