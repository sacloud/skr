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

package dnsapi

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/textjson"
)

// recordSpec は --record フラグの key=value 形式の仕様です。
var recordSpec = []textjson.Field{
	{Name: "name", Required: true},
	{Name: "type", Required: true},
	{Name: "rdata", Required: true},
	{Name: "ttl", Required: true},
}

// parseDNSRecords は --record フラグの反復入力を DNS レコード一覧に変換します。
// 入力が nil の場合は nil を返し、未指定であることを保持します。
func parseDNSRecords(inputs []string) (iaas.DNSRecords, error) {
	if inputs == nil {
		return nil, nil
	}
	result := make(iaas.DNSRecords, 0, len(inputs))
	for i, input := range inputs {
		record, err := parseDNSRecord(input)
		if err != nil {
			return nil, fmt.Errorf("--record %d: %w", i+1, err)
		}
		result = append(result, &record)
	}
	return result, nil
}

// parseDNSRecord は 1 件の key=value 入力を DNS レコードに変換します。
func parseDNSRecord(input string) (iaas.DNSRecord, error) {
	fields, err := textjson.Parse(input, recordSpec)
	if err != nil {
		return iaas.DNSRecord{}, err
	}
	name := fields.Get("name")
	typeValue := fields.Get("type")
	rdata := fields.Get("rdata")
	ttlText := fields.Get("ttl")

	if !slices.Contains(types.DNSRecordTypeStrings, typeValue) {
		return iaas.DNSRecord{}, fmt.Errorf(
			"type %q は対応していません。指定可能な値: %s", typeValue, joinRecordTypes())
	}
	ttl, err := strconv.Atoi(ttlText)
	if err != nil || ttl < 0 {
		return iaas.DNSRecord{}, fmt.Errorf("ttl は 0 以上の整数で指定してください: %q", ttlText)
	}
	return iaas.DNSRecord{
		Name:  name,
		Type:  types.EDNSRecordType(typeValue),
		RData: rdata,
		TTL:   ttl,
	}, nil
}

// joinRecordTypes はヘルプやエラーメッセージ向けにレコード種別をカンマ区切りで返します。
func joinRecordTypes() string {
	result := ""
	for i, recordType := range types.DNSRecordTypeStrings {
		if i > 0 {
			result += ", "
		}
		result += recordType
	}
	return result
}
