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
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ConfigDir は、リポジトリルートから見た生成設定の配置先です。
const ConfigDir = "api/commands"

// 生成ファイル名の接尾辞です。この接尾辞を持つファイルは生成器だけが出力します。
const (
	commandGeneratedSuffix = "_api_generated.go"
	wiringGeneratedSuffix  = "_wiring_generated.go"
)

// ProjectConfig は、リポジトリ内の 1 つの生成設定と、そこから規約で決まる生成先を表します。
type ProjectConfig struct {
	// Path はリポジトリルートからの設定ファイルのパスです (例: "api/commands/kms-key.json")。
	Path   string
	Mode   Mode
	Config Config
	// Output はリポジトリルートからのコマンド生成先です。
	Output string
}

// LoadProject は root (リポジトリルート) の ConfigDir にあるすべての設定を読み込みます。
// 生成器のモードと生成先は設定から規約で決まり、設定ごとの指定や一覧への登録は不要です。
//
//   - モード: command_prefix を持つ設定は Ogen 系 API、持たない設定は IaaS API です。
//   - コマンドの生成先: コマンド package のディレクトリに、設定ファイル名の "-" を "_" に
//     置き換えた名前で出力します (api/commands/kms-key.json → internal/kmsapi/kms_key_api_generated.go)。
//   - 配線の生成先: wiring_target の最初の要素を小文字にした名前で internal/cli に出力します
//     (KmsAPI.Key → internal/cli/kmsapi_wiring_generated.go)。
func LoadProject(root string) ([]ProjectConfig, error) {
	paths, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(ConfigDir), "*.json"))
	if err != nil {
		return nil, fmt.Errorf("list generator configs: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no generator configs are found in %s", filepath.Join(root, filepath.FromSlash(ConfigDir)))
	}
	sort.Strings(paths)
	configs := make([]ProjectConfig, 0, len(paths))
	for _, configPath := range paths {
		name := filepath.Base(configPath)
		relative := path.Join(ConfigDir, name)
		data, err := os.ReadFile(configPath) // #nosec G304 -- リポジトリ内の生成設定を読み込みます。
		if err != nil {
			return nil, fmt.Errorf("read config %q: %w", relative, err)
		}
		mode, err := detectMode(data)
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", relative, err)
		}
		config, err := DecodeConfig(data, mode)
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", relative, err)
		}
		if config.Wiring != "handwritten" && config.WiringTarget == "" {
			return nil, fmt.Errorf("config %q: wiring_target is required; set \"wiring\": \"handwritten\" to write the wiring by hand", relative)
		}
		configs = append(configs, ProjectConfig{
			Path:   relative,
			Mode:   mode,
			Config: config,
			Output: commandOutputPath(config.Package, mode, name),
		})
	}
	return configs, nil
}

// detectMode は設定の command_prefix の有無から生成器のモードを決めます。
func detectMode(data []byte) (Mode, error) {
	var probe struct {
		CommandPrefix string `json:"command_prefix"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return 0, fmt.Errorf("decode generator config: %w", err)
	}
	if probe.CommandPrefix != "" {
		return ModeOgen, nil
	}
	return ModeIaaS, nil
}

// commandOutputPath はコマンド生成先のパスを、コマンド package と設定ファイル名から導出します。
func commandOutputPath(pkg string, mode Mode, configName string) string {
	base := strings.ReplaceAll(strings.TrimSuffix(configName, ".json"), "-", "_")
	return path.Join(strings.TrimPrefix(commandPackagePath(pkg, mode), "github.com/sacloud/skr/"), base+commandGeneratedSuffix)
}

// wiringOutputPath は配線生成先のパスを、wiring_target の最初の要素から導出します。
func wiringOutputPath(root string) string {
	return path.Join("internal/cli", strings.ToLower(root)+wiringGeneratedSuffix)
}

// GenerateProject は root のすべての設定から、コマンドと配線の生成結果を返します。
// 戻り値のキーはリポジトリルートからの生成先のパスです。
func GenerateProject(root string) (map[string][]byte, error) {
	configs, err := LoadProject(root)
	if err != nil {
		return nil, err
	}
	outputs := make(map[string][]byte, len(configs))
	sources := make(map[string]string, len(configs))
	type wiringGroup struct {
		mode   Mode
		inputs []wiringInput
	}
	groups := make(map[string]*wiringGroup)
	var groupOrder []string
	for _, entry := range configs {
		if previous, ok := sources[entry.Output]; ok {
			return nil, fmt.Errorf("config %q and %q generate the same file %s", previous, entry.Path, entry.Output)
		}
		source, err := Generate(entry.Config, entry.Mode)
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", entry.Path, err)
		}
		outputs[entry.Output] = source
		sources[entry.Output] = entry.Path

		if entry.Config.Wiring == "handwritten" {
			continue
		}
		targetRoot, _, _ := strings.Cut(entry.Config.WiringTarget, ".")
		group, ok := groups[targetRoot]
		if !ok {
			group = &wiringGroup{mode: entry.Mode}
			groups[targetRoot] = group
			groupOrder = append(groupOrder, targetRoot)
		}
		if group.mode != entry.Mode {
			return nil, fmt.Errorf("config %q: wiring_target root %q mixes IaaS and Ogen configs", entry.Path, targetRoot)
		}
		group.inputs = append(group.inputs, wiringInput{Path: entry.Path, Config: entry.Config})
	}
	for _, targetRoot := range groupOrder {
		group := groups[targetRoot]
		source, err := generateWiring(group.inputs, group.mode)
		if err != nil {
			return nil, err
		}
		output := wiringOutputPath(targetRoot)
		if previous, ok := sources[output]; ok {
			return nil, fmt.Errorf("wiring_target root %q and %q generate the same file %s", previous, targetRoot, output)
		}
		outputs[output] = source
		sources[output] = targetRoot
	}
	return outputs, nil
}

// WriteProject は root のすべての設定からコマンドと配線を生成して書き込み、
// どの設定にも対応しなくなった生成ファイルを削除します。
func WriteProject(root string) error {
	outputs, err := GenerateProject(root)
	if err != nil {
		return err
	}
	for _, output := range sortedKeys(outputs) {
		target := filepath.Join(root, filepath.FromSlash(output))
		if err := os.WriteFile(target, outputs[output], 0o644); err != nil { // #nosec G306 G703 -- 生成した Go ソースは秘密情報を含まず、読み取り可能である必要があります。
			return fmt.Errorf("write generated Go file %q: %w", output, err)
		}
	}
	stale, err := StaleGeneratedFiles(root, outputs)
	if err != nil {
		return err
	}
	for _, name := range stale {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			return fmt.Errorf("remove stale generated file %q: %w", name, err)
		}
	}
	return nil
}

// StaleGeneratedFiles は、生成ファイルの接尾辞を持つのに outputs に含まれないファイルを返します。
// 設定の削除や改名で取り残された生成ファイルを検出します。
func StaleGeneratedFiles(root string, outputs map[string][]byte) ([]string, error) {
	var stale []string
	internal := filepath.Join(root, "internal")
	err := filepath.WalkDir(internal, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.HasSuffix(name, commandGeneratedSuffix) && !strings.HasSuffix(name, wiringGeneratedSuffix) {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if _, ok := outputs[relative]; !ok {
			stale = append(stale, relative)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list generated files: %w", err)
	}
	sort.Strings(stale)
	return stale, nil
}

func sortedKeys(values map[string][]byte) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
