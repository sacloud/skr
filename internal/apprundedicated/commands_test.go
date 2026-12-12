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
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"
	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/core"
	apprundedicatedservice "github.com/sacloud/skr/service/apprun-dedicated-service-go"
)

func TestWaitOptionsRequest(t *testing.T) {
	t.Run("--wait は待機し、--wait-timeout を期限にします", func(t *testing.T) {
		deploy, err := DeployInput{Wait: true, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.DeployOptions{Timeout: time.Minute}, deploy)

		deactivate, err := DeactivateInput{Wait: true, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.WaitOptions{Timeout: time.Minute}, deactivate)

		deleteApp, err := DeleteInput{Wait: true, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.WaitOptions{Timeout: time.Minute}, deleteApp)

		deleteGroup, err := DeleteAutoScalingGroupInput{Wait: true, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.DeleteAutoScalingGroupOptions{Timeout: time.Minute}, deleteGroup)

		deleteCluster, err := DeleteClusterInput{Wait: true, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.DeleteClusterOptions{Timeout: time.Minute}, deleteCluster)
	})

	t.Run("--no-wait は待機を省略します", func(t *testing.T) {
		deploy, err := DeployInput{Wait: false}.Request()
		require.NoError(t, err)
		require.True(t, deploy.NoWait)

		deactivate, err := DeactivateInput{Wait: false}.Request()
		require.NoError(t, err)
		require.True(t, deactivate.NoWait)

		deleteApp, err := DeleteInput{Wait: false}.Request()
		require.NoError(t, err)
		require.True(t, deleteApp.NoWait)

		deleteGroup, err := DeleteAutoScalingGroupInput{Wait: false}.Request()
		require.NoError(t, err)
		require.True(t, deleteGroup.NoWait)

		deleteCluster, err := DeleteClusterInput{Wait: false}.Request()
		require.NoError(t, err)
		require.True(t, deleteCluster.NoWait)
	})
}

func TestRollbackInputRequest(t *testing.T) {
	t.Run("--target を省略すると切り替え先を指定しません", func(t *testing.T) {
		request, err := RollbackInput{Wait: true}.Request()
		require.NoError(t, err)
		require.Equal(t, &apprundedicatedservice.RollbackOptions{}, request)
	})

	t.Run("--target と待機の指定を設定します", func(t *testing.T) {
		target := 2
		request, err := RollbackInput{Target: &target, Wait: false, WaitTimeout: time.Minute}.Request()
		require.NoError(t, err)
		require.NotNil(t, request.Target)
		require.EqualValues(t, 2, *request.Target)
		require.True(t, request.NoWait)
		require.Equal(t, time.Minute, request.Timeout)
	})

	t.Run("負の --target はエラーにします", func(t *testing.T) {
		target := -1
		_, err := RollbackInput{Target: &target}.Request()
		require.ErrorContains(t, err, "--target")
	})
}

