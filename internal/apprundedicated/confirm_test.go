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

package apprundedicated

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	apprunsdk "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated"
	cluster "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/cluster"
	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	apprunmock "github.com/sacloud/sakumock/apprundedicated"
	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/core"
	apprundedicatedservice "github.com/sacloud/skr/service/apprun-dedicated-service-go"
)

// testCluster と testApplication は、テストで sakumock に用意する対象の名前です。
const (
	testCluster     = "confirm-cluster"
	testApplication = "confirm-app"
)

// testDefinition は、テストでデプロイする定義を返します。
func testDefinition(image string) *apprundedicatedservice.ApplicationDefinition {
	fixedScale := int32(1)
	return &apprundedicatedservice.ApplicationDefinition{
		Cluster:     testCluster,
		Name:        testApplication,
		CPU:         1000,
		Memory:      1024,
		ScalingMode: v1.ScalingModeManual,
		FixedScale:  &fixedScale,
		Image:       image,
	}
}

// setupService は sakumock に対してアプリケーションを 1 つデプロイし、
// Call のテストに使う Service と、デプロイした定義を書き出したファイルのパスを返します。
func setupService(t *testing.T) (*apprundedicatedservice.Service, string) {
	t.Helper()
	server := apprunmock.NewTestServer(apprunmock.Config{})
	t.Cleanup(server.Close)
	var client saclient.Client
	require.NoError(t, client.SetEnviron([]string{
		"SAKURA_PROFILE_DIR=" + t.TempDir(),
		"SAKURA_ACCESS_TOKEN=dummy-token",
		"SAKURA_ACCESS_TOKEN_SECRET=dummy-secret",
		"SAKURA_ENDPOINTS_APPRUN_DEDICATED=" + server.TestURL() + "/",
		// 相手は sakumock なので、リクエスト数の制限による待ち時間を短くします。
		"SAKURA_RATE_LIMIT=1000",
	}))
	caller, err := apprunsdk.NewClient(&client)
	require.NoError(t, err)
	svc := apprundedicatedservice.New(caller)
	// Deploy は既存クラスタを対象とするため、SDK の公開操作でクラスタを作成します。
	_, err = apprunsdk.NewClusterOp(caller).Create(context.Background(), cluster.CreateParams{
		Name:               testCluster,
		ServicePrincipalID: "sp-000000000",
		Ports: []v1.ClusterLoadBalancerPort{
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
		},
	})
	require.NoError(t, err)
	def := testDefinition("ghcr.io/example/app:v1")
	_, err = svc.Deploy(context.Background(), def, &apprundedicatedservice.DeployOptions{NoWait: true})
	require.NoError(t, err)
	return svc, writeDefinitionFile(t, def)
}

// writeDefinitionFile は定義を一時ファイルへ書き出し、そのパスを返します。
func writeDefinitionFile(t *testing.T, def *apprundedicatedservice.ApplicationDefinition) string {
	t.Helper()
	data, err := marshalDefinition(def)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "application.json")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

// consoleContext は、標準入力の内容と端末かどうかを差し替えた context と、標準エラーの書き込み先を返します。
func consoleContext(stdin string, stdinIsTerminal bool) (context.Context, *bytes.Buffer) {
	var stderr bytes.Buffer
	ctx := core.WithConsole(context.Background(), core.Console{
		Stdin:           strings.NewReader(stdin),
		Stderr:          &stderr,
		StdinIsTerminal: stdinIsTerminal,
	})
	return ctx, &stderr
}

// activeVersion は、アプリケーションのアクティブバージョンを返します。非活性なら nil です。
func activeVersion(t *testing.T, svc *apprundedicatedservice.Service) *int32 {
	t.Helper()
	status, err := svc.Status(context.Background(), testDefinition("ghcr.io/example/app:v1"))
	require.NoError(t, err)
	return status.Application.ActiveVersion
}

// noWait は、待機を省略する指定です。sakumock ではコンテナの状態が遷移しないためです。
var noWait = &apprundedicatedservice.WaitOptions{NoWait: true}

