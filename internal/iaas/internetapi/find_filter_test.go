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

package internetapi

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// findFilterCallerFake は検索リクエストの本文を記録し、空の検索結果を返します。
type findFilterCallerFake struct {
	body []byte
}

func (caller *findFilterCallerFake) Do(_ context.Context, _, _ string, body any) ([]byte, error) {
	var err error
	if caller.body, err = json.Marshal(body); err != nil {
		return nil, err
	}
	return []byte(`{"Total":0,"Count":0,"Internet":[]}`), nil
}

// findFilter は FindRequest を API へ送り、送信した検索条件の Filter を返します。
// 文字列の条件は SDK が URL エンコードするため、デコードして返します。
func findFilter(t *testing.T, request *FindRequest) map[string]any {
	t.Helper()
	caller := &findFilterCallerFake{}
	_, err := NewAPI(caller).FindWithContext(context.Background(), request)
	require.NoError(t, err)
	var payload struct {
		Filter map[string]any
	}
	require.NoError(t, json.Unmarshal(caller.body, &payload))
	for key, value := range payload.Filter {
		if encoded, ok := value.(string); ok {
			decoded, err := url.PathUnescape(encoded)
			require.NoError(t, err)
			payload.Filter[key] = decoded
		}
	}
	return payload.Filter
}

// --name で指定した単一の名前 (Names の 1 要素) が、分割されずに API の Name 検索条件になることを確認します。
// SwitchIDs、SwitchNames、Tags の検索条件への変換も確認します。
func TestFindConvertsNamesToNameFilter(t *testing.T) {
	for _, test := range []struct {
		name    string
		request *FindRequest
		want    map[string]any
	}{
		{"omitted", &FindRequest{Zone: "is1b"}, nil},
		{"single", &FindRequest{Zone: "is1b", Names: []string{"router"}}, map[string]any{"Name": "router"}},
		{"comma", &FindRequest{Zone: "is1b", Names: []string{"router, 日本語 name"}}, map[string]any{"Name": "router, 日本語 name"}},
		{"empty", &FindRequest{Zone: "is1b", Names: []string{""}}, map[string]any{"Name": ""}},
		{"multiple", &FindRequest{Zone: "is1b", Names: []string{"one", "two"}}, map[string]any{"Name": "one two"}},
		{"switch and tags", &FindRequest{Zone: "is1b", SwitchIDs: []string{"789"}, SwitchNames: []string{"sw"}, Tags: []string{"edge", "managed"}},
			map[string]any{"Switch.ID": "789", "Switch.Name": "sw", "Tags.Name": []any{[]any{"edge", "managed"}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, findFilter(t, test.request))
		})
	}
}
