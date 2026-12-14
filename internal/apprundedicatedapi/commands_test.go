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

package apprundedicatedapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"
	apprunmock "github.com/sacloud/sakumock/apprundedicated"
	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/core"
)

// testFactory はテストで SDK クライアントを生成します。環境変数で指定したテスト用サーバへ接続します。
func testFactory() (*v1.Client, error) {
	return NewClient(false)
}

// noClientFactory は、API クライアントが生成されないことを確認する構築関数です。
func noClientFactory(t *testing.T) APIFactory {
	return func() (*v1.Client, error) {
		require.FailNow(t, "API クライアントは生成されないはずです")
		return nil, nil
	}
}

// call は、入力からリクエストを組み立て、factory の API クライアントで API を呼び出します。
// リクエストの組み立てに失敗した場合は、API クライアントを生成しません。
func call[Req any, Op core.Operation[*v1.Client, Req]](t *testing.T, factory APIFactory, input Op) (any, error) {
	t.Helper()
	request, err := input.Request()
	if err != nil {
		return nil, err
	}
	client, err := factory()
	if err != nil {
		return nil, err
	}
	return input.Call(t.Context(), client, request)
}

// mustCall は call を実行し、エラーがないことを確認して結果を返します。
func mustCall[Req any, Op core.Operation[*v1.Client, Req]](t *testing.T, input Op) any {
	t.Helper()
	result, err := call(t, testFactory, input)
	require.NoError(t, err, "input = %T", input)
	return result
}

// decodeOutput は結果を JSON 経由で target へ読み込みます。
func decodeOutput(t *testing.T, output any, target any) {
	t.Helper()
	data, err := json.Marshal(output)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, target))
}

func TestParseIDAndCursor(t *testing.T) {
	const value = "fd16da34-68dc-4ccb-a3db-391207b5dd40"
	id, err := parseID[v1.ClusterID](value)
	require.NoError(t, err)

	cursor, err := parseCursor[v1.ClusterID](new(value))
	require.NoError(t, err)
	require.NotNil(t, cursor)
	require.Equal(t, id, *cursor)

	cursor, err = parseCursor[v1.ClusterID](nil)
	require.NoError(t, err)
	require.Nil(t, cursor)

	_, err = parseID[v1.ClusterID]("invalid")
	require.Error(t, err)

	_, err = parseCursor[v1.ClusterID](new("invalid"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "カーソル")
}

func TestParseVersionNumber(t *testing.T) {
	for _, value := range []string{"1", "2147483647", "-2147483648"} {
		_, err := parseVersionNumber(value)
		require.NoError(t, err, "parseVersionNumber(%q)", value)
	}
	for _, value := range []string{"", "one", "1.5", "2147483648", "-2147483649"} {
		_, err := parseVersionNumber(value)
		require.Error(t, err, "parseVersionNumber(%q)", value)
		require.Contains(t, err.Error(), "32ビット整数")
	}
}

// アクティブバージョンの指定が、--active-version と --deactivate のどちらか一方になることを確認します。
// 競合する指定は API を呼び出す前に拒否されます。
func TestApplicationUpdateRejectsConflictingInputs(t *testing.T) {
	const id = "fd16da34-68dc-4ccb-a3db-391207b5dd40"
	for name, input := range map[string]ApplicationUpdateInput{
		"no flag":   {ID: id},
		"both flag": {ID: id, ActiveVersion: new(int32(1)), Deactivate: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := call(t, noClientFactory(t), input)
			require.Error(t, err)
			require.Contains(t, err.Error(), "いずれか一方")
		})
	}
}

func TestApplicationUpdateDeactivateSendsNilVersion(t *testing.T) {
	const id = "fd16da34-68dc-4ccb-a3db-391207b5dd40"
	input := ApplicationUpdateInput{ID: id, Deactivate: true}
	request, err := input.Request()
	require.NoError(t, err)
	require.Nil(t, request.Body, "--deactivate は本文を nil にして解除を表します")
}

