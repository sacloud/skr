// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package core

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// unknownFields は、input の JSON にあって decoded に取り込まれなかったフィールドの経路を返します。
//
// 通常の構造体は、標準のデコーダーが型にないフィールドを拒否できます。
// 独自の JSON デコードを実装する型 (ogen が生成する SDK の型など) は、型にないフィールドを読み飛ばします。
// この関数は decoded の型をたどり、独自のデコードを実装する値を見つけると、その値を JSON に書き出し直して
// 入力と比べます。読み飛ばされたフィールドは書き出した結果に現れないため、入力にだけあるフィールドを報告します。
// 値が null のフィールドは、省略と区別できないため報告しません。
func unknownFields(input []byte, decoded any) ([]string, error) {
	var raw any
	if err := json.Unmarshal(input, &raw); err != nil {
		return nil, err
	}
	var unknown []string
	if err := walkUnknownFields("", raw, reflect.ValueOf(decoded), &unknown); err != nil {
		return nil, err
	}
	sort.Strings(unknown)
	return unknown, nil
}

var (
	jsonMarshalerType   = reflect.TypeFor[json.Marshaler]()
	jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()
)

// walkUnknownFields は、入力の JSON と Go の値を並べてたどります。
func walkUnknownFields(path string, raw any, value reflect.Value, unknown *[]string) error {
	for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
		if value.IsNil() {
			return nil
		}
		if customJSON(value.Type()) {
			return compareWithEncoded(path, raw, value.Interface(), unknown)
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return nil
	}
	if !value.CanAddr() {
		// マップの値などはアドレスを取れないため、複製してポインター経由のメソッドも調べます
		addressable := reflect.New(value.Type()).Elem()
		addressable.Set(value)
		value = addressable
	}
	if customJSON(value.Addr().Type()) {
		return compareWithEncoded(path, raw, value.Addr().Interface(), unknown)
	}
	switch value.Kind() {
	case reflect.Struct:
		object, ok := raw.(map[string]any)
		if !ok {
			return nil
		}
		// デコードだけを独自に実装する構造体は、標準のデコーダーの検査が内側まで届きません。
		// 型のフィールドと照合して、対応するフィールドのないキーを集めます
		unmarshalOnly := value.Addr().Type().Implements(jsonUnmarshalerType)
		for key, child := range object {
			field, ok := structField(value, key)
			if !ok {
				// それ以外の構造体では、型にないキーを標準のデコーダーが拒否します
				if unmarshalOnly {
					*unknown = append(*unknown, joinPath(path, key))
				}
				continue
			}
			if err := walkUnknownFields(joinPath(path, key), child, field, unknown); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		list, ok := raw.([]any)
		if !ok || len(list) != value.Len() {
			return nil
		}
		for i := range list {
			if err := walkUnknownFields(path+"["+strconv.Itoa(i)+"]", list[i], value.Index(i), unknown); err != nil {
				return err
			}
		}
	case reflect.Map:
		object, ok := raw.(map[string]any)
		if !ok || value.Type().Key().Kind() != reflect.String {
			return nil
		}
		for key, child := range object {
			element := value.MapIndex(reflect.ValueOf(key).Convert(value.Type().Key()))
			if element.IsValid() {
				if err := walkUnknownFields(joinPath(path, key), child, element, unknown); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// customJSON は、型が JSON のデコードと書き出しの両方を独自に実装しているかを返します。
func customJSON(t reflect.Type) bool {
	return t.Implements(jsonUnmarshalerType) && t.Implements(jsonMarshalerType)
}

// structField は、JSON のキーに対応する構造体のフィールドを返します。
// 標準のデコーダーと同じく、json タグの名前を優先し、大文字と小文字を区別しません。
func structField(value reflect.Value, key string) (reflect.Value, bool) {
	t := value.Type()
	for i := range t.NumField() {
		field := t.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if field.Anonymous && name == "" {
			embedded := value.Field(i)
			for embedded.Kind() == reflect.Pointer && !embedded.IsNil() {
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct {
				if found, ok := structField(embedded, key); ok {
					return found, true
				}
			}
			continue
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		if strings.EqualFold(name, key) {
			return value.Field(i), true
		}
	}
	return reflect.Value{}, false
}

// compareWithEncoded は、decoded を JSON に書き出し直し、入力にだけあるフィールドを集めます。
func compareWithEncoded(path string, raw any, decoded any, unknown *[]string) error {
	output, err := json.Marshal(decoded)
	if err != nil {
		return fmt.Errorf("encode decoded request: %w", err)
	}
	var encoded any
	if err := json.Unmarshal(output, &encoded); err != nil {
		return err
	}
	collectUnknownFields(path, raw, encoded, unknown)
	return nil
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func collectUnknownFields(path string, in, out any, unknown *[]string) {
	switch in := in.(type) {
	case map[string]any:
		out, ok := out.(map[string]any)
		if !ok {
			return
		}
		for key, value := range in {
			if value == nil {
				continue
			}
			child := joinPath(path, key)
			outValue, ok := out[key]
			if !ok {
				*unknown = append(*unknown, child)
				continue
			}
			collectUnknownFields(child, value, outValue, unknown)
		}
	case []any:
		out, ok := out.([]any)
		if !ok || len(in) != len(out) {
			return
		}
		for i := range in {
			collectUnknownFields(path+"["+strconv.Itoa(i)+"]", in[i], out[i], unknown)
		}
	}
}
