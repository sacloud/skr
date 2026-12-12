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

package diskapi

import (
	"encoding/json"
	"testing"

	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestCreateRejectsUnsupportedJSONFields(t *testing.T) {
	tests := []struct {
		name  string
		input string
		field string
	}{
		{name: "OSType", input: `{"Zone":"is1b","OSType":"ubuntu"}`, field: "OSType"},
		{name: "EditParameter", input: `{"Zone":"is1b","EditParameter":{}}`, field: "EditParameter"},
		{name: "NoWait", input: `{"Zone":"is1b","NoWait":true}`, field: "NoWait"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := json.Unmarshal([]byte(tt.input), &CreateRequest{})

			require.ErrorContains(t, err, tt.field)
		})
	}
}

func TestUpdateRejectsUnsupportedJSONFields(t *testing.T) {
	tests := []struct {
		name  string
		input string
		field string
	}{
		{name: "EditParameter", input: `{"Zone":"is1b","ID":123,"EditParameter":{}}`, field: "EditParameter"},
		{name: "NoWait", input: `{"Zone":"is1b","ID":123,"NoWait":true}`, field: "NoWait"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := json.Unmarshal([]byte(tt.input), &UpdateRequest{})

			require.ErrorContains(t, err, tt.field)
		})
	}
}

func TestRequestsRejectUnknownJSONFields(t *testing.T) {
	// 独自のデコードを持つ型でも、--request の未知のフィールドの検査が効くことを確認します
	require.ErrorContains(t, core.DecodeStrictRequest(`{"Zone":"is1b","Unknown":"value"}`, &CreateRequest{}), "Unknown")
	require.ErrorContains(t, core.DecodeStrictRequest(`{"Zone":"is1b","ID":123,"Unknown":"value"}`, &UpdateRequest{}), "Unknown")
	require.NoError(t, core.DecodeStrictRequest(`{"Zone":"is1b","Name":"disk"}`, &CreateRequest{}))
}
