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

package secretmanager

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	v1 "github.com/sacloud/sacloud-sdk-go/api/secretmanager/apis/v1"
)

// Unveiler はシークレットの値を取得する API です。
type Unveiler interface {
	Unveil(ctx context.Context, vaultID string, name string, version *int) (*v1.UnveilResponse, error)
}

// EnvVar は環境変数 1 件分の名前と値です。
type EnvVar struct {
	Name  string
	Value string
}

var (
	envNameInvalidChars = regexp.MustCompile(`[^A-Za-z0-9_]`)
	envNamePattern      = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
)

// envName は prefix と key を連結し、英数字とアンダースコア以外の文字を
// アンダースコアへ置き換えて大文字にした環境変数名を返します。
func envName(prefix, key string) (string, error) {
	name := strings.ToUpper(envNameInvalidChars.ReplaceAllString(prefix+key, "_"))
	if !envNamePattern.MatchString(name) {
		return "", fmt.Errorf("環境変数名 %q は使用できません。数字で始まる名前は prefix で回避してください", name)
	}
	return name, nil
}

// ResolveEnv は specs の順にシークレットを取得し、環境変数の一覧へ変換します。
// 結果は環境変数名の昇順です。複数の指定が同じ環境変数名になる場合はエラーにします。
// エラーメッセージにはシークレットの値を含めません。
func ResolveEnv(ctx context.Context, api Unveiler, vaultID string, specs []SecretSpec) ([]EnvVar, error) {
	values := make(map[string]string)
	set := func(secretName, prefix, key, value string) error {
		name, err := envName(prefix, key)
		if err != nil {
			return fmt.Errorf("シークレット %q: %w", secretName, err)
		}
		if _, exists := values[name]; exists {
			return fmt.Errorf("シークレット %q: 環境変数名 %s が重複しています。prefix で区別してください", secretName, name)
		}
		if strings.ContainsRune(value, 0) {
			return fmt.Errorf("シークレット %q: 環境変数 %s の値に NUL 文字が含まれています", secretName, name)
		}
		values[name] = value
		return nil
	}
	for _, spec := range specs {
		result, err := api.Unveil(ctx, vaultID, spec.Name, spec.Version)
		if err != nil {
			return nil, fmt.Errorf("シークレット %q の取得に失敗しました: %w", spec.Name, err)
		}
		if result == nil {
			return nil, fmt.Errorf("シークレット %q の取得結果が空です", spec.Name)
		}
		if !spec.JSON {
			if err := set(spec.Name, spec.Prefix, spec.Name, result.Value); err != nil {
				return nil, err
			}
			continue
		}
		object, err := decodeJSONObject(result.Value)
		if err != nil {
			return nil, fmt.Errorf("シークレット %q: %w", spec.Name, err)
		}
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := set(spec.Name, spec.Prefix, key, object[key]); err != nil {
				return nil, err
			}
		}
	}
	envs := make([]EnvVar, 0, len(values))
	for name, value := range values {
		envs = append(envs, EnvVar{Name: name, Value: value})
	}
	sort.Slice(envs, func(i, j int) bool { return envs[i].Name < envs[j].Name })
	return envs, nil
}

// decodeJSONObject はシークレットの値を JSON オブジェクトとして解析し、
// キーごとの値を文字列で返します。値は文字列、数値、真偽値を受け付けます。
// 数値は JSON の表記のまま文字列にします。エラーメッセージには値を含めません。
func decodeJSONObject(text string) (map[string]string, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil || raw == nil {
		return nil, fmt.Errorf("値を JSON オブジェクトとして解析できません")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("値の JSON オブジェクトの後ろに余分なデータがあります")
	}
	object := make(map[string]string, len(raw))
	for key, value := range raw {
		switch typed := value.(type) {
		case string:
			object[key] = typed
		case json.Number:
			object[key] = typed.String()
		case bool:
			if typed {
				object[key] = "true"
			} else {
				object[key] = "false"
			}
		default:
			return nil, fmt.Errorf("JSON のキー %q の値が文字列、数値、真偽値のいずれでもありません", key)
		}
	}
	return object, nil
}

// shellQuote は値を POSIX シェルの単一引用符で囲みます。
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// WriteExport は envs を POSIX シェルの export 文として出力します。
func WriteExport(w io.Writer, envs []EnvVar) error {
	var buffer bytes.Buffer
	for _, env := range envs {
		fmt.Fprintf(&buffer, "export %s=%s\n", env.Name, shellQuote(env.Value))
	}
	_, err := w.Write(buffer.Bytes())
	return err
}

// MergeEnviron は base (KEY=VALUE 形式) に envs を重ねた環境変数の一覧を返します。
// base にある同名の環境変数は envs の値で置き換えます。
func MergeEnviron(base []string, envs []EnvVar) []string {
	override := make(map[string]struct{}, len(envs))
	for _, env := range envs {
		override[env.Name] = struct{}{}
	}
	merged := make([]string, 0, len(base)+len(envs))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := override[name]; replaced {
			continue
		}
		merged = append(merged, entry)
	}
	for _, env := range envs {
		merged = append(merged, env.Name+"="+env.Value)
	}
	return merged
}