// 作成操作は --request が必要です。指定がない場合は API を呼び出す前に拒否します。
func TestCreateCommandsRequireRequest(t *testing.T) {
	const clusterID = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
	_, err := call(t, noClientFactory(t), ClusterCreateInput{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "--request")

	_, err = call(t, noClientFactory(t), AutoScalingGroupCreateInput{ClusterID: clusterID})
	require.Error(t, err)
	require.Contains(t, err.Error(), "--request")
}

// バージョンと証明書は秘密情報を含むため、--request のインライン指定を拒否します。
// 拒否のエラーには入力の値を含めません。
func TestProtectedRequestRejectsInlineSecret(t *testing.T) {
	const (
		appID  = "fd16da34-68dc-4ccb-a3db-391207b5dd40"
		secret = "private-secret"
	)
	for name, request := range map[string]func() error{
		"version": func() error {
			_, err := VersionCreateInput{
				ApplicationID:        appID,
				ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new(`{"image":"private-image","registryPassword":"` + secret + `"}`)},
			}.Request()
			return err
		},
		"certificate": func() error {
			_, err := CertificateCreateInput{
				ClusterID:            appID,
				ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new(`{"name":"cert","privatekeyPem":"` + secret + `"}`)},
			}.Request()
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := request()
			require.Error(t, err)
			require.Contains(t, err.Error(), "@path")
			require.NotContains(t, err.Error(), secret)
		})
	}
}

