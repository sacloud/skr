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
	"context"
	"encoding/json"
	"errors"
	"testing"

	objectstorage "github.com/sacloud/sacloud-sdk-go/api/object-storage"
	v2 "github.com/sacloud/sacloud-sdk-go/api/object-storage/apis/v2"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestBucketCreateUsesSiteBucketAndPlan(t *testing.T) {
	var got *objectstorage.BucketCreateParams
	factory := APIFactory(func(siteID string) (API, error) {
		return API{
			Bucket: &fakeBucketAPI{create: func(_ context.Context, params *objectstorage.BucketCreateParams) (*v2.BucketResponseBody, error) {
				got = params
				return &v2.BucketResponseBody{}, nil
			}},
		}, nil
	})

	_, err := callSite(t, factory, BucketCreateInput{SiteID: "arc02", Bucket: "test-bucket", Plan: new("example")})
	require.NoError(t, err)

	require.NotNil(t, got, "Bucket.Create was not called")
	require.Equal(t, "arc02", got.SiteId)
	require.Equal(t, "test-bucket", got.Bucket)
	require.Equal(t, "example", got.Plan)
}

func TestBucketCreateValidatesSDKSupportedSitesAndPlans(t *testing.T) {
	for _, test := range []struct {
		name    string
		input   BucketCreateInput
		wantErr string
	}{
		{name: "archive plan required", input: BucketCreateInput{SiteID: "arc02", Bucket: "test-bucket"}, wantErr: "--site-id arc02 では --plan が必要です"},
		{name: "plan not used on standard site", input: BucketCreateInput{SiteID: "isk01", Bucket: "test-bucket", Plan: new("example")}, wantErr: "--plan はアーカイブプラン用サイト arc02 でのみ指定できます"},
		{name: "unsupported site", input: BucketCreateInput{SiteID: "unknown", Bucket: "test-bucket"}, wantErr: "バケット作成に対応するサイト ID は isk01、tky01、arc02"},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := false
			factory := APIFactory(func(string) (API, error) {
				called = true
				return API{}, nil
			})
			_, err := callSite(t, factory, test.input)
			require.ErrorContains(t, err, test.wantErr)
			require.False(t, called, "API factory was called for invalid bucket creation input")
		})
	}
}

func TestPermissionCreateDecodesSDKRequest(t *testing.T) {
	var gotName string
	var gotControls v2.BucketControlsBody
	factory := APIFactory(func(string) (API, error) {
		return API{
			Permission: &fakePermissionAPI{create: func(_ context.Context, name string, controls v2.BucketControlsBody) (*v2.PermissionData, error) {
				gotName = name
				gotControls = controls
				return &v2.PermissionData{}, nil
			}},
		}, nil
	})

	_, err := callSite(t, factory, PermissionCreateInput{
		SiteID:           "isk01",
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"display_name":"tutorial","bucket_controls":[{"bucket_name":"example-bucket","can_read":true,"can_write":false}]}`)},
	})
	require.NoError(t, err)

	require.Equal(t, "tutorial", gotName)
	var want v2.BucketControlsBody
	require.NoError(t, json.Unmarshal([]byte(`[{"bucket_name":"example-bucket","can_read":true,"can_write":false}]`), &want))
	require.Equal(t, want, gotControls)
}

func TestPermissionCreateRequiresRequestBeforeAPIFactory(t *testing.T) {
	called := false
	factory := APIFactory(func(string) (API, error) {
		called = true
		return API{}, nil
	})

	_, err := callSite(t, factory, PermissionCreateInput{SiteID: "isk01"})
	require.ErrorContains(t, err, "--request が必要です")
	require.False(t, called, "API factory was called without --request")
}

func TestPermissionCreateRejectsUnknownRequestFields(t *testing.T) {
	called := false
	factory := APIFactory(func(string) (API, error) {
		called = true
		return API{}, nil
	})

	_, err := callSite(t, factory, PermissionCreateInput{
		SiteID:           "isk01",
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"display_name":"tutorial","bucket_controls":[],"unknown":true}`)},
	})
	require.ErrorContains(t, err, "API リクエストにないフィールド")
	require.False(t, called, "API factory was called for a request with unknown fields")
}

func TestBucketEncryptionUsesBucketBoundOperation(t *testing.T) {
	var gotBucket, gotKey string
	factory := APIFactory(func(string) (API, error) {
		return API{
			BucketExtra: func(bucket string) objectstorage.BucketExtraAPI {
				gotBucket = bucket
				return &fakeBucketExtraAPI{enableEncryption: func(_ context.Context, key string) error {
					gotKey = key
					return nil
				}}
			},
		}, nil
	})

	_, err := callSite(t, factory, BucketEncryptionEnableInput{SiteID: "isk01", Bucket: "example-bucket", KMSKeyID: "kms-key"})
	require.NoError(t, err)
	require.Equal(t, "example-bucket", gotBucket)
	require.Equal(t, "kms-key", gotKey)
}