func TestCreateAutoScalingGroupInputRequest(t *testing.T) {
	valid := CreateAutoScalingGroupInput{
		NameServers: []string{"210.188.224.10", "210.188.224.11"},
		MinNodes:    1,
		MaxNodes:    3,
		Wait:        true,
		WaitTimeout: time.Minute,
	}

	t.Run("検証した値と待機の指定を設定します", func(t *testing.T) {
		request, err := valid.Request()
		require.NoError(t, err)
		require.Equal(t, &CreateAutoScalingGroupRequest{
			NameServers: []v1.Ipv4{"210.188.224.10", "210.188.224.11"},
			MinNodes:    1,
			MaxNodes:    3,
			Options:     &apprundedicatedservice.CreateAutoScalingGroupOptions{Timeout: time.Minute},
		}, request)
	})

	t.Run("--no-wait は待機を省略します", func(t *testing.T) {
		input := valid
		input.Wait = false
		request, err := input.Request()
		require.NoError(t, err)
		require.True(t, request.Options.NoWait)
	})

	t.Run("エラー系", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			modify func(*CreateAutoScalingGroupInput)
			want   string
		}{
			{name: "--min-nodes が 0", modify: func(in *CreateAutoScalingGroupInput) { in.MinNodes = 0 }, want: "--min-nodes には 1 以上"},
			{name: "--max-nodes が 0", modify: func(in *CreateAutoScalingGroupInput) { in.MaxNodes = 0 }, want: "--max-nodes には 1 以上"},
			{name: "--max-nodes が --min-nodes 未満", modify: func(in *CreateAutoScalingGroupInput) { in.MinNodes = 4 }, want: "--max-nodes は --min-nodes 以上"},
			{name: "--name-servers が空", modify: func(in *CreateAutoScalingGroupInput) { in.NameServers = nil }, want: "1 ～ 3 個の IPv4 アドレス"},
			{name: "--name-servers が 4 個", modify: func(in *CreateAutoScalingGroupInput) {
				in.NameServers = []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.4"}
			}, want: "3 個以下の IPv4 アドレス"},
			{name: "--name-servers が IPv4 でない", modify: func(in *CreateAutoScalingGroupInput) { in.NameServers = []string{"not-an-ip"} }, want: "IPv4 アドレスではない値"},
			{name: "--name-servers が IPv6", modify: func(in *CreateAutoScalingGroupInput) { in.NameServers = []string{"2001:db8::1"} }, want: "IPv4 アドレスではない値"},
		} {
			t.Run(test.name, func(t *testing.T) {
				input := valid
				test.modify(&input)
				_, err := input.Request()
				require.ErrorContains(t, err, test.want)
			})
		}
	})
}

func TestCreateClusterInputRequest(t *testing.T) {
	t.Run("--port を待受ポートへ変換します", func(t *testing.T) {
		request, err := CreateClusterInput{Port: []string{"port=443,protocol=https"}}.Request()
		require.NoError(t, err)
		require.Equal(t, []v1.ClusterLoadBalancerPort{
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
		}, request.Ports)
	})

	t.Run("--port を省略すると待受ポートを指定しません", func(t *testing.T) {
		request, err := CreateClusterInput{}.Request()
		require.NoError(t, err)
		require.Nil(t, request.Ports)
	})

	t.Run("不正な --port はエラーにします", func(t *testing.T) {
		_, err := CreateClusterInput{Port: []string{"443/https"}}.Request()
		require.ErrorContains(t, err, "key=value 形式")
	})
}

func TestDefinitionCallsReadDefinitionFromConsole(t *testing.T) {
	svc, path := setupService(t)
	definition, err := os.ReadFile(path) // #nosec G304 -- テストが自分で書き出したパスを読み戻します。
	require.NoError(t, err)

	t.Run("--app - は Console の標準入力から定義を読みます", func(t *testing.T) {
		ctx, _ := consoleContext(string(definition), false)
		result, err := StatusInput{App: "-"}.Call(ctx, svc, core.NoRequest{})
		require.NoError(t, err)
		require.NotNil(t, result)
	})

	t.Run("--app のファイルから定義を読みます", func(t *testing.T) {
		result, err := StatusInput{App: path}.Call(context.Background(), svc, core.NoRequest{})
		require.NoError(t, err)
		require.NotNil(t, result)
	})

	// 定義を解釈できない場合は、API を呼び出す前にエラーにします。
	for _, test := range []struct {
		name string
		call func(ctx context.Context) (any, error)
	}{
		{name: "deploy", call: func(ctx context.Context) (any, error) {
			return DeployInput{App: "-"}.Call(ctx, svc, &apprundedicatedservice.DeployOptions{NoWait: true})
		}},
		{name: "diff", call: func(ctx context.Context) (any, error) {
			return DiffInput{App: "-"}.Call(ctx, svc, core.NoRequest{})
		}},
		{name: "render", call: func(ctx context.Context) (any, error) {
			return RenderInput{App: "-"}.Call(ctx, noAPI{}, core.NoRequest{})
		}},
		{name: "status", call: func(ctx context.Context) (any, error) {
			return StatusInput{App: "-"}.Call(ctx, svc, core.NoRequest{})
		}},
		{name: "versions", call: func(ctx context.Context) (any, error) {
			return VersionsInput{App: "-"}.Call(ctx, svc, core.NoRequest{})
		}},
		{name: "containers", call: func(ctx context.Context) (any, error) {
			return ContainersInput{App: "-"}.Call(ctx, svc, core.NoRequest{})
		}},
		{name: "rollback", call: func(ctx context.Context) (any, error) {
			return RollbackInput{App: "-", Force: true}.Call(ctx, svc, &apprundedicatedservice.RollbackOptions{NoWait: true})
		}},
		{name: "deactivate", call: func(ctx context.Context) (any, error) {
			return DeactivateInput{App: "-", Force: true}.Call(ctx, svc, noWait)
		}},
		{name: "delete", call: func(ctx context.Context) (any, error) {
			return DeleteInput{App: "-", Force: true}.Call(ctx, svc, noWait)
		}},
	} {
		t.Run(test.name+" は定義の読み込みエラーを返します", func(t *testing.T) {
			ctx, _ := consoleContext(`{"cluster":"confirm-cluster","name":"confirm-app","unknown":1}`, false)
			_, err := test.call(ctx)
			require.ErrorContains(t, err, "解釈できません")
		})
	}
	// どの操作も、アプリケーションを変更していません。
	require.NotNil(t, activeVersion(t, svc))
}