// 以下は sakumock の AppRun Dedicated サーバに対して、低レベルコマンドの実際の操作を実行します。
// ID の受け渡し、入力ファイル、更新と削除を検証します。
func TestCommandsWithSakumock(t *testing.T) {
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	server := apprunmock.NewTestServer(apprunmock.Config{})
	t.Cleanup(server.Close)
	t.Setenv("SAKURA_ENDPOINTS_APPRUN_DEDICATED", server.TestURL())

	var createdCluster v1.ClusterIdentifier
	decodeOutput(t, mustCall(t, ClusterCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"name":"mock-cluster","servicePrincipalID":"123456789012","ports":[{"port":443,"protocol":"https"}]}`)}}), &createdCluster)
	var clusters struct {
		Items []struct {
			ClusterID v1.ClusterID `json:"clusterID"`
			Name      string       `json:"name"`
		} `json:"items"`
	}
	decodeOutput(t, mustCall(t, ClusterListInput{MaxItems: 20}), &clusters)
	require.Len(t, clusters.Items, 1, "cluster list should contain mock-cluster")
	require.Equal(t, "mock-cluster", clusters.Items[0].Name)
	require.Equal(t, clusters.Items[0].ClusterID, createdCluster.ClusterID)
	clusterID := jsonString(t, createdCluster.ClusterID)

	var readCluster applicationOutput
	decodeOutput(t, mustCall(t, ClusterReadInput{ID: clusterID}), &readCluster)
	require.Equal(t, "mock-cluster", readCluster.Name)
	mustCall(t, ClusterUpdateInput{ID: clusterID, PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"servicePrincipalID":"123456789012"}`)}})

	var createdGroup v1.AutoScalingGroupIdentifier
	decodeOutput(t, mustCall(t, AutoScalingGroupCreateInput{
		ClusterID:        clusterID,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"name":"mock-asg","zone":"is1b","nameServers":["210.188.224.10"],"workerServiceClassPath":"cloud/apprun/dedicated/worker/1vcpu_2gb","minNodes":1,"maxNodes":1,"interfaces":[{"interfaceIndex":0,"upstream":"shared","ipPool":[],"connectsToLB":false}]}`)},
	}), &createdGroup)
	groupID := jsonString(t, createdGroup.AutoScalingGroupID)
	var groups struct {
		Items []struct {
			AutoScalingGroupID v1.AutoScalingGroupID `json:"autoScalingGroupID"`
		} `json:"items"`
	}
	decodeOutput(t, mustCall(t, AutoScalingGroupListInput{ClusterID: clusterID, MaxItems: 20}), &groups)
	require.Len(t, groups.Items, 1)
	require.Equal(t, groupID, jsonString(t, groups.Items[0].AutoScalingGroupID))
	mustCall(t, AutoScalingGroupReadInput{ClusterID: clusterID, AutoScalingGroupID: groupID})

	var workerNodes struct {
		Items []struct {
			WorkerNodeID v1.WorkerNodeID `json:"workerNodeID"`
		} `json:"items"`
	}
	decodeOutput(t, mustCall(t, WorkerNodeListInput{ClusterID: clusterID, AutoScalingGroupID: groupID, MaxItems: 20}), &workerNodes)
	require.NotEmpty(t, workerNodes.Items, "worker-node list returned no nodes")
	workerNodeID := jsonString(t, workerNodes.Items[0].WorkerNodeID)
	mustCall(t, WorkerNodeReadInput{ClusterID: clusterID, AutoScalingGroupID: groupID, WorkerNodeID: workerNodeID})
	mustCall(t, WorkerNodeUpdateInput{ClusterID: clusterID, AutoScalingGroupID: groupID, WorkerNodeID: workerNodeID, Draining: "true"})
	mustCall(t, WorkerNodeUpdateInput{ClusterID: clusterID, AutoScalingGroupID: groupID, WorkerNodeID: workerNodeID, Draining: "false"})

	var createdLB v1.LoadBalancerIdentifier
	decodeOutput(t, mustCall(t, LoadBalancerCreateInput{
		ClusterID: clusterID, AutoScalingGroupID: groupID,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"name":"mock-lb","serviceClassPath":"cloud/apprun/dedicated/lb/1vcpu_2gb","nameServers":["210.188.224.10"],"interfaces":[{"interfaceIndex":0,"upstream":"shared","ipPool":[]}]}`)},
	}), &createdLB)
	lbID := jsonString(t, createdLB.LoadBalancerID)
	mustCall(t, LoadBalancerReadInput{ClusterID: clusterID, AutoScalingGroupID: groupID, LoadBalancerID: lbID})
	var loadBalancers struct {
		Items []v1.ReadLoadBalancerSummary `json:"items"`
	}
	decodeOutput(t, mustCall(t, LoadBalancerListInput{ClusterID: clusterID, AutoScalingGroupID: groupID, MaxItems: 20}), &loadBalancers)
	require.Len(t, loadBalancers.Items, 1)
	mustCall(t, LoadBalancerNodeListInput{ClusterID: clusterID, AutoScalingGroupID: groupID, LoadBalancerID: lbID, MaxItems: 20})

	var createdCertificate v1.CertificateIdentifier
	certificateFile := t.TempDir() + "/certificate.json"
	certificateJSON := `{"name":"mock-cert","certificatePem":"-----BEGIN CERTIFICATE-----\nMIItest\n-----END CERTIFICATE-----","privatekeyPem":"-----BEGIN PRIVATE KEY-----\nMIItest\n-----END PRIVATE KEY-----"}`
	require.NoError(t, os.WriteFile(certificateFile, []byte(certificateJSON), 0o600))
	decodeOutput(t, mustCall(t, CertificateCreateInput{ClusterID: clusterID, ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new("@" + certificateFile)}}), &createdCertificate)
	certificateID := jsonString(t, createdCertificate.CertificateID)
	mustCall(t, CertificateReadInput{ClusterID: clusterID, CertificateID: certificateID})
	require.NoError(t, os.WriteFile(certificateFile, []byte(strings.ReplaceAll(certificateJSON, "mock-cert", "mock-cert-updated")), 0o600))
	mustCall(t, CertificateUpdateInput{ClusterID: clusterID, CertificateID: certificateID, ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new("@" + certificateFile)}})
	mustCall(t, CertificateDeleteInput{ClusterID: clusterID, CertificateID: certificateID})
	mustCall(t, ServiceClassListLBInput{})
	mustCall(t, ServiceClassListWorkerInput{})

	var createdApp v1.ApplicationIdentifier
	decodeOutput(t, mustCall(t, ApplicationCreateInput{Name: "mock-app", ClusterID: clusterID}), &createdApp)
	appID := jsonString(t, createdApp.ApplicationID)
	var app applicationOutput
	decodeOutput(t, mustCall(t, ApplicationReadInput{ID: appID}), &app)
	require.Equal(t, "mock-app", app.Name)

	requestPath := t.TempDir() + "/version.json"
	// registryUsername と registryPassword は省略する。省略時は API のリクエストに
	// null として送信されるため、認証なしのイメージでは入力に必要ありません。
	// envVars は環境変数の入力フィールドで、API のリクエストでは env に変換されます。
	require.NoError(t, os.WriteFile(requestPath, []byte(`{"cpu":1000,"memory":2048,"scalingMode":"manual","fixedScale":1,"image":"nginx:latest","registryPasswordAction":"keep","exposedPorts":[{"targetPort":80}],"envVars":[{"key":"EXAMPLE","value":"value1","secret":false}]}`), 0o600))
	var createdVersion v1.ApplicationVersionIdentifier
	decodeOutput(t, mustCall(t, VersionCreateInput{ApplicationID: appID, ProtectedRequestFlag: core.ProtectedRequestFlag{Request: new("@" + requestPath)}}), &createdVersion)
	require.Positive(t, createdVersion.Version, "created version should be positive")

	var versions struct {
		Items []v1.ApplicationVersionSummary `json:"items"`
	}
	decodeOutput(t, mustCall(t, VersionListInput{ApplicationID: appID, MaxItems: 30}), &versions)
	require.Len(t, versions.Items, 1)
	require.Equal(t, createdVersion.Version, versions.Items[0].Version)

	// envVars で指定した環境変数が、API の env に変換されて送信されたことを
	// バージョンの詳細で確認します。出力ではバージョンの環境変数は envVars です。
	var versionDetail struct {
		EnvVars []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"envVars"`
	}
	decodeOutput(t, mustCall(t, VersionReadInput{ApplicationID: appID, Version: strconv.Itoa(int(createdVersion.Version))}), &versionDetail)
	require.Len(t, versionDetail.EnvVars, 1)
	require.Equal(t, "EXAMPLE", versionDetail.EnvVars[0].Key)
	require.Equal(t, "value1", versionDetail.EnvVars[0].Value)

	mustCall(t, ApplicationUpdateInput{ID: appID, ActiveVersion: new(int32(1))})
	mustCall(t, ApplicationContainersInput{ID: appID})
	mustCall(t, ApplicationUpdateInput{ID: appID, Deactivate: true})
	mustCall(t, VersionDeleteInput{ApplicationID: appID, Version: "1"})
	mustCall(t, ApplicationDeleteInput{ID: appID})
	mustCall(t, LoadBalancerDeleteInput{ClusterID: clusterID, AutoScalingGroupID: groupID, LoadBalancerID: lbID})
	mustCall(t, AutoScalingGroupDeleteInput{ClusterID: clusterID, AutoScalingGroupID: groupID})
	mustCall(t, ClusterDeleteInput{ID: clusterID})

	violations := server.SpecViolations()
	require.Empty(t, violations, "sakumock recorded OpenAPI response violations: %+v", violations)
}

type applicationOutput struct {
	Name string `json:"name"`
}

func jsonString(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return strings.Trim(string(data), `"`)
}

