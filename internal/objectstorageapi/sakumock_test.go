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

package objectstorageapi

import (
	"encoding/json"
	"testing"

	objectstoragemock "github.com/sacloud/sakumock/objectstorage"
	"github.com/stretchr/testify/require"
)

// newSakumockServer は sakumock の Object Storage サーバーを起動し、SDK の接続先を向けます。
func newSakumockServer(t *testing.T, cfg objectstoragemock.Config) *objectstoragemock.Server {
	t.Helper()
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	t.Setenv("SAKURA_TRACE_MODE", "")
	server := objectstoragemock.NewTestServer(cfg)
	t.Cleanup(func() {
		violations := server.SpecViolations()
		require.Len(t, violations, 0, "sakumock returned %d OpenAPI specification violations", len(violations))
		server.Close()
	})
	t.Setenv("SAKURA_ENDPOINTS_OBJECT_STORAGE", server.TestURL())
	return server
}

// sakumockCall は、sakumock に接続する API で 1 つの操作を実行し、結果を返します。
func sakumockCall[Req any, Op siteInput[Req]](t *testing.T, input Op) (any, error) {
	t.Helper()
	return callSite(t, func(siteID string) (API, error) { return NewAPI(siteID, false) }, input)
}

// mustSakumockCall は、操作が成功することを確認して結果を返します。
func mustSakumockCall[Req any, Op siteInput[Req]](t *testing.T, input Op) any {
	t.Helper()
	result, err := sakumockCall(t, input)
	require.NoError(t, err, "%T", input)
	return result
}

// requireWrongSiteRejected は、バケットが所属しないサイトを指定した操作が拒否されることを確認します。
func requireWrongSiteRejected[Req any, Op siteInput[Req]](t *testing.T, input Op) {
	t.Helper()
	result, err := sakumockCall(t, input)
	require.ErrorContains(t, err, "操作を拒否", "wrong-site operation %T", input)
	require.Nil(t, result, "wrong-site operation %T produced output", input)
}

// decodeSakumockResult は、操作の結果を JSON 経由で T へ読み込みます。
func decodeSakumockResult[T any](t *testing.T, value any) T {
	t.Helper()
	output, err := json.Marshal(value)
	require.NoError(t, err)
	var result T
	require.NoError(t, json.Unmarshal(output, &result), "decode Object Storage response")
	return result
}

func TestObjectStorageSakumockRejectsWrongSite(t *testing.T) {
	newSakumockServer(t, objectstoragemock.Config{})
	for _, site := range []string{"isk01", "tky01"} {
		mustSakumockCall(t, AccountCreateInput{SiteID: site})
	}
	mustSakumockCall(t, BucketCreateInput{SiteID: "isk01", Bucket: "skr-site-source"})
	mustSakumockCall(t, BucketCreateInput{SiteID: "tky01", Bucket: "skr-site-target"})
	mustSakumockCall(t, BucketReplicationEnableInput{SiteID: "isk01", Bucket: "skr-site-source", TargetBucket: "skr-site-target"})

	requireWrongSiteRejected(t, BucketReplicationReadInput{SiteID: "tky01", Bucket: "skr-site-source"})
	requireWrongSiteRejected(t, BucketReplicationEnableInput{SiteID: "tky01", Bucket: "skr-site-source", TargetBucket: "skr-site-target"})
	requireWrongSiteRejected(t, BucketReplicationDisableInput{SiteID: "tky01", Bucket: "skr-site-source"})
	requireWrongSiteRejected(t, BucketDeleteInput{SiteID: "tky01", Bucket: "skr-site-source"})

	setting := decodeSakumockResult[struct {
		Target struct {
			Name string `json:"name"`
		} `json:"dest_bucket"`
	}](t, mustSakumockCall(t, BucketReplicationReadInput{SiteID: "isk01", Bucket: "skr-site-source"}))
	require.Equal(t, "skr-site-target", setting.Target.Name, "wrong-site operation changed replication")
	buckets := decodeSakumockResult[[]struct {
		Name string `json:"name"`
	}](t, mustSakumockCall(t, BucketListInput{SiteID: "isk01"}))
	require.Len(t, buckets, 1, "wrong-site operation deleted the source bucket")
	require.Equal(t, "skr-site-source", buckets[0].Name)
}