func TestRenderInputCall(t *testing.T) {
	ctx, _ := consoleContext(`{"cluster":"c1","name":"app1","image":"ghcr.io/example/app:v1","cpu":1000,"memory":1024,"scalingMode":"manual","fixedScale":1}`, false)

	result, err := RenderInput{App: "-"}.Call(ctx, noAPI{}, core.NoRequest{})

	require.NoError(t, err)
	rendered, ok := result.(map[string]any)
	require.True(t, ok)
	require.Equal(t, "c1", rendered["cluster"])
}

func TestDiffInputCall(t *testing.T) {
	const excluded = "registryPassword と secret=true の環境変数の値、registryPasswordAction は応答で取得できないため比較から除外しています。\n"

	// diff は現状を変更しないため、1 つのアプリケーションを共有します。
	svc, path := setupService(t)

	t.Run("差分がなければ結果を出力せず、標準エラーへ案内します", func(t *testing.T) {
		ctx, stderr := consoleContext("", false)

		result, err := DiffInput{App: path}.Call(ctx, svc, core.NoRequest{})

		require.NoError(t, err)
		require.Nil(t, result)
		require.Equal(t, excluded+"差分はありません\n", stderr.String())
	})

	t.Run("差分を unified diff のテキストで返します", func(t *testing.T) {
		path := writeDefinitionFile(t, testDefinition("ghcr.io/example/app:v2"))
		ctx, stderr := consoleContext("", false)

		result, err := DiffInput{App: path}.Call(ctx, svc, core.NoRequest{})

		require.NoError(t, err)
		raw, ok := result.(core.RawOutput)
		require.True(t, ok, "結果は整形せずに出力します")
		text := string(raw)
		require.True(t, strings.HasPrefix(text, diffHeader), "diff output = %s", text)
		require.Contains(t, text, "\n-  \"image\": \"ghcr.io/example/app:v2\"")
		require.Contains(t, text, "\n+  \"image\": \"ghcr.io/example/app:v1\"")
		// 標準出力が端末でなければ色を付けません。
		require.NotContains(t, text, "\x1b[")
		require.Equal(t, excluded, stderr.String())
	})

	t.Run("標準出力が端末なら色を付けます", func(t *testing.T) {
		path := writeDefinitionFile(t, testDefinition("ghcr.io/example/app:v2"))
		ctx := core.WithConsole(context.Background(), core.Console{StdoutIsTerminal: true})

		result, err := DiffInput{App: path}.Call(ctx, svc, core.NoRequest{})

		require.NoError(t, err)
		raw, ok := result.(core.RawOutput)
		require.True(t, ok)
		require.Contains(t, string(raw), colorRed+"-  \"image\": \"ghcr.io/example/app:v2\"")
		require.Contains(t, string(raw), colorGreen+"+  \"image\": \"ghcr.io/example/app:v1\"")
	})
}

