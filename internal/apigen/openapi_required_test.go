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
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// requiredDifferencesFromOpenAPI は、必須かどうかが OpenAPI の定義と異なることを意図しているフラグです。
// キーは "設定ファイル コマンド名 --フラグ名" で、値はその理由です。
// 設定が任意で OpenAPI が必須の項目は、未指定のときにゼロ値を API へ送るため、ここには登録しません。
var requiredDifferencesFromOpenAPI = map[string]string{
	"api/commands/iam-service-principal.json update-service-principal --description":                        "API では任意ですが、skr は名前と説明の両方を指定する更新として公開しています。",
	"api/commands/monitoring-suite-dashboard.json create-dashboard-project --description":                   "API では任意ですが、skr は説明を必須として公開しています。",
	"api/commands/kms-key.json schedule-key-destruction --pending-days":                                     "API では任意ですが、skr は削除までの猶予日数の明示を求めます。",
	"api/commands/monitoring-suite-notification-target.json create-alert-project-notification-target --url": "API では任意ですが、skr は通知先 URL を必須として公開しています。",
}

// TestConfigRequiredMatchesOpenAPI は、設定のフラグの required が、SDK に同梱された OpenAPI の定義の
// 必須の指定と一致することを確認します。必須の項目に required を付け忘れると、未指定のときに
// ゼロ値を API へ送ってしまうためです。
//
// 対象は、コマンド名が OpenAPI の operationId と対応し、フラグがリクエスト本文のプロパティまたは
// クエリパラメータと名前で対応する項目です。OpenAPI の定義が同梱されていないサービスと、
// 名前で対応が取れない項目は比較しません。
func TestConfigRequiredMatchesOpenAPI(t *testing.T) {
	root := filepath.Join("..", "..")
	configs, err := LoadProject(root)
	require.NoError(t, err)
	sdkAPIDir := sdkAPIDirectory(t, root)

	for key, reason := range requiredDifferencesFromOpenAPI {
		require.NotEmpty(t, strings.TrimSpace(reason), "requiredDifferencesFromOpenAPI の %q に理由がありません", key)
	}

	documents := make(map[string][]map[string]any)
	compared := 0
	usedDifferences := make(map[string]bool)
	var mismatches []string
	for _, project := range configs {
		for _, service := range sdkServices(project.Config) {
			if _, ok := documents[service]; !ok {
				documents[service] = loadOpenAPIDocuments(t, filepath.Join(sdkAPIDir, service, "openapi"))
			}
		}
		for _, operation := range project.Config.Operations {
			if operation.CommandName == "" {
				continue
			}
			var found *openAPIOperation
			for _, service := range sdkServices(project.Config) {
				for _, document := range documents[service] {
					if candidate := findOpenAPIOperation(document, operation.CommandName); candidate != nil {
						found = candidate
					}
				}
			}
			if found == nil {
				continue
			}
			for _, input := range operationFlags(operation) {
				required, ok := found.required(input.names)
				if !ok {
					continue
				}
				compared++
				if required == input.required {
					continue
				}
				key := fmt.Sprintf("%s %s --%s", project.Path, operation.CommandName, input.names[0])
				if _, allowed := requiredDifferencesFromOpenAPI[key]; allowed && input.required {
					usedDifferences[key] = true
					continue
				}
				mismatches = append(mismatches, fmt.Sprintf("%s: 設定の required=%t、OpenAPI の必須=%t", key, input.required, required))
			}
		}
	}
	require.NotZero(t, compared, "OpenAPI の定義と比較できたフラグがありません。SDK の定義の配置が変わっていないか確認してください")
	sort.Strings(mismatches)
	require.Empty(t, mismatches, "設定の required が OpenAPI の定義と一致しません。設定を直すか、意図した差であれば requiredDifferencesFromOpenAPI に理由を添えて登録してください")

	var unused []string
	for key := range requiredDifferencesFromOpenAPI {
		if !usedDifferences[key] {
			unused = append(unused, key)
		}
	}
	sort.Strings(unused)
	require.Empty(t, unused, "requiredDifferencesFromOpenAPI に、差がなくなった項目が残っています")
}

