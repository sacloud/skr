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

// Package secretmanager はシークレットマネージャーの高レベルコマンド
// (skr secretmanager) を提供します。
package secretmanager

import (
	"fmt"
	"strconv"

	"github.com/sacloud/skr/internal/textjson"
)

// secretSpecFields は --secret の簡易表記 (ADR 0078) で指定できるキーです。
var secretSpecFields = []textjson.Field{
	{Name: "name", Required: true},
	{Name: "version"},
	{Name: "json"},
	{Name: "prefix"},
}

// SecretSpec は --secret 1 回分の指定です。
type SecretSpec struct {
	// Name は取得するシークレット名です。
	Name string
	// Version は取得するバージョン番号です。nil の場合は最新バージョンを取得します。
	Version *int
	// JSON が true の場合は、値を JSON オブジェクトとして解析し、キーごとに環境変数へ展開します。
	JSON bool
	// Prefix は環境変数名の先頭に付ける文字列です。
	Prefix string
}

// ParseSecretSpec は --secret の値を解析します。
// エラーメッセージには入力の値を含めません。
func ParseSecretSpec(text string) (SecretSpec, error) {
	fields, err := textjson.Parse(text, secretSpecFields)
	if err != nil {
		return SecretSpec{}, fmt.Errorf("--secret: %w", err)
	}
	spec := SecretSpec{
		Name:   fields.Get("name"),
		Prefix: fields.Get("prefix"),
	}
	if fields.Has("version") {
		version, err := strconv.Atoi(fields.Get("version"))
		if err != nil || version < 1 {
			return SecretSpec{}, fmt.Errorf("--secret: version は 1 以上の整数で指定してください")
		}
		spec.Version = &version
	}
	if fields.Has("json") {
		switch fields.Get("json") {
		case "true":
			spec.JSON = true
		case "false":
		default:
			return SecretSpec{}, fmt.Errorf("--secret: json は true または false で指定してください")
		}
	}
	return spec, nil
}

// ParseSecretSpecs は反復指定された --secret を指定順に解析します。
func ParseSecretSpecs(texts []string) ([]SecretSpec, error) {
	if len(texts) == 0 {
		return nil, fmt.Errorf("--secret を 1 つ以上指定してください")
	}
	specs := make([]SecretSpec, 0, len(texts))
	for _, text := range texts {
		spec, err := ParseSecretSpec(text)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}
	return specs, nil
}