// recordedListRequest は一覧取得のテストサーバが受け取ったリクエストの記録です。
type recordedListRequest struct {
	Path     string
	Cursor   string
	MaxItems string
}

// setAppRunTestEndpoint はダミー認証情報とテスト用 API サーバのエンドポイントを環境変数に設定します。
func setAppRunTestEndpoint(t *testing.T, serverURL string) {
	t.Helper()
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	t.Setenv("SAKURA_ENDPOINTS_APPRUN_DEDICATED", serverURL)
}

// testApplicationJSON は ReadApplication の必須フィールドを含む応答フラグメントを返します。
func testApplicationJSON(id, clusterID, name string) string {
	return fmt.Sprintf(`{"applicationID":%q,"name":%q,"clusterID":%q,"clusterName":"cluster-1","activeVersion":null,"desiredCount":null,"scalingCooldownSeconds":300,"enoughResources":{"cpu":null,"memory":null}}`, id, name, clusterID)
}

// testLoadBalancerNodeJSON は LoadBalancerNode の必須フィールドを含む応答フラグメントを返します。
func testLoadBalancerNodeJSON(id string) string {
	return fmt.Sprintf(`{"loadBalancerNodeID":%q,"resourceID":null,"status":"healthy","interfaces":[],"created":1735689600}`, id)
}

