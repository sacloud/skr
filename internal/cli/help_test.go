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

package cli

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

func TestSplitFirstSentence(t *testing.T) {
	for _, test := range []struct {
		name, text, summary, detail string
	}{
		{name: "empty"},
		{name: "no period", text: "Print version", summary: "Print version"},
		{name: "single sentence", text: "一覧を表示します。", summary: "一覧を表示します。"},
		{name: "two sentences", text: "操作します。結果は JSON です。", summary: "操作します。", detail: "結果は JSON です。"},
		{name: "space after period", text: "操作します。 例: skr x", summary: "操作します。", detail: "例: skr x"},
	} {
		t.Run(test.name, func(t *testing.T) {
			summary, detail := splitFirstSentence(test.text)
			require.Equal(t, test.summary, summary)
			require.Equal(t, test.detail, detail)
		})
	}
}

func TestHelpGroupFor(t *testing.T) {
	for name, want := range map[string]string{
		"config":       "basic",
		"version":      "basic",
		"eventbus":     "service",
		"nfs":          "service",
		"eventbus-api": "low-level",
		"iaas-api":     "low-level",
		"http":         "low-level",
	} {
		require.Equal(t, want, helpGroupFor(name).Key, name)
	}
}

// 最上位のヘルプは、1 つ下の階層だけをグループに分けて表示します。
func TestRootHelpListsTopLevelCommandsInGroups(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"--help"}, &stdout, &stderr), "stderr: %s", stderr.String())
	help := stdout.String()

	basic := strings.Index(help, "基本:")
	service := strings.Index(help, "サービス:")
	lowLevel := strings.Index(help, "低レベル API")
	require.NotEqual(t, -1, basic)
	require.Greater(t, service, basic, "サービスは基本の後に表示します")
	require.Greater(t, lowLevel, service, "低レベル API はサービスの後に表示します")

	// 高レベルコマンドはサービスに、低レベルコマンドは低レベル API に表示します
	eventbus := strings.Index(help, "\n  eventbus ")
	eventbusAPI := strings.Index(help, "\n  eventbus-api ")
	require.Greater(t, eventbus, service)
	require.Less(t, eventbus, lowLevel)
	require.Greater(t, eventbusAPI, lowLevel)

	// 下の階層のコマンドは展開しません
	require.NotContains(t, help, "iaas-api server")
	require.NotContains(t, help, "config list")
	// 一覧には要約だけを表示し、詳細は表示しません
	require.NotContains(t, help, "SAKURA_ACCESS_TOKEN")
	// 1 画面に収まる行数であることを確認します。サービスの追加で増える分の余裕を持たせています
	require.Less(t, strings.Count(help, "\n"), 150)
}

// 最上位以外のヘルプは、グループの見出しを引き継がず、1 つ下の階層と詳細を表示します。
func TestCommandHelpListsDirectChildrenWithDetail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"iaas-api", "--help"}, &stdout, &stderr), "stderr: %s", stderr.String())
	help := stdout.String()
	require.Contains(t, help, "Commands:")
	require.NotContains(t, help, "低レベル API")
	require.Contains(t, help, "iaas-api server ")
	require.NotContains(t, help, "iaas-api server find")
	// 一覧で省いた詳細は、そのコマンド自身のヘルプに表示します
	require.Contains(t, help, "SAKURA_ACCESS_TOKEN")
}

// apprun-dedicated-api のヘルプに SDK の内部型名が現れないことを確認します。
// 以前のヘルプに表示していた cluster.CreateParams のような表記を、全コマンドで禁止します。
func TestAppRunDedicatedHelpExcludesSDKTypeNames(t *testing.T) {
	parser, err := kong.New(newCLI(), kong.Name("skr"))
	require.NoError(t, err)
	var root *kong.Node
	for _, child := range parser.Model.Children {
		if child.Name == "apprun-dedicated-api" {
			root = child
		}
	}
	require.NotNil(t, root)

	sdkTypeName := regexp.MustCompile(`(cluster|version|autoscalinggroup|loadbalancer|certificate)\.[A-Z]`)
	checked := 0
	var check func(node *kong.Node)
	check = func(node *kong.Node) {
		texts := []string{node.Help}
		for _, flag := range node.Flags {
			texts = append(texts, flag.Help)
		}
		for _, text := range texts {
			require.NotContains(t, text, "Params", "help should not expose SDK type names: %s", text)
			require.NotRegexp(t, sdkTypeName, text, "help should not expose SDK type names: %s", text)
		}
		checked++
		for _, child := range node.Children {
			check(child)
		}
	}
	check(root)
	require.Greater(t, checked, 1)
}
