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
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestCreateInputRequest(t *testing.T) {
	t.Run("image file and tags", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "icon.png")
		image := []byte{0x89, 'P', 'N', 'G'}
		require.NoError(t, os.WriteFile(path, image, 0o600))
		request, err := CreateInput{Name: new("test-icon"), ImageFile: &path, Tags: new([]string{"one", "two"})}.Request()
		require.NoError(t, err)
		require.Equal(t, "test-icon", request.Name)
		require.Equal(t, base64.StdEncoding.EncodeToString(image), request.Image)
		require.Equal(t, types.Tags{"one", "two"}, request.Tags)
	})

	t.Run("missing fields", func(t *testing.T) {
		_, err := CreateInput{ImageFile: new("unused")}.Request()
		require.ErrorContains(t, err, "--name が必要")
		_, err = CreateInput{Name: new("test")}.Request()
		require.ErrorContains(t, err, "--image-file が必要")
	})

	t.Run("file read failure", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.png")
		_, err := CreateInput{Name: new("test"), ImageFile: &missing}.Request()
		require.ErrorContains(t, err, "read icon image file")
	})

	t.Run("request with flags", func(t *testing.T) {
		_, err := CreateInput{PlainRequestFlag: plainRequest("{}"), Name: new("test")}.Request()
		require.ErrorContains(t, err, "--request と個別フラグ")
	})
}

func TestCreateInputRequestJSON(t *testing.T) {
	request, err := CreateInput{PlainRequestFlag: plainRequest(`{"Name":"json-icon","Image":"aW1hZ2U=","Tags":["test"]}`)}.Request()
	require.NoError(t, err)
	require.Equal(t, "json-icon", request.Name)
	require.Equal(t, "aW1hZ2U=", request.Image)
	require.Equal(t, types.Tags{"test"}, request.Tags)
}

func TestFindInputRequest(t *testing.T) {
	t.Run("unfiltered listing", func(t *testing.T) {
		request, err := FindInput{}.Request()
		require.NoError(t, err)
		require.Equal(t, &FindRequest{}, request)
	})

	t.Run("count and from flags", func(t *testing.T) {
		request, err := FindInput{Count: new(10), From: new(5)}.Request()
		require.NoError(t, err)
		require.Equal(t, 10, request.Count)
		require.Equal(t, 5, request.From)
	})

	t.Run("request with flags", func(t *testing.T) {
		_, err := FindInput{PlainRequestFlag: plainRequest(`{"Names":["icon"]}`), Count: new(1)}.Request()
		require.ErrorContains(t, err, "--request と個別フラグ")
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Name: new("updated")}.Request()
		require.NoError(t, err)
		require.Equal(t, types.ID(123), request.ID)
		require.Equal(t, new("updated"), request.Name)
		require.Nil(t, request.Tags)
	})

	t.Run("empty tags are sent as an empty list", func(t *testing.T) {
		request, err := UpdateInput{ID: new(int64(123)), Tags: new([]string{})}.Request()
		require.NoError(t, err)
		require.NotNil(t, request.Tags)
		require.Empty(t, *request.Tags)
	})

	t.Run("missing id", func(t *testing.T) {
		_, err := UpdateInput{Name: new("updated")}.Request()
		require.ErrorContains(t, err, "--id が必要")
	})

	t.Run("request with flags", func(t *testing.T) {
		_, err := UpdateInput{PlainRequestFlag: plainRequest("{}"), Name: new("updated")}.Request()
		require.ErrorContains(t, err, "--request と個別フラグ")
	})
}

func TestUpdateInputCallRestoresIDFromRequest(t *testing.T) {
	api := &updateAPITestDouble{result: &iaas.Icon{Name: "updated"}}
	result, err := UpdateInput{}.Call(context.Background(), api, &UpdateRequest{ID: 123})
	require.NoError(t, err)
	require.Equal(t, types.ID(123), result.(*iaas.Icon).ID)
}

func TestUpdateInputCallRejectsEmptyResult(t *testing.T) {
	api := &updateAPITestDouble{}
	_, err := UpdateInput{}.Call(context.Background(), api, &UpdateRequest{ID: 123})
	require.ErrorContains(t, err, "returned no result")
}

func TestReadImageFileEncodesExactFileBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "icon.jpg")
	input := []byte{0xff, 0xd8, 0xff, 0xd9}
	require.NoError(t, os.WriteFile(path, input, 0o600))
	got, err := readImageFile(path)
	require.NoError(t, err)
	require.Equal(t, base64.StdEncoding.EncodeToString(input), got)
}

type updateAPITestDouble struct {
	API
	result *iaas.Icon
}

func (api *updateAPITestDouble) UpdateWithContext(_ context.Context, _ *UpdateRequest) (*iaas.Icon, error) {
	return api.result, nil
}

// plainRequest は、--request の値を持つ入力の宣言を返します。
func plainRequest(value string) core.PlainRequestFlag {
	return core.PlainRequestFlag{Request: &value}
}

// findOpTestDouble は、検索の呼び出しで受け取った条件を記録する SDK 操作です。
type findOpTestDouble struct {
	iaas.IconAPI
	condition *iaas.FindCondition
}

func (op *findOpTestDouble) Find(_ context.Context, condition *iaas.FindCondition) (*iaas.IconFindResult, error) {
	op.condition = condition
	return &iaas.IconFindResult{Icons: []*iaas.Icon{{ID: 1}}}, nil
}

func TestSDKAPIFindBuildsSearchCondition(t *testing.T) {
	op := &findOpTestDouble{}
	icons, err := (&sdkAPI{op: op}).FindWithContext(t.Context(), &FindRequest{
		Names: []string{"web", "prod"},
		Tags:  []string{"env:prod", "team:a"},
		Scope: "user",
		Count: 10,
		From:  20,
	})
	require.NoError(t, err)
	require.Len(t, icons, 1)
	// 複数の名前とタグは AND 条件、公開範囲は一致条件として検索条件に変換します
	require.Equal(t, search.Filter{
		search.Key("Name"):      search.AndEqual("web", "prod"),
		search.Key("Tags.Name"): search.TagsAndEqual("env:prod", "team:a"),
		search.Key("Scope"):     search.OrEqual(types.EScope("user")),
	}, op.condition.Filter)
	require.Equal(t, 10, op.condition.Count)
	require.Equal(t, 20, op.condition.From)

	// 条件を指定しない検索では、絞り込みを設定しません
	_, err = (&sdkAPI{op: op}).FindWithContext(t.Context(), &FindRequest{})
	require.NoError(t, err)
	require.Nil(t, op.condition.Filter)
}
