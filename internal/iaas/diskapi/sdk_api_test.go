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

package diskapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/stretchr/testify/require"
)

// sdkAPICaller は、API へ送信するリクエストの本文を記録します。
type sdkAPICaller struct {
	response []byte
	err      error
	calls    int
	method   string
	uri      string
	body     map[string]any
}

func (caller *sdkAPICaller) Do(_ context.Context, method, uri string, body any) ([]byte, error) {
	caller.calls++
	caller.method, caller.uri = method, uri
	caller.body = nil
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &caller.body); err != nil {
			return nil, err
		}
	}
	if caller.err != nil {
		return nil, caller.err
	}
	return caller.response, nil
}

var _ iaas.APICaller = (*sdkAPICaller)(nil)

const diskResponse = `{"Disk":{"ID":123,"Name":"disk1","SizeMB":20480,"Availability":"available"}}`

func TestSDKAPIFindBuildsSearchCondition(t *testing.T) {
	caller := &sdkAPICaller{
		response: []byte(`{"Total":1,"From":0,"Count":1,"Disks":[{"ID":123,"Name":"disk1","SizeMB":20480,"Availability":"available"}]}`),
	}
	disks, err := NewAPI(caller).FindWithContext(context.Background(), &FindRequest{
		Zone:  "is1b",
		Names: []string{"web-"},
		Tags:  []string{"production"},
		Sort:  search.SortKeys{search.SortKeyAsc("Name"), search.SortKeyDesc("SizeMB")},
		Count: 7,
		From:  2,
	})
	require.NoError(t, err)
	require.Len(t, disks, 1)
	require.EqualValues(t, 123, disks[0].ID)

	require.Equal(t, "GET", caller.method)
	require.Contains(t, caller.uri, "/is1b/api/cloud/1.1/disk")
	// ページングとソートを検索条件へ渡します。昇順はキー名のみ、降順は "-" 接頭辞です
	require.EqualValues(t, 7, caller.body["Count"])
	require.EqualValues(t, 2, caller.body["From"])
	require.Equal(t, []any{"Name", "-SizeMB"}, caller.body["Sort"])
	// 名前は部分一致検索で、1 要素なら単一の文字列になります。
	// タグは全タグ一致の条件で、配列のまま渡すためネストした配列になります
	filter, ok := caller.body["Filter"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.Equal(t, "web-", filter["Name"])
	require.Equal(t, []any{[]any{"production"}}, filter["Tags.Name"])
}

func TestSDKAPIFindOmitsFilterWithoutNamesAndTags(t *testing.T) {
	caller := &sdkAPICaller{response: []byte(`{"Total":0,"From":0,"Count":0,"Disks":[]}`)}
	_, err := NewAPI(caller).FindWithContext(context.Background(), &FindRequest{Zone: "is1b"})
	require.NoError(t, err)
	require.NotContains(t, caller.body, "Filter")

	// タグだけを指定した場合も検索条件を組み立てます
	_, err = NewAPI(caller).FindWithContext(context.Background(), &FindRequest{Zone: "is1b", Tags: []string{"a", "b"}})
	require.NoError(t, err)
	filter, ok := caller.body["Filter"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.NotContains(t, filter, "Name")
	require.Equal(t, []any{[]any{"a", "b"}}, filter["Tags.Name"])
}

func TestSDKAPICreateConvertsRequest(t *testing.T) {
	caller := &sdkAPICaller{response: []byte(diskResponse)}
	disk, err := NewAPI(caller).CreateWithContext(context.Background(), &CreateRequest{
		Zone:                "is1b",
		Name:                "json-disk",
		Description:         "json-description",
		Tags:                types.Tags{"test"},
		IconID:              11,
		DiskPlanID:          4,
		Connection:          types.DiskConnections.VirtIO,
		EncryptionAlgorithm: types.EDiskEncryptionAlgorithm("aes256_xts"),
		KMSKeyID:            987654321012,
		SizeGB:              20,
		DistantFrom:         []types.ID{111, 222},
	})
	require.NoError(t, err)
	require.EqualValues(t, 123, disk.ID)

	require.Equal(t, "POST", caller.method)
	require.Contains(t, caller.uri, "/is1b/api/cloud/1.1/disk")
	body, ok := caller.body["Disk"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.Equal(t, "json-disk", body["Name"])
	require.Equal(t, "json-description", body["Description"])
	require.Equal(t, "virtio", body["Connection"])
	require.Equal(t, "aes256_xts", body["EncryptionAlgorithm"])
	require.Equal(t, []any{"test"}, body["Tags"])
	// SizeGB は API の SizeMB に変換して送信します
	require.EqualValues(t, 20480, body["SizeMB"])
	// KMSKeyID は KMS キーの参照として送信します
	kmsKey, ok := caller.body["KMSKey"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.EqualValues(t, 987654321012, kmsKey["ID"])
	require.Len(t, caller.body["DistantFrom"], 2)
	require.NotContains(t, caller.body, "TargetDedicatedStorageContract")
}

func TestSDKAPICreateOnDedicatedStorage(t *testing.T) {
	caller := &sdkAPICaller{response: []byte(diskResponse)}
	_, err := NewAPI(caller).CreateWithContext(context.Background(), &CreateRequest{
		Zone:                       "is1b",
		Name:                       "dedicated-disk",
		DiskPlanID:                 4,
		Connection:                 types.DiskConnections.VirtIO,
		SizeGB:                     20,
		DedicatedStorageContractID: 555,
	})
	require.NoError(t, err)

	// 専有ストレージ契約の ID を指定した場合は、契約の参照を付けて作成します
	contract, ok := caller.body["TargetDedicatedStorageContract"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.EqualValues(t, 555, contract["ID"])
	body, ok := caller.body["Disk"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.EqualValues(t, 20480, body["SizeMB"])
}

func TestSDKAPIUpdateSendsOnlySpecifiedValues(t *testing.T) {
	caller := &sdkAPICaller{response: []byte(diskResponse)}
	name := "updated-disk"
	connection := types.DiskConnections.VirtIO
	tags := types.Tags{"test"}
	_, err := NewAPI(caller).UpdateWithContext(context.Background(), &UpdateRequest{
		Zone:       "is1b",
		ID:         123,
		Name:       &name,
		Tags:       &tags,
		Connection: &connection,
	})
	require.NoError(t, err)

	require.Equal(t, "PUT", caller.method)
	require.Contains(t, caller.uri, "/is1b/api/cloud/1.1/disk/123")
	body, ok := caller.body["Disk"].(map[string]any)
	require.True(t, ok, "request body = %#v", caller.body)
	require.Equal(t, "updated-disk", body["Name"])
	require.Equal(t, "virtio", body["Connection"])
	require.Equal(t, []any{"test"}, body["Tags"])
	// 指定しなかった Description は現在値を引き継がず、空の値になります
	if description, ok := body["Description"]; ok {
		require.Empty(t, description)
	}
}

func TestSDKAPIRejectsMissingIDBeforeCallingAPI(t *testing.T) {
	caller := &sdkAPICaller{response: []byte(diskResponse)}
	api := NewAPI(caller)

	_, err := api.ReadWithContext(context.Background(), &ReadRequest{Zone: "is1b"})
	require.ErrorContains(t, err, "ID is required")
	_, err = api.UpdateWithContext(context.Background(), &UpdateRequest{Zone: "is1b"})
	require.ErrorContains(t, err, "ID is required")
	err = api.DeleteWithContext(context.Background(), &DeleteRequest{Zone: "is1b"})
	require.ErrorContains(t, err, "ID is required")
	require.Zero(t, caller.calls, "ID のないリクエストが API に届きました")
}

func TestSDKAPIDeleteIgnoresNotFoundUnlessRequested(t *testing.T) {
	requestURL, err := url.Parse("https://example.invalid/disk/123")
	require.NoError(t, err)
	notFound := iaas.NewAPIError(http.MethodDelete, requestURL, http.StatusNotFound, nil)
	forbidden := iaas.NewAPIError(http.MethodDelete, requestURL, http.StatusForbidden, nil)

	// 対象がない場合は、既定では成功として扱います
	caller := &sdkAPICaller{err: notFound}
	require.NoError(t, NewAPI(caller).DeleteWithContext(context.Background(), &DeleteRequest{Zone: "is1b", ID: 123}))
	require.Equal(t, "DELETE", caller.method)
	require.Contains(t, caller.uri, "/is1b/api/cloud/1.1/disk/123")

	// FailIfNotFound を指定した場合は、対象がないことをエラーにします
	err = NewAPI(caller).DeleteWithContext(context.Background(), &DeleteRequest{Zone: "is1b", ID: 123, FailIfNotFound: true})
	require.True(t, iaas.IsNotFoundError(err), "error = %v", err)

	// 対象がない以外のエラーは、そのまま返します
	caller = &sdkAPICaller{err: forbidden}
	err = NewAPI(caller).DeleteWithContext(context.Background(), &DeleteRequest{Zone: "is1b", ID: 123})
	require.ErrorIs(t, err, forbidden)
}