// sdkAPIDirectory は、go.mod が指定するバージョンの sacloud-sdk-go の api ディレクトリを返します。
func sdkAPIDirectory(t *testing.T, root string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/sacloud/sacloud-sdk-go")
	command.Dir = root
	output, err := command.Output()
	require.NoError(t, err, "sacloud-sdk-go のモジュールの場所を取得できません")
	directory := strings.TrimSpace(string(output))
	require.NotEmpty(t, directory)
	return filepath.Join(directory, "api")
}

var sdkServicePattern = regexp.MustCompile(`^github\.com/sacloud/sacloud-sdk-go/api/([^/]+)`)

// sdkServices は、設定が import する SDK のサービスのディレクトリ名を返します。
func sdkServices(config Config) []string {
	var services []string
	for _, importPath := range config.Imports {
		if match := sdkServicePattern.FindStringSubmatch(importPath); match != nil && !slices.Contains(services, match[1]) {
			services = append(services, match[1])
		}
	}
	sort.Strings(services)
	return services
}

// loadOpenAPIDocuments は、directory にある OpenAPI の定義 (JSON と YAML) をすべて読み込みます。
// ディレクトリがないサービスは、定義が同梱されていないものとして空の結果を返します。
func loadOpenAPIDocuments(t *testing.T, directory string) []map[string]any {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var documents []map[string]any
	for _, entry := range entries {
		extension := filepath.Ext(entry.Name())
		if entry.IsDir() || (extension != ".json" && extension != ".yaml" && extension != ".yml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, entry.Name())) // #nosec G304 -- SDK のモジュールに同梱された定義を読み込みます。
		require.NoError(t, err)
		var document map[string]any
		if extension == ".json" {
			require.NoError(t, json.Unmarshal(data, &document), "%s", entry.Name())
		} else {
			require.NoError(t, yaml.Unmarshal(data, &document), "%s", entry.Name())
		}
		documents = append(documents, document)
	}
	require.NotEmpty(t, documents, "%s に OpenAPI の定義がありません", directory)
	return documents
}

// openAPIOperation は、OpenAPI の 1 つの操作の入力です。名前は normalizeName で正規化しています。
type openAPIOperation struct {
	// query はクエリパラメータが必須かどうかです。
	query map[string]bool
	// body はリクエスト本文のプロパティが必須かどうかです。
	body map[string]bool
}

// required は、names のいずれかに対応する入力が必須かどうかを返します。
// リクエスト本文のプロパティを先に調べます。対応する入力がなければ false を返します。
func (o *openAPIOperation) required(names []string) (required, ok bool) {
	for _, source := range []map[string]bool{o.body, o.query} {
		for _, name := range names {
			if required, ok := source[normalizeName(name)]; ok {
				return required, true
			}
		}
	}
	return false, false
}

// normalizeName は、表記の違い (PlanId、plan-id、plan_id) を無視して比較するための名前を返します。
func normalizeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		}
		return -1
	}, name)
}

// findOpenAPIOperation は、operationId がコマンド名と対応する操作を探します。
func findOpenAPIOperation(document map[string]any, commandName string) *openAPIOperation {
	paths, _ := document["paths"].(map[string]any)
	for _, rawItem := range paths {
		item, _ := rawItem.(map[string]any)
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			operation, _ := item[method].(map[string]any)
			operationID, _ := operation["operationId"].(string)
			if operationID == "" || normalizeName(operationID) != normalizeName(commandName) {
				continue
			}
			result := &openAPIOperation{query: map[string]bool{}, body: map[string]bool{}}
			for _, source := range []any{item["parameters"], operation["parameters"]} {
				parameters, _ := source.([]any)
				for _, rawParameter := range parameters {
					parameter := resolveReference(document, rawParameter)
					name, _ := parameter["name"].(string)
					if in, _ := parameter["in"].(string); in != "query" || name == "" {
						continue
					}
					required, _ := parameter["required"].(bool)
					result.query[normalizeName(name)] = required
				}
			}
			result.body = requestBodyProperties(document, operation)
			return result
		}
	}
	return nil
}

