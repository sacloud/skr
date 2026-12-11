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

package apigen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// newProjectRoot は、設定ファイルと生成先のディレクトリを持つ一時的なリポジトリルートを作ります。
func newProjectRoot(t *testing.T, configs map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{ConfigDir, "internal/cli", "internal/iaas/exampleapi", "internal/exampleapi"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o750))
	}
	for name, content := range configs {
		require.NoError(t, os.WriteFile(filepath.Join(root, filepath.FromSlash(ConfigDir), name), []byte(content), 0o600))
	}
	return root
}

// sampleOgenProjectConfigJSON は Ogen 系 API の最小の設定を返します。
func sampleOgenProjectConfigJSON(prefix, wiring string) string {
	return `{
  "package": "exampleapi",
  "resource": "Example",
  "command_prefix": "` + prefix + `",
  "imports": {},
  ` + wiring + `
  "operations": [
    {
      "name": "List",
      "command_name": "list",
      "help": "一覧を取得します。",
      "method": "List"
    }
  ]
}`
}

func TestLoadProjectDerivesModeAndOutput(t *testing.T) {
	root := newProjectRoot(t, map[string]string{
		"iaas-example.json":  sampleWiringConfigJSON("IaaSAPI.Example", "example.New"),
		"example-thing.json": sampleOgenProjectConfigJSON("Thing", `"wiring_target": "ExampleAPI.Thing", "sdk_factory": "exampleapi.NewThingAPI",`),
	})

	configs, err := LoadProject(root)
	require.NoError(t, err)
	require.Len(t, configs, 2)

	require.Equal(t, "api/commands/example-thing.json", configs[0].Path)
	require.Equal(t, ModeOgen, configs[0].Mode)
	require.Equal(t, "internal/exampleapi/example_thing_api_generated.go", configs[0].Output)

	require.Equal(t, "api/commands/iaas-example.json", configs[1].Path)
	require.Equal(t, ModeIaaS, configs[1].Mode)
	require.Equal(t, "internal/iaas/exampleapi/iaas_example_api_generated.go", configs[1].Output)
}

func TestLoadProjectRejectsInvalidProjects(t *testing.T) {
	t.Run("no configs", func(t *testing.T) {
		_, err := LoadProject(newProjectRoot(t, nil))
		require.ErrorContains(t, err, "no generator configs are found")
	})
	t.Run("missing wiring", func(t *testing.T) {
		root := newProjectRoot(t, map[string]string{"example-thing.json": sampleOgenProjectConfigJSON("Thing", "")})
		_, err := LoadProject(root)
		require.ErrorContains(t, err, `config "api/commands/example-thing.json": wiring_target is required`)
		require.ErrorContains(t, err, `"wiring": "handwritten"`)
	})
	t.Run("invalid config names the file", func(t *testing.T) {
		root := newProjectRoot(t, map[string]string{"example-thing.json": `{"unknown": true}`})
		_, err := LoadProject(root)
		require.ErrorContains(t, err, `config "api/commands/example-thing.json"`)
	})
	t.Run("broken JSON", func(t *testing.T) {
		root := newProjectRoot(t, map[string]string{"example-thing.json": `{`})
		_, err := LoadProject(root)
		require.ErrorContains(t, err, `config "api/commands/example-thing.json": decode generator config`)
	})
}

func TestGenerateProjectGroupsWiringByTargetRoot(t *testing.T) {
	root := newProjectRoot(t, map[string]string{
		"iaas-example.json":   sampleWiringConfigJSON("IaaSAPI.Example", "example.New"),
		"example-thing.json":  sampleOgenProjectConfigJSON("Thing", `"wiring_target": "ExampleAPI.Thing", "sdk_factory": "exampleapi.NewThingAPI",`),
		"example-other.json":  sampleOgenProjectConfigJSON("Other", `"wiring_target": "ExampleAPI.Other", "sdk_factory": "exampleapi.NewOtherAPI",`),
		"example-manual.json": sampleOgenProjectConfigJSON("Manual", `"wiring": "handwritten",`),
	})

	outputs, err := GenerateProject(root)
	require.NoError(t, err)
	require.Equal(t, []string{
		"internal/cli/exampleapi_wiring_generated.go",
		"internal/cli/iaasapi_wiring_generated.go",
		"internal/exampleapi/example_manual_api_generated.go",
		"internal/exampleapi/example_other_api_generated.go",
		"internal/exampleapi/example_thing_api_generated.go",
		"internal/iaas/exampleapi/iaas_example_api_generated.go",
	}, sortedKeys(outputs))

	wiring := string(outputs["internal/cli/exampleapi_wiring_generated.go"])
	require.Contains(t, wiring, "func (c *cli) initExampleAPI() {")
	require.Contains(t, wiring, "//   api/commands/example-other.json\n//   api/commands/example-thing.json\n")
	require.NotContains(t, wiring, "example-manual.json")
}

func TestGenerateProjectRejectsMixedModesInOneWiringRoot(t *testing.T) {
	root := newProjectRoot(t, map[string]string{
		"iaas-example.json":  sampleWiringConfigJSON("ExampleAPI.Example", "example.New"),
		"example-thing.json": sampleOgenProjectConfigJSON("Thing", `"wiring_target": "ExampleAPI.Thing", "sdk_factory": "exampleapi.NewThingAPI",`),
	})
	_, err := GenerateProject(root)
	require.ErrorContains(t, err, `wiring_target root "ExampleAPI" mixes IaaS and Ogen configs`)
}

func TestWriteProjectWritesOutputsAndRemovesStaleFiles(t *testing.T) {
	root := newProjectRoot(t, map[string]string{
		"example-thing.json": sampleOgenProjectConfigJSON("Thing", `"wiring_target": "ExampleAPI.Thing", "sdk_factory": "exampleapi.NewThingAPI",`),
	})
	staleCommand := filepath.Join(root, "internal", "exampleapi", "old_name_api_generated.go")
	staleWiring := filepath.Join(root, "internal", "cli", "old_wiring_generated.go")
	handwritten := filepath.Join(root, "internal", "exampleapi", "commands.go")
	for _, name := range []string{staleCommand, staleWiring, handwritten} {
		require.NoError(t, os.WriteFile(name, []byte("package stale\n"), 0o600))
	}

	require.NoError(t, WriteProject(root))

	written, err := os.ReadFile(filepath.Join(root, "internal", "exampleapi", "example_thing_api_generated.go")) // #nosec G304 -- テストが作成した一時ディレクトリです。
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(written), "// Code generated by internal/apigen; DO NOT EDIT."))
	require.FileExists(t, filepath.Join(root, "internal", "cli", "exampleapi_wiring_generated.go"))
	require.NoFileExists(t, staleCommand)
	require.NoFileExists(t, staleWiring)
	require.FileExists(t, handwritten)

	// 2 回目の生成でも結果は変わりません
	outputs, err := GenerateProject(root)
	require.NoError(t, err)
	stale, err := StaleGeneratedFiles(root, outputs)
	require.NoError(t, err)
	require.Empty(t, stale)
}