// TestDefinitionOperationsRequireForceWithoutPrompt は、確認への応答を読めない場合に
// rollback、deactivate、delete が --force を求め、操作を開始しないことを確認します。
func TestDefinitionOperationsRequireForceWithoutPrompt(t *testing.T) {
	// どの操作も開始しないため、1 つのアプリケーションを共有します。
	svc, path := setupService(t)
	definition, err := os.ReadFile(path) // #nosec G304 -- テストが自分で書き出したパスを読み戻します。
	require.NoError(t, err)

	operations := []struct {
		name string
		call func(ctx context.Context, app string) (any, error)
	}{
		{name: "rollback", call: func(ctx context.Context, app string) (any, error) {
			return RollbackInput{App: app}.Call(ctx, svc, &apprundedicatedservice.RollbackOptions{NoWait: true})
		}},
		{name: "deactivate", call: func(ctx context.Context, app string) (any, error) {
			return DeactivateInput{App: app}.Call(ctx, svc, noWait)
		}},
		{name: "delete", call: func(ctx context.Context, app string) (any, error) {
			return DeleteInput{App: app}.Call(ctx, svc, noWait)
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name+": 標準入力が端末でない", func(t *testing.T) {
			ctx, stderr := consoleContext("y\n", false)

			_, err := operation.call(ctx, path)

			require.EqualError(t, err, "確認プロンプトを利用できないため --force を指定してください。標準入力が端末でない場合や --app - の場合は確認への応答を読み込めません")
			// 確認できない場合も、対象と現在の状態は表示します。
			require.Contains(t, stderr.String(), "対象: クラスタ confirm-cluster のアプリケーション confirm-app (ID: ")
			require.Contains(t, stderr.String(), "現在の状態: アクティブバージョン 1")
			require.NotContains(t, stderr.String(), "続行しますか?")
		})

		t.Run(operation.name+": 定義を標準入力から読む", func(t *testing.T) {
			// 標準入力が端末でも、定義の読み込みに使うため確認への応答は読めません。
			ctx, stderr := consoleContext(string(definition), true)

			_, err := operation.call(ctx, "-")

			require.ErrorContains(t, err, "--force を指定してください")
			require.NotContains(t, stderr.String(), "続行しますか?")
		})
	}
	// どの操作も、アプリケーションを変更していません。
	require.NotNil(t, activeVersion(t, svc))
}

func TestDeactivateInputCallConfirmation(t *testing.T) {
	t.Run("n と応答なしは中止し、y は続行します", func(t *testing.T) {
		svc, path := setupService(t)

		ctx, stderr := consoleContext("n\n", true)
		_, err := DeactivateInput{App: path}.Call(ctx, svc, noWait)
		require.ErrorIs(t, err, errAborted)
		require.EqualError(t, err, "操作を中止しました")
		require.Contains(t, stderr.String(), "対象: クラスタ confirm-cluster のアプリケーション confirm-app (ID: ")
		require.Contains(t, stderr.String(), "現在の状態: アクティブバージョン 1")
		require.Contains(t, stderr.String(), "続行しますか? [y/N]: ")

		// 応答を読み取れない場合 (EOF) も中止します。
		ctx, stderr = consoleContext("", true)
		_, err = DeactivateInput{App: path}.Call(ctx, svc, noWait)
		require.ErrorIs(t, err, errAborted)
		require.Contains(t, stderr.String(), "確認への応答を読み取れないため中止しました。")
		require.NotNil(t, activeVersion(t, svc), "中止した操作はアプリケーションを変更しません")

		ctx, stderr = consoleContext("y\n", true)
		result, err := DeactivateInput{App: path}.Call(ctx, svc, noWait)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Contains(t, stderr.String(), "続行しますか? [y/N]: ")
		require.Nil(t, activeVersion(t, svc))
	})

	t.Run("--force は確認せず、--app - の定義を標準入力から読んで続行します", func(t *testing.T) {
		svc, path := setupService(t)
		definition, err := os.ReadFile(path) // #nosec G304 -- テストが自分で書き出したパスを読み戻します。
		require.NoError(t, err)
		// 標準入力が端末でなくても続行します。
		ctx, stderr := consoleContext(string(definition), false)

		result, err := DeactivateInput{App: "-", Force: true}.Call(ctx, svc, noWait)

		require.NoError(t, err)
		require.NotNil(t, result)
		require.Empty(t, stderr.String())
		require.Nil(t, activeVersion(t, svc))
	})
}

func TestDeleteInputCallReturnsNoOutput(t *testing.T) {
	svc, path := setupService(t)
	ctx, _ := consoleContext("y\n", true)

	result, err := DeleteInput{App: path}.Call(ctx, svc, noWait)

	require.NoError(t, err)
	require.Nil(t, result)
}

func TestDeleteClusterInputCallConfirmation(t *testing.T) {
	options := &apprundedicatedservice.DeleteClusterOptions{NoWait: true}
	// 依存リソースのないクラスタを 2 つ用意します。
	svc, _ := setupService(t)
	for _, name := range []string{"empty-cluster", "forced-cluster"} {
		_, err := svc.CreateCluster(context.Background(), name, "sp-000000000", nil, nil)
		require.NoError(t, err)
	}

	// 標準入力が端末でない場合は --force が必要です。
	ctx, stderr := consoleContext("y\n", false)
	_, err := DeleteClusterInput{Cluster: "empty-cluster"}.Call(ctx, svc, options)
	require.EqualError(t, err, "確認プロンプトを利用できないため --force を指定してください。標準入力が端末でない場合は確認への応答を読み込めません")
	require.Equal(t, "対象: クラスタ empty-cluster\n", stderr.String())

	// n を入力すると中止します。
	ctx, stderr = consoleContext("n\n", true)
	_, err = DeleteClusterInput{Cluster: "empty-cluster"}.Call(ctx, svc, options)
	require.ErrorIs(t, err, errAborted)
	require.Contains(t, stderr.String(), "続行しますか? [y/N]: ")

	// y を入力すると削除します。ここまでの操作が削除していれば、対象を見つけられず失敗します。
	ctx, _ = consoleContext("y\n", true)
	result, err := DeleteClusterInput{Cluster: "empty-cluster"}.Call(ctx, svc, options)
	require.NoError(t, err)
	require.Nil(t, result)

	// --force は確認せず、標準入力が端末でなくても削除します。
	ctx, stderr = consoleContext("", false)
	result, err = DeleteClusterInput{Cluster: "forced-cluster", Force: true}.Call(ctx, svc, options)
	require.NoError(t, err)
	require.Nil(t, result)
	require.Empty(t, stderr.String())
}

func TestDeleteAutoScalingGroupInputCallConfirmation(t *testing.T) {
	const group = "confirm-asg"
	options := &apprundedicatedservice.DeleteAutoScalingGroupOptions{NoWait: true}
	svc, _ := setupService(t)
	_, err := svc.CreateAutoScalingGroup(context.Background(), testCluster, group, "is1a",
		"cloud/apprun/dedicated/worker/1vcpu_2gb", []v1.Ipv4{"210.188.224.10"}, 1, 1,
		&apprundedicatedservice.CreateAutoScalingGroupOptions{NoWait: true})
	require.NoError(t, err)
	input := DeleteAutoScalingGroupInput{Cluster: testCluster, Name: group}

	// 標準入力が端末でない場合は --force が必要です。
	ctx, stderr := consoleContext("y\n", false)
	_, err = input.Call(ctx, svc, options)
	require.EqualError(t, err, "確認プロンプトを利用できないため --force を指定してください。標準入力が端末でない場合は確認への応答を読み込めません")
	require.Equal(t, "対象: クラスタ confirm-cluster の オートスケーリンググループ confirm-asg\n", stderr.String())

	// n を入力すると中止します。
	ctx, _ = consoleContext("n\n", true)
	_, err = input.Call(ctx, svc, options)
	require.ErrorIs(t, err, errAborted)

	// y を入力すると削除します。ここまでの操作が削除していれば、対象を見つけられず失敗します。
	ctx, _ = consoleContext("y\n", true)
	result, err := input.Call(ctx, svc, options)
	require.NoError(t, err)
	require.Nil(t, result)
}
