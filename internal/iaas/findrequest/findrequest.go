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

// Package findrequest は、API の検索条件 (Filter、Sort、Include、Exclude) を JSON のまま受け付ける
// IaaS の Find で共有するリクエスト型です。
// 検索条件を個別の項目 (Names など) に限定する Find は対象外で、各リソースの package が独自の型を持ちます。
package findrequest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
)

// Request は、ゾーンを指定しない Find のリクエストです。
type Request struct {
	Count   int
	From    int
	Sort    search.SortKeys
	Filter  map[string]any
	Include []string
	Exclude []string
}

// UnmarshalJSON は、Filter の数値を桁落ちさせずに json.Number として読み込みます。
func (request *Request) UnmarshalJSON(data []byte) error {
	type findRequestAlias Request
	var decoded struct {
		*findRequestAlias
		Filter json.RawMessage `json:"Filter"`
	}
	decoded.findRequestAlias = (*findRequestAlias)(request)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	return decodeFilter(decoded.Filter, &request.Filter)
}

// FindCondition は、API に渡す検索条件を組み立てます。
func (request *Request) FindCondition() *iaas.FindCondition {
	condition := &iaas.FindCondition{
		Count:   request.Count,
		From:    request.From,
		Include: request.Include,
		Exclude: request.Exclude,
	}
	if len(request.Filter) > 0 {
		condition.Filter = make(search.Filter, len(request.Filter))
		for key, value := range request.Filter {
			filter := filterKey(key)
			condition.Filter[filter] = filterValue(filter, value)
		}
	}
	condition.Sort = request.Sort
	return condition
}

// ZoneRequest は、対象ゾーンを指定する Find のリクエストです。
// Zone 以外の項目と扱いは Request と同じです。
type ZoneRequest struct {
	Zone    string
	Count   int
	From    int
	Sort    search.SortKeys
	Filter  map[string]any
	Include []string
	Exclude []string
}

// UnmarshalJSON は、Filter の数値を桁落ちさせずに json.Number として読み込みます。
func (request *ZoneRequest) UnmarshalJSON(data []byte) error {
	type findRequestAlias ZoneRequest
	var decoded struct {
		*findRequestAlias
		Filter json.RawMessage `json:"Filter"`
	}
	decoded.findRequestAlias = (*findRequestAlias)(request)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	return decodeFilter(decoded.Filter, &request.Filter)
}

// FindCondition は、API に渡す検索条件を組み立てます。Zone は検索条件に含めません。
func (request *ZoneRequest) FindCondition() *iaas.FindCondition {
	return (&Request{
		Count:   request.Count,
		From:    request.From,
		Sort:    request.Sort,
		Filter:  request.Filter,
		Include: request.Include,
		Exclude: request.Exclude,
	}).FindCondition()
}

// decodeFilter は、Filter の JSON を数値の表記を保ったまま読み込みます。
// 省略または null の場合は filter を変更しません。
func decodeFilter(data json.RawMessage, filter *map[string]any) error {
	if len(data) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(filter); err != nil {
		return fmt.Errorf("decode Filter: %w", err)
	}
	return nil
}

// filterKey は、キー末尾の比較演算子 (>=、<=、>、<) を検索キーの演算子に分けます。
func filterKey(value string) search.FilterKey {
	for _, operator := range []search.ComparisonOperator{
		search.OpGreaterEqual,
		search.OpLessEqual,
		search.OpGreaterThan,
		search.OpLessThan,
	} {
		if name, ok := strings.CutSuffix(value, string(operator)); ok {
			return search.KeyWithOp(name, operator)
		}
	}
	return search.Key(value)
}

// filterValue は、文字列を部分一致、配列を OR 条件に変換します。比較演算子付きのキーの値は変換しません。
func filterValue(key search.FilterKey, value any) any {
	if key.Op != search.OpEqual {
		return normalizeFilterNumbers(value)
	}
	switch value := value.(type) {
	case string:
		return search.AndEqual(value)
	case []any:
		values := make([]any, len(value))
		for i, item := range value {
			values[i] = normalizeFilterNumbers(item)
		}
		return search.OrEqual(values...)
	case []string:
		values := make([]any, len(value))
		for i, item := range value {
			values[i] = item
		}
		return search.OrEqual(values...)
	default:
		return search.OrEqual(normalizeFilterNumbers(value))
	}
}

// normalizeFilterNumbers は、json.Number を API に送る文字列表記へ置き換えます。
func normalizeFilterNumbers(value any) any {
	switch value := value.(type) {
	case json.Number:
		return value.String()
	case []any:
		values := make([]any, len(value))
		for i, item := range value {
			values[i] = normalizeFilterNumbers(item)
		}
		return values
	case map[string]any:
		values := make(map[string]any, len(value))
		for key, item := range value {
			values[key] = normalizeFilterNumbers(item)
		}
		return values
	default:
		return value
	}
}