func TestInitInputCall(t *testing.T) {
	svc, _ := setupService(t)
	path := t.TempDir() + "/restored.json"
	input := InitInput{Cluster: testCluster, Application: testApplication, OutputFile: path}

	t.Run("定義を所有者だけが読めるファイルへ書き出します", func(t *testing.T) {
		ctx, stderr := consoleContext("", false)

		result, err := input.Call(ctx, svc, core.NoRequest{})

		require.NoError(t, err)
		require.Nil(t, result)
		info, err := os.Stat(path)
		require.NoError(t, err)
		// Windows のファイルシステムは所有者だけの権限を表せないため、権限は確認しません
		if runtime.GOOS != "windows" {
			require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		}
		def, err := loadDefinition(strings.NewReader(""), path)
		require.NoError(t, err)
		require.Equal(t, testApplication, def.Name)
		require.Contains(t, stderr.String(), "定義を "+path+" に書き出しました\n")
		require.Contains(t, stderr.String(), "生成される定義には含まれません")
	})

	t.Run("既存のファイルは上書きしません", func(t *testing.T) {
		path := t.TempDir() + "/existing.json"
		before := []byte("existing")
		require.NoError(t, os.WriteFile(path, before, 0o600))
		input := InitInput{Cluster: testCluster, Application: testApplication, OutputFile: path}
		ctx, stderr := consoleContext("", false)

		_, err := input.Call(ctx, svc, core.NoRequest{})

		require.ErrorContains(t, err, "既に存在します")
		require.Empty(t, stderr.String())
		after, err := os.ReadFile(path) // #nosec G304 -- テストが自分で書き出したパスを読み戻します。
		require.NoError(t, err)
		require.Equal(t, before, after)
	})
}

func TestParseClusterPorts(t *testing.T) {
	t.Run("指定なしは nil", func(t *testing.T) {
		ports, err := parseClusterPorts(nil)
		require.NoError(t, err)
		require.Nil(t, ports)
	})

	t.Run("1 ポートを変換", func(t *testing.T) {
		ports, err := parseClusterPorts([]string{"port=80,protocol=http"})
		require.NoError(t, err)
		require.Equal(t, []v1.ClusterLoadBalancerPort{
			{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
		}, ports)
	})

	t.Run("複数のポートを指定順に変換", func(t *testing.T) {
		ports, err := parseClusterPorts([]string{
			"port=80,protocol=http",
			"port=443,protocol=https",
			"port=5432,protocol=tcp",
		})
		require.NoError(t, err)
		require.Equal(t, []v1.ClusterLoadBalancerPort{
			{Port: 80, Protocol: v1.ClusterLoadBalancerPortProtocolHTTP},
			{Port: 443, Protocol: v1.ClusterLoadBalancerPortProtocolHTTPS},
			{Port: 5432, Protocol: v1.ClusterLoadBalancerPortProtocolTCP},
		}, ports)
	})

	t.Run("エラー系", func(t *testing.T) {
		for _, test := range []struct {
			name  string
			input string
			want  string
		}{
			{name: "key=value 形式でない", input: "80/http", want: "key=value 形式"},
			{name: "未対応のキー", input: "port=80,proto=http", want: "未対応のキー"},
			{name: "必須キーの欠落", input: "port=80", want: "必須キーがありません"},
			{name: "重複キー", input: "port=80,port=443,protocol=tcp", want: "重複して指定できません"},
			{name: "空の要素", input: "port=80,,protocol=tcp", want: "key=value 形式"},
			{name: "空の値", input: "port=,protocol=tcp", want: "key=value 形式"},
			{name: "port が数値でない", input: "port=abc,protocol=tcp", want: "1 ～ 65535 の整数"},
			{name: "port が 0", input: "port=0,protocol=tcp", want: "1 ～ 65535 の整数"},
			{name: "port が 65536", input: "port=65536,protocol=tcp", want: "1 ～ 65535 の整数"},
			{name: "protocol が列挙値でない", input: "port=80,protocol=grpc", want: "http、https、tcp のいずれか"},
		} {
			t.Run(test.name, func(t *testing.T) {
				_, err := parseClusterPorts([]string{test.input})
				require.Error(t, err)
				require.Contains(t, err.Error(), test.want)
			})
		}
	})
}