// requestBodyProperties は、リクエスト本文のプロパティが必須かどうかを返します。
// 本文が 1 つのオブジェクトを包むだけの形 ({"Key": {...}}) は、包まれたオブジェクトのプロパティを返します。
func requestBodyProperties(document map[string]any, operation map[string]any) map[string]bool {
	body := resolveReference(document, operation["requestBody"])
	content, _ := body["content"].(map[string]any)
	mediaTypes := make([]string, 0, len(content))
	for mediaType := range content {
		mediaTypes = append(mediaTypes, mediaType)
	}
	sort.Strings(mediaTypes)
	if slices.Contains(mediaTypes, "application/json") {
		mediaTypes = []string{"application/json"}
	}
	if len(mediaTypes) == 0 {
		return map[string]bool{}
	}
	media, _ := content[mediaTypes[0]].(map[string]any)
	properties, schemas := schemaProperties(document, media["schema"])
	if len(properties) == 1 {
		for name := range properties {
			if inner, _ := schemaProperties(document, schemas[name]); len(inner) > 0 {
				return inner
			}
		}
	}
	return properties
}

// schemaProperties は、スキーマのプロパティが必須かどうかと、各プロパティのスキーマを返します。
// allOf で合成したスキーマは、すべての要素を合わせます。名前は normalizeName で正規化します。
func schemaProperties(document map[string]any, rawSchema any) (required map[string]bool, schemas map[string]any) {
	required = map[string]bool{}
	schemas = map[string]any{}
	var collect func(rawSchema any, depth int)
	collect = func(rawSchema any, depth int) {
		schema := resolveReference(document, rawSchema)
		if schema == nil || depth > 8 {
			return
		}
		properties, _ := schema["properties"].(map[string]any)
		for name, property := range properties {
			if _, ok := required[normalizeName(name)]; !ok {
				required[normalizeName(name)] = false
			}
			schemas[normalizeName(name)] = property
		}
		requiredNames, _ := schema["required"].([]any)
		for _, rawName := range requiredNames {
			if name, ok := rawName.(string); ok {
				required[normalizeName(name)] = true
			}
		}
		elements, _ := schema["allOf"].([]any)
		for _, element := range elements {
			collect(element, depth+1)
		}
	}
	collect(rawSchema, 0)
	return required, schemas
}

// resolveReference は、定義内の $ref をたどった結果を返します。
func resolveReference(document map[string]any, value any) map[string]any {
	for range 16 {
		object, _ := value.(map[string]any)
		reference, _ := object["$ref"].(string)
		if reference == "" {
			return object
		}
		if !strings.HasPrefix(reference, "#/") {
			return nil
		}
		value = document
		for _, part := range strings.Split(strings.TrimPrefix(reference, "#/"), "/") {
			part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
			object, _ := value.(map[string]any)
			value = object[part]
		}
	}
	return nil
}

// configFlag は、必須かどうかを比較する設定のフラグです。names の先頭はフラグ名です。
type configFlag struct {
	names    []string
	required bool
}

// operationFlags は、操作が公開するフラグを返します。位置引数は常に必須なので対象にしません。
func operationFlags(operation Operation) []configFlag {
	var flags []configFlag
	for _, argument := range operation.Arguments {
		if argument.Flag {
			flags = append(flags, configFlag{names: []string{argument.Name, argument.Field}, required: argument.Required})
		}
	}
	for _, flag := range operation.Flags {
		flags = append(flags, configFlag{names: []string{flag.Name, flag.Field}, required: flag.Required})
	}
	return flags
}
