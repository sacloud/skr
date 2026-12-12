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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	objectstorage "github.com/sacloud/sacloud-sdk-go/api/object-storage"
	v2 "github.com/sacloud/sacloud-sdk-go/api/object-storage/apis/v2"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestBucketCreateUsesSiteBucketAndPlan(t *testing.T) {
	var got *objectstorage.BucketCreateParams
	commands := NewCommands(testRuntime(), func(siteID string) (API, error) {
		return API{
			Bucket: &fakeBucketAPI{create: func(_ context.Context, params *objectstorage.BucketCreateParams) (*v2.BucketResponseBody, error) {
				got = params
				return &v2.BucketResponseBody{}, nil
			}},
		}, nil
	})

	runCommand(t, commands, []string{"create-bucket", "arc02", "test-bucket", "--plan", "example"})

	require.NotNil(t, got, "Bucket.Create was not called")
	require.Equal(t, "arc02", got.SiteId)
	require.Equal(t, "test-bucket", got.Bucket)
	require.Equal(t, "example", got.Plan)
}

func TestBucketCreateValidatesSDKSupportedSitesAndPlans(t *testing.T) {
	for _, test := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "archive plan required", args: []string{"create-bucket", "arc02", "test-bucket"}, wantErr: "--site-id arc02 では --plan が必要です"},
		{name: "plan not used on standard site", args: []string{"create-bucket", "isk01", "test-bucket", "--plan", "example"}, wantErr: "--plan はアーカイブプラン用サイト arc02 でのみ指定できます"},
		{name: "unsupported site", args: []string{"create-bucket", "unknown", "test-bucket"}, wantErr: "バケット作成に対応するサイト ID は isk01、tky01、arc02"},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := false
			commands := NewCommands(testRuntime(), func(string) (API, error) {
				called = true
				return API{}, nil
			})
			err := runCommandError(t, commands, test.args)
			require.ErrorContains(t, err, test.wantErr)
			require.False(t, called, "API factory was called for invalid bucket creation input")
		})
	}
}

func TestPermissionCreateDecodesSDKRequest(t *testing.T) {
	var gotName string
	var gotControls v2.BucketControlsBody
	commands := NewCommands(testRuntime(), func(string) (API, error) {
		return API{
			Permission: &fakePermissionAPI{create: func(_ context.Context, name string, controls v2.BucketControlsBody) (*v2.PermissionData, error) {
				gotName = name
				gotControls = controls
				return &v2.PermissionData{}, nil
			}},
		}, nil
	})

	runCommand(t, commands, []string{
		"create-permission", "isk01",
		`--request={"display_name":"tutorial","bucket_controls":[{"bucket_name":"example-bucket","can_read":true,"can_write":false}]}`,
	})

	require.Equal(t, "tutorial", gotName)
	var want v2.BucketControlsBody
	require.NoError(t, json.Unmarshal([]byte(`[{"bucket_name":"example-bucket","can_read":true,"can_write":false}]`), &want))
	require.Equal(t, want, gotControls)
}

func TestPermissionCreateRequiresRequestBeforeAPIFactory(t *testing.T) {
	called := false
	commands := NewCommands(testRuntime(), func(string) (API, error) {
		called = true
		return API{}, nil
	})

	err := runCommandError(t, commands, []string{"create-permission", "isk01"})
	require.ErrorContains(t, err, "--request が必要です")
	require.False(t, called, "API factory was called without --request")
}

func TestPermissionCreateRejectsUnknownRequestFields(t *testing.T) {
	called := false
	commands := NewCommands(testRuntime(), func(string) (API, error) {
		called = true
		return API{}, nil
	})

	err := runCommandError(t, commands, []string{
		"create-permission", "isk01",
		`--request={"display_name":"tutorial","bucket_controls":[],"unknown":true}`,
	})
	require.ErrorContains(t, err, "API リクエストにないフィールド")
	require.False(t, called, "API factory was called for a request with unknown fields")
}

func TestBucketEncryptionUsesBucketBoundOperation(t *testing.T) {
	var gotBucket, gotKey string
	commands := NewCommands(testRuntime(), func(string) (API, error) {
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

	runCommand(t, commands, []string{"update-bucket-encryption", "isk01", "example-bucket", "--kms-key-id", "kms-key"})
	require.Equal(t, "example-bucket", gotBucket)
	require.Equal(t, "kms-key", gotKey)
}

func TestPermissionCreateReturnsSDKError(t *testing.T) {
	wantErr := errors.New("permission create failed")
	commands := NewCommands(testRuntime(), func(string) (API, error) {
		return API{
			Permission: &fakePermissionAPI{create: func(context.Context, string, v2.BucketControlsBody) (*v2.PermissionData, error) {
				return nil, wantErr
			}},
		}, nil
	})

	err := runCommandError(t, commands, []string{
		"create-permission", "isk01",
		`--request={"display_name":"tutorial","bucket_controls":[]}`,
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

func testRuntime() core.Runtime {
	return core.Runtime{
		DecodeRequest: func(input string, destination any) error {
			return json.Unmarshal([]byte(input), destination)
		},
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
	}
}

func runCommand(t *testing.T, commands Commands, args []string) {
	t.Helper()
	require.NoError(t, runCommandError(t, commands, args))
}

func runCommandError(t *testing.T, commands Commands, args []string) error {
	t.Helper()
	var stdout, stderr bytes.Buffer
	parser, err := kong.New(&commands, kong.Writers(&stdout, &stderr))
	require.NoError(t, err)
	ctx, err := parser.Parse(args)
	require.NoError(t, err, "parse command; stderr: %s", stderr.String())
	return ctx.Run()
}

func TestFederationOperationsRefuseUnconfirmedBucketSite(t *testing.T) {
	for _, args := range [][]string{
		{"delete-bucket", "tky01", "source"},
		{"read-bucket-replication", "tky01", "source"},
		{"create-bucket-replication", "tky01", "source", "--target-bucket", "target"},
		{"delete-bucket-replication", "tky01", "source"},
	} {
		for _, response := range []string{"[]", "null", `[{"name":"other","resource_id":"11270000000000000000"}]`, `[{"name":"source","resource_id":"11270000000000000000"},{"name":"source","resource_id":"11270000000000000001"}]`, "error"} {
			t.Run(strings.Join(args, " ")+"/"+response, func(t *testing.T) {
				lookupError := errors.New("bucket list failed")
				commands := NewCommands(testRuntime(), func(siteID string) (API, error) {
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
				err := runCommandError(t, commands, args)
				require.Error(t, err, "unconfirmed bucket site was accepted")
				if response == "error" {
					require.ErrorIs(t, err, lookupError)
				}
			})
		}
	}
}