// application list の型付きカーソルが、応答の nextCursor を次ページ取得へ引き渡せることを公開 SDK 経由で確認します。
func TestApplicationListCommandCursorRoundtrip(t *testing.T) {
	const (
		clusterID = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
		app1ID    = "3f3f6f61-6df3-4f0e-8b9f-63d4d24b31a1"
		app2ID    = "8b0b8980-8f52-4b21-9be2-2a4f4bd49a2e"
	)
	var requests []recordedListRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, recordedListRequest{
			Path:     r.URL.Path,
			Cursor:   r.URL.Query().Get("cursor"),
			MaxItems: r.URL.Query().Get("maxItems"),
		})
		w.Header().Set("Content-Type", "application/json")
		switch len(requests) {
		case 1:
			_, _ = w.Write([]byte(fmt.Sprintf(`{"applications":[%s],"nextCursor":%q}`, testApplicationJSON(app1ID, clusterID, "app-1"), app1ID)))
		case 2:
			_, _ = w.Write([]byte(`{"applications":[` + testApplicationJSON(app2ID, clusterID, "app-2") + `]}`))
		}
	}))
	defer server.Close()
	setAppRunTestEndpoint(t, server.URL)

	first, ok := mustCall(t, ApplicationListInput{MaxItems: 1}).(page[v1.ReadApplication])
	require.True(t, ok, "出力は page 形式であるべきです")
	require.Len(t, first.Items, 1)
	require.Equal(t, "app-1", first.Items[0].Name)
	nextCursor, ok := first.NextCursor.(*v1.ApplicationID)
	require.True(t, ok, "1ページ目では nextCursor が設定されるべきです")
	require.Equal(t, app1ID, uuid.UUID(*nextCursor).String())

	// 応答の nextCursor を次ページ取得に引き渡す。
	second, ok := mustCall(t, ApplicationListInput{MaxItems: 1, Cursor: new(app1ID)}).(page[v1.ReadApplication])
	require.True(t, ok)
	require.Len(t, second.Items, 1)
	require.Equal(t, "app-2", second.Items[0].Name)
	require.Nil(t, second.NextCursor, "最終ページでは nextCursor が空になるべきです")

	require.Len(t, requests, 2)
	require.Equal(t, "/applications", requests[0].Path)
	require.Empty(t, requests[0].Cursor)
	require.Equal(t, "1", requests[0].MaxItems)
	require.Equal(t, app1ID, requests[1].Cursor)
	require.Equal(t, "1", requests[1].MaxItems)
}

