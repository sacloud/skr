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
	"encoding/json"
	"testing"

	"github.com/alecthomas/kong"
	objectstoragemock "github.com/sacloud/sakumock/objectstorage"
	"github.com/sacloud/skr/internal/core"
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

// sakumockRun は、新しいコマンド集合を組み立てて 1 回の CLI 呼び出しを行い、標準出力を返します。
// 毎回新しいコマンド集合を使うため、前の呼び出しのフラグが残りません。
func sakumockRun(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	commands := NewCommands(sakumockRuntime(), func(siteID string) (API, error) {
		return NewAPI(siteID, false)
	})
	var stdout, stderr bytes.Buffer
	parser, err := kong.New(&commands, kong.Writers(&stdout, &stderr))
	require.NoError(t, err)
	ctx, err := parser.Parse(args)
	require.NoError(t, err, "parse command: %v", args)
	if err := ctx.Run(); err != nil {
		return nil, err
	}
	return stdout.Bytes(), nil
}

// sakumockRuntime は JSON をそのまま出力する共通処理です。
func sakumockRuntime() core.Runtime {
	return core.Runtime{
		DecodeRequest:  core.DecodeRequest,
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput: func(ctx *kong.Context, value any) error {
			encoder := json.NewEncoder(ctx.Stdout)
			encoder.SetIndent("", "  ")
			return encoder.Encode(value)
		},
	}
}

func decodeSakumockResult[T any](t *testing.T, output []byte) T {
	t.Helper()
	var result T
	require.NoError(t, json.Unmarshal(output, &result), "decode Object Storage response")
	return result
}

func TestObjectStorageSakumockRejectsWrongSite(t *testing.T) {
	newSakumockServer(t, objectstoragemock.Config{})
	call := func(wantSuccess bool, args ...string) []byte {
		t.Helper()
		output, err := sakumockRun(t, args...)
		if wantSuccess {
			require.NoError(t, err, "%v", args)
		} else {
			require.ErrorContains(t, err, "操作を拒否", "wrong-site operation %v", args)
			require.Empty(t, output, "wrong-site operation %v produced output", args)
		}
		return output
	}
	for _, site := range []string{"isk01", "tky01"} {
		call(true, "create-account", site)
	}
	call(true, "create-bucket", "isk01", "skr-site-source")
	call(true, "create-bucket", "tky01", "skr-site-target")
	call(true, "create-bucket-replication", "isk01", "skr-site-source", "--target-bucket", "skr-site-target")
	for _, operation := range []string{"read-bucket-replication", "create-bucket-replication", "delete-bucket-replication"} {
		args := []string{operation, "tky01", "skr-site-source"}
		if operation == "create-bucket-replication" {
			args = append(args, "--target-bucket", "skr-site-target")
		}
		call(false, args...)
	}
	call(false, "delete-bucket", "tky01", "skr-site-source")
	setting := decodeSakumockResult[struct {
		Target struct {
			Name string `json:"name"`
		} `json:"dest_bucket"`
	}](t, call(true, "read-bucket-replication", "isk01", "skr-site-source"))
	require.Equal(t, "skr-site-target", setting.Target.Name, "wrong-site operation changed replication")
	buckets := decodeSakumockResult[[]struct {
		Name string `json:"name"`
	}](t, call(true, "list-buckets", "isk01"))
	require.Len(t, buckets, 1, "wrong-site operation deleted the source bucket")
	require.Equal(t, "skr-site-source", buckets[0].Name)
}
