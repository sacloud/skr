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
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

func TestObjectStorageAPIWithSakumock(t *testing.T) {
	newSakumockServer(t, objectstoragemock.Config{})
	var calls []string
	runCommand := func(args ...string) []byte {
		t.Helper()
		output, err := sakumockRun(t, args...)
		require.NoError(t, err, "object-storage-api %v", args)
		calls = append(calls, strings.Join(args, " "))
		return output
	}
	requireAbsent := func(args ...string) {
		t.Helper()
		_, err := sakumockRun(t, args...)
		require.ErrorContains(t, err, "API Error 404:", "object-storage-api %v: expected API 404", args)
	}
	type identity struct {
		ID         string `json:"id"`
		ResourceID string `json:"resource_id"`
	}
	sites := decodeSakumockResult[[]identity](t, runCommand("list-clusters"))
	require.Len(t, sites, 3, "site count = %d, want 3", len(sites))
	accounts := map[string]string{}
	for _, site := range []string{"tky01", "isk01", "arc02"} {
		got := decodeSakumockResult[identity](t, runCommand("read-cluster", site))
		require.Equal(t, site, got.ID, "site read returned ID %q, want %q", got.ID, site)
		requireAbsent("read-account", site)
		created := decodeSakumockResult[identity](t, runCommand("create-account", site))
		read := decodeSakumockResult[identity](t, runCommand("read-account", site))
		require.NotEmpty(t, created.ResourceID, "account resource ID was missing or changed")
		require.Equal(t, created.ResourceID, read.ResourceID)
		accounts[site] = created.ResourceID
		plans := decodeSakumockResult[[]struct {
			ClusterID string `json:"cluster_id"`
			Path      string `json:"service_class_path"`
		}](t, runCommand("list-plans", site))
		require.NotEmpty(t, plans, "site returned no plans")
		for _, plan := range plans {
			require.Equal(t, site, plan.ClusterID)
			require.True(t, strings.HasPrefix(plan.Path, "objectstorage/"+site+"/bucket"), "plan %q did not belong to the requested site", plan.Path)
		}
	}
	type key struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	checkKeys := func(names map[string]string, target ...string) {
		t.Helper()
		args := func(operation string, id ...string) []string {
			result := append([]string{}, names[operation])
			result = append(result, target...)
			return append(result, id...)
		}
		keys := decodeSakumockResult[[]key](t, runCommand(args("list")...))
		require.Len(t, keys, 0, "new owner already has access keys")
		created := decodeSakumockResult[key](t, runCommand(args("create")...))
		require.NotEmpty(t, created.ID, "key creation omitted ID")
		require.NotEmpty(t, created.Secret, "key creation omitted the secret")
		read := decodeSakumockResult[key](t, runCommand(args("read", created.ID)...))
		require.Equal(t, created.ID, read.ID, "key read changed ID")
		require.Empty(t, read.Secret, "key read exposed the secret again")
		keys = decodeSakumockResult[[]key](t, runCommand(args("list")...))
		require.Len(t, keys, 1, "key list did not match the new key")
		require.Equal(t, created.ID, keys[0].ID)
		require.Empty(t, keys[0].Secret, "key list exposed the secret")
		runCommand(args("delete", created.ID)...)
		keys2 := decodeSakumockResult[[]key](t, runCommand(args("list")...))
		require.Len(t, keys2, 0, "key remains after deletion")
	}
	checkKeys(map[string]string{"list": "list-account-keys", "create": "create-account-key", "read": "read-account-key", "delete": "delete-account-key"}, "tky01")

	type bucket struct {
		Name       string `json:"name"`
		ClusterID  string `json:"cluster_id"`
		ResourceID string `json:"resource_id"`
		Plan       struct {
			Path string `json:"service_class_path"`
			Type string `json:"type"`
		} `json:"plan"`
	}
	buckets := []struct {
		site, name, plan, id string
	}{
		{site: "tky01", name: "skr-test-source"},
		{site: "isk01", name: "skr-test-target"},
		{site: "arc02", name: "skr-test-archive", plan: "1t"},
	}
	for i := range buckets {
		item := &buckets[i]
		args := []string{"create-bucket", item.site, item.name}
		wantPath, wantType := "objectstorage/"+item.site+"/bucket", "standard"
		if item.plan != "" {
			args = append(args, "--plan", item.plan)
			wantPath, wantType = wantPath+"/"+item.plan, "archive"
		}
		created := decodeSakumockResult[bucket](t, runCommand(args...))
		require.Equal(t, item.name, created.Name)
		require.Equal(t, item.site, created.ClusterID)
		require.Equal(t, wantPath, created.Plan.Path)
		require.Equal(t, wantType, created.Plan.Type)
		list := decodeSakumockResult[[]bucket](t, runCommand("list-buckets", item.site))
		require.Len(t, list, 1, "bucket list omitted the new bucket identity")
		require.Equal(t, item.name, list[0].Name)
		require.NotEmpty(t, list[0].ResourceID)
		item.id = list[0].ResourceID
	}

	type control struct {
		BucketName string `json:"bucket_name"`
		CanRead    bool   `json:"can_read"`
		CanWrite   bool   `json:"can_write"`
	}
	type permission struct {
		ID          int64     `json:"id"`
		DisplayName string    `json:"display_name"`
		Controls    []control `json:"bucket_controls"`
	}
	request := filepath.Join(t.TempDir(), "permission.json")
	body := `{"display_name":"skr-test","bucket_controls":[{"bucket_name":"skr-test-source","can_read":true,"can_write":true}]}`
	require.NoError(t, os.WriteFile(request, []byte(body), 0o600))
	created := decodeSakumockResult[permission](t, runCommand("create-permission", "tky01", "--request", "@"+request))
	require.Greater(t, created.ID, int64(0))
	require.Equal(t, "skr-test", created.DisplayName)
	require.Equal(t, []control{{BucketName: "skr-test-source", CanRead: true, CanWrite: true}}, created.Controls)
	permissionID := strconv.FormatInt(created.ID, 10)
	listed := decodeSakumockResult[[]permission](t, runCommand("list-permissions", "tky01"))
	require.Len(t, listed, 1, "permission list omitted the created ID")
	require.Equal(t, created.ID, listed[0].ID)
	read := decodeSakumockResult[permission](t, runCommand("read-permission", "tky01", permissionID))
	require.Equal(t, created.ID, read.ID)
	require.Equal(t, created.DisplayName, read.DisplayName)
	checkKeys(map[string]string{"list": "list-permission-keys", "create": "create-permission-key", "read": "read-permission-key", "delete": "delete-permission-key"}, "tky01", permissionID)
	updatedBody := strings.Replace(body, `"can_write":true`, `"can_write":false`, 1)
	updated := decodeSakumockResult[permission](t, runCommand("update-permission", "tky01", permissionID, "--request", updatedBody))
	read = decodeSakumockResult[permission](t, runCommand("read-permission", "tky01", permissionID))
	for _, value := range []permission{updated, read} {
		require.Equal(t, created.ID, value.ID)
		require.Equal(t, created.DisplayName, value.DisplayName)
		require.Equal(t, []control{{BucketName: "skr-test-source", CanRead: true, CanWrite: false}}, value.Controls, "update did not change only the write permission")
	}
	for _, args := range [][]string{
		{"read-status", "tky01"},
		{"read-quota", "tky01"},
		{"read-bucket-penalty", "tky01", "skr-test-source"},
		{"read-bucket-usage", "tky01", "skr-test-source"},
		{"read-bucket-quota", "tky01", "skr-test-source"},
	} {
		result := decodeSakumockResult[map[string]json.RawMessage](t, runCommand(args...))
		require.NotEmpty(t, result, "%v returned no fields", args)
	}
	metering := decodeSakumockResult[[]json.RawMessage](t, runCommand("list-bucket-metering", "tky01", "skr-test-source",
		"--from", "2026-09-01T00:00:00Z", "--to", "2026-10-01T00:00:00Z"))
	require.Len(t, metering, 0, "sakumock returned unexpected usage history")

	// kms_key_id は Object Storage API の ResourceID (数値) 形式に従う
	const keyID = "123456789012"
	runCommand("update-bucket-encryption", "tky01", "skr-test-source", "--kms-key-id", keyID)
	encryption := decodeSakumockResult[struct {
		KeyID string `json:"kms_key_id"`
	}](t, runCommand("read-bucket-encryption", "tky01", "skr-test-source"))
	require.Equal(t, keyID, encryption.KeyID, "encryption read did not preserve the selected key ID")
	runCommand("delete-bucket-encryption", "tky01", "skr-test-source")
	requireAbsent("read-bucket-encryption", "tky01", "skr-test-source")
	type replication struct {
		Source bucket `json:"source_bucket"`
		Target bucket `json:"dest_bucket"`
		Status string `json:"config_status"`
	}
	for _, operation := range []string{"create-bucket-replication", "read-bucket-replication"} {
		args := []string{operation, "tky01", "skr-test-source"}
		if operation == "create-bucket-replication" {
			args = append(args, "--target-bucket", "skr-test-target")
		}
		setting := decodeSakumockResult[replication](t, runCommand(args...))
		require.Equal(t, "skr-test-source", setting.Source.Name)
		require.Equal(t, "tky01", setting.Source.ClusterID)
		require.Equal(t, "skr-test-target", setting.Target.Name)
		require.Equal(t, "isk01", setting.Target.ClusterID)
		require.Equal(t, "created", setting.Status)
	}
	runCommand("delete-bucket-replication", "tky01", "skr-test-source")
	requireAbsent("read-bucket-replication", "tky01", "skr-test-source")
	runCommand("delete-permission", "tky01", permissionID)
	list := decodeSakumockResult[[]permission](t, runCommand("list-permissions", "tky01"))
	require.Len(t, list, 0, "permission remains after deletion")
	for _, item := range buckets {
		list := decodeSakumockResult[[]bucket](t, runCommand("list-buckets", item.site))
		require.Len(t, list, 1, "bucket identity changed before deletion")
		require.Equal(t, item.id, list[0].ResourceID)
		runCommand("delete-bucket", item.site, item.name)
		list2 := decodeSakumockResult[[]bucket](t, runCommand("list-buckets", item.site))
		require.Len(t, list2, 0, "bucket remains after deletion")
		account := decodeSakumockResult[identity](t, runCommand("read-account", item.site))
		require.Equal(t, accounts[item.site], account.ResourceID, "account identity changed before deletion")
		runCommand("delete-account", item.site)
		requireAbsent("read-account", item.site)
	}

	// 全末端コマンドが、少なくとも 1 回は成功した呼び出しで確認されていることを照合します
	commands := NewCommands(sakumockRuntime(), nil)
	parser, err := kong.New(&commands)
	require.NoError(t, err)
	var verifyCoverage func(*kong.Node, []string)
	verifyCoverage = func(node *kong.Node, path []string) {
		for _, child := range node.Children {
			if child.Type == kong.CommandNode {
				verifyCoverage(child, append(append([]string{}, path...), child.Name))
			}
		}
		if !node.Leaf() || node.Type != kong.CommandNode {
			return
		}
		prefix := strings.Join(path, " ") + " "
		for _, call := range calls {
			if strings.HasPrefix(call+" ", prefix) {
				return
			}
		}
		t.Errorf("no successful sakumock call for object-storage-api %s", strings.Join(path, " "))
	}
	verifyCoverage(parser.Model.Node, nil)
}

func TestObjectStorageSakumockErrorPropagation(t *testing.T) {
	newSakumockServer(t, objectstoragemock.Config{Fault: []string{"403:1"}})
	output, err := sakumockRun(t, "list-clusters")
	require.ErrorContains(t, err, "403")
	require.Empty(t, output, "API error was hidden or produced success-shaped output")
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