// load-balancer node list の --cursor と nextCursor が往復できることを公開 SDK 経由で確認します。
func TestLoadBalancerNodeListCommandCursorRoundtrip(t *testing.T) {
	const (
		clusterID = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
		asgID     = "e2f66e35-a1ba-47e3-a68c-9f4d2a0e0d01"
		lbID      = "c8b1e34f-4b27-4e9f-8d38-6c2a2f0a7e02"
		node1ID   = "5d3f9f61-9af3-4a1e-9c8f-14e5e34c32a3"
		node2ID   = "9c1c9980-3f52-5c21-8ce2-3b5f5ce59b3e"
	)
	wantPath := fmt.Sprintf("/clusters/%s/asg/%s/load_balancers/%s/load_balancer_nodes", clusterID, asgID, lbID)
	var requests []recordedListRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, recordedListRequest{
			Path:     r.URL.Path,
			Cursor:   r.URL.Query().Get("cursor"),
			MaxItems: r.URL.Query().Get("maxItems"),
		})
		w.Header().Set("Content-Type", "application/json")
		switch len(requests) {
		case 1:
			_, _ = w.Write([]byte(fmt.Sprintf(`{"loadBalancerNodes":[%s],"nextCursor":%q}`, testLoadBalancerNodeJSON(node1ID), node1ID)))
		case 2:
			_, _ = w.Write([]byte(`{"loadBalancerNodes":[` + testLoadBalancerNodeJSON(node2ID) + `]}`))
		}
	}))
	defer server.Close()
	setAppRunTestEndpoint(t, server.URL)

	input := LoadBalancerNodeListInput{ClusterID: clusterID, AutoScalingGroupID: asgID, LoadBalancerID: lbID, MaxItems: 1}
	first, ok := mustCall(t, input).(page[v1.LoadBalancerNode])
	require.True(t, ok)
	require.Len(t, first.Items, 1)
	require.Equal(t, node1ID, uuid.UUID(first.Items[0].LoadBalancerNodeID).String())
	nextCursor, ok := first.NextCursor.(*v1.LoadBalancerNodeID)
	require.True(t, ok, "1ページ目では nextCursor が設定されるべきです")
	require.Equal(t, node1ID, uuid.UUID(*nextCursor).String())

	// 応答の nextCursor を次ページ取得に引き渡す。
	input.Cursor = new(node1ID)
	second, ok := mustCall(t, input).(page[v1.LoadBalancerNode])
	require.True(t, ok)
	require.Len(t, second.Items, 1)
	require.Equal(t, node2ID, uuid.UUID(second.Items[0].LoadBalancerNodeID).String())
	require.Nil(t, second.NextCursor, "最終ページでは nextCursor が空になるべきです")

	require.Len(t, requests, 2)
	require.Equal(t, wantPath, requests[0].Path)
	require.Empty(t, requests[0].Cursor)
	require.Equal(t, "1", requests[0].MaxItems)
	require.Equal(t, node1ID, requests[1].Cursor)
	require.Equal(t, "1", requests[1].MaxItems)
}

// 不正なカーソルは、リクエストの組み立てで拒否されることを確認します。
func TestListCommandsRejectInvalidCursor(t *testing.T) {
	const id = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
	tests := map[string]func() error{
		"application list": func() error {
			_, err := ApplicationListInput{Cursor: new("invalid")}.Request()
			return err
		},
		"load-balancer node list": func() error {
			_, err := LoadBalancerNodeListInput{
				ClusterID: id, AutoScalingGroupID: id, LoadBalancerID: id, Cursor: new("invalid"),
			}.Request()
			return err
		},
	}
	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorContains(t, request(), "カーソル")
		})
	}
}

// TestListCommandsSendMaxItems は、一覧操作の --max-items の値が
// API リクエストの maxItems として送られることを確認します。
func TestListCommandsSendMaxItems(t *testing.T) {
	const (
		clusterID = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
		appID     = "3f3f6f61-6df3-4f0e-8b9f-63d4d24b31a1"
		asgID     = "9f4b8b62-9a45-4b7e-9b1e-2f5cf0a5a1b2"
		lbID      = "57f7a1a0-6e5a-4b1f-9c0e-3c5e6e0f0e01"
		maxItems  = 7
	)

	tests := map[string]func(*testing.T){
		"list-clusters":     func(t *testing.T) { mustCall(t, ClusterListInput{MaxItems: maxItems}) },
		"list-applications": func(t *testing.T) { mustCall(t, ApplicationListInput{MaxItems: maxItems}) },
		"list-application-versions": func(t *testing.T) {
			mustCall(t, VersionListInput{ApplicationID: appID, MaxItems: maxItems})
		},
		"list-auto-scaling-groups": func(t *testing.T) {
			mustCall(t, AutoScalingGroupListInput{ClusterID: clusterID, MaxItems: maxItems})
		},
		"list-worker-nodes": func(t *testing.T) {
			mustCall(t, WorkerNodeListInput{ClusterID: clusterID, AutoScalingGroupID: asgID, MaxItems: maxItems})
		},
		"list-load-balancers": func(t *testing.T) {
			mustCall(t, LoadBalancerListInput{ClusterID: clusterID, AutoScalingGroupID: asgID, MaxItems: maxItems})
		},
		"list-load-balancer-nodes": func(t *testing.T) {
			mustCall(t, LoadBalancerNodeListInput{
				ClusterID: clusterID, AutoScalingGroupID: asgID, LoadBalancerID: lbID, MaxItems: maxItems,
			})
		},
		"list-certificates": func(t *testing.T) {
			mustCall(t, CertificateListInput{ClusterID: clusterID, MaxItems: maxItems})
		},
	}

	for name, list := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = append(got, r.URL.Query().Get("maxItems"))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(listResponseJSON(r.URL.Path)))
			}))
			defer server.Close()
			setAppRunTestEndpoint(t, server.URL)

			list(t)
			require.Equal(t, []string{strconv.Itoa(maxItems)}, got, "maxItems を期待値どおり 1 回だけ送ること")
		})
	}
}