func TestPermissionCreateReturnsSDKError(t *testing.T) {
	wantErr := errors.New("permission create failed")
	factory := APIFactory(func(string) (API, error) {
		return API{
			Permission: &fakePermissionAPI{create: func(context.Context, string, v2.BucketControlsBody) (*v2.PermissionData, error) {
				return nil, wantErr
			}},
		}, nil
	})

	_, err := callSite(t, factory, PermissionCreateInput{
		SiteID:           "isk01",
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"display_name":"tutorial","bucket_controls":[]}`)},
	})
	require.ErrorIs(t, err, wantErr)
}

type fakeBucketAPI struct {
	objectstorage.BucketAPI
	create func(context.Context, *objectstorage.BucketCreateParams) (*v2.BucketResponseBody, error)
	list   func(context.Context) ([]v2.BucketListResponseBody, error)
}

func (f *fakeBucketAPI) List(ctx context.Context) ([]v2.BucketListResponseBody, error) {
	return f.list(ctx)
}

func (f *fakeBucketAPI) Create(ctx context.Context, params *objectstorage.BucketCreateParams) (*v2.BucketResponseBody, error) {
	return f.create(ctx, params)
}

type fakePermissionAPI struct {
	objectstorage.PermissionsAPI
	create func(context.Context, string, v2.BucketControlsBody) (*v2.PermissionData, error)
}

func (f *fakePermissionAPI) Create(ctx context.Context, name string, controls v2.BucketControlsBody) (*v2.PermissionData, error) {
	return f.create(ctx, name, controls)
}

type fakeBucketExtraAPI struct {
	objectstorage.BucketExtraAPI
	enableEncryption func(context.Context, string) error
}

func (f *fakeBucketExtraAPI) EnableEncryption(ctx context.Context, keyID string) error {
	return f.enableEncryption(ctx, keyID)
}

// callSite は、入力からリクエストを組み立て、入力のサイトの API を取得して呼び出します。
// リクエストの組み立てに失敗した場合は、API を取得しません。
func callSite[Req any, Op siteInput[Req]](t *testing.T, factory APIFactory, input Op) (any, error) {
	t.Helper()
	request, err := input.Request()
	if err != nil {
		return nil, err
	}
	api, err := openAPI(factory, input.site())
	if err != nil {
		return nil, err
	}
	return input.Call(t.Context(), api, request)
}

func TestFederationOperationsRefuseUnconfirmedBucketSite(t *testing.T) {
	for name, call := range map[string]func(*testing.T, APIFactory) (any, error){
		"delete-bucket": func(t *testing.T, factory APIFactory) (any, error) {
			return callSite(t, factory, BucketDeleteInput{SiteID: "tky01", Bucket: "source"})
		},
		"read-bucket-replication": func(t *testing.T, factory APIFactory) (any, error) {
			return callSite(t, factory, BucketReplicationReadInput{SiteID: "tky01", Bucket: "source"})
		},
		"create-bucket-replication": func(t *testing.T, factory APIFactory) (any, error) {
			return callSite(t, factory, BucketReplicationEnableInput{SiteID: "tky01", Bucket: "source", TargetBucket: "target"})
		},
		"delete-bucket-replication": func(t *testing.T, factory APIFactory) (any, error) {
			return callSite(t, factory, BucketReplicationDisableInput{SiteID: "tky01", Bucket: "source"})
		},
	} {
		for _, response := range []string{"[]", "null", `[{"name":"other","resource_id":"11270000000000000000"}]`, `[{"name":"source","resource_id":"11270000000000000000"},{"name":"source","resource_id":"11270000000000000001"}]`, "error"} {
			t.Run(name+"/"+response, func(t *testing.T) {
				lookupError := errors.New("bucket list failed")
				factory := APIFactory(func(siteID string) (API, error) {
					require.Equal(t, "tky01", siteID)
					return API{
						Bucket: &fakeBucketAPI{list: func(context.Context) ([]v2.BucketListResponseBody, error) {
							if response == "error" {
								return nil, lookupError
							}
							var buckets []v2.BucketListResponseBody
							require.NoError(t, json.Unmarshal([]byte(response), &buckets))
							return buckets, nil
						}},
						BucketExtra: func(string) objectstorage.BucketExtraAPI {
							require.FailNow(t, "replication operation opened before site membership was confirmed")
							return nil
						},
					}, nil
				})
				_, err := call(t, factory)
				require.Error(t, err, "unconfirmed bucket site was accepted")
				if response == "error" {
					require.ErrorIs(t, err, lookupError)
				}
			})
		}
	}
}