// listResponseJSON は一覧操作のパスに対応する空の一覧応答を返します。
// 一覧応答の配列フィールドは必須のため、応答キーを切り替えます。
// パスはリソース ID を含むため、末尾のセグメントで判定します。
func listResponseJSON(path string) string {
	switch {
	case strings.HasSuffix(path, "/load_balancer_nodes"):
		return `{"loadBalancerNodes":[]}`
	case strings.HasSuffix(path, "/worker_nodes"):
		return `{"workerNodes":[]}`
	case strings.HasSuffix(path, "/load_balancers"):
		return `{"loadBalancers":[]}`
	case strings.HasSuffix(path, "/asg"):
		return `{"autoScalingGroups":[]}`
	case strings.HasSuffix(path, "/certificates"):
		return `{"certificates":[]}`
	case strings.HasSuffix(path, "/versions"):
		return `{"versions":[]}`
	case strings.HasSuffix(path, "/applications"):
		return `{"applications":[]}`
	default:
		return `{"clusters":[]}`
	}
}

// TestListWorkerNodesPreservesAPIAddress は、list-worker-nodes の出力が
// API 応答の addresses の値をそのまま出力することを確認します。
// 実 API は CIDR 付きのアドレス (例: 192.0.2.10/24) を返すことが
// 2026-11-12 のライブ検証で確認されているため、低レベルコマンドが
// 応答の値を加工しない契約をこのテストで固定します。
func TestListWorkerNodesPreservesAPIAddress(t *testing.T) {
	const (
		clusterID = "13b9ea83-ddb0-4385-9533-3d693a6a310f"
		asgID     = "9f4b8b62-9a45-4b7e-9b1e-2f5cf0a5a1b2"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workerNodes":[{
			"workerNodeID":"01a1cb07-5678-9abc-def0-1234567890ab",
			"resourceID":"123456789012",
			"draining":false,
			"status":"healthy",
			"networkInterfaces":[{"interfaceIndex":0,"addresses":[{"address":"192.0.2.10/24"}]}],
			"created":1731500000
		}]}`))
	}))
	defer server.Close()
	setAppRunTestEndpoint(t, server.URL)

	var out struct {
		Items []struct {
			NetworkInterfaces []struct {
				Addresses []struct {
					Address string `json:"address"`
				} `json:"addresses"`
			} `json:"networkInterfaces"`
		} `json:"items"`
	}
	decodeOutput(t, mustCall(t, WorkerNodeListInput{ClusterID: clusterID, AutoScalingGroupID: asgID, MaxItems: 20}), &out)
	require.NotEmpty(t, out.Items, "list-worker-nodes should return one node")
	require.NotEmpty(t, out.Items[0].NetworkInterfaces, "the node should have one network interface")
	require.Equal(t, []struct {
		Address string `json:"address"`
	}{{Address: "192.0.2.10/24"}}, out.Items[0].NetworkInterfaces[0].Addresses,
		"list-worker-nodes は API の addresses を CIDR 付きのまま加工せず出力すること")
}
