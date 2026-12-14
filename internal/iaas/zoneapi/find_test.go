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

package zoneapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/stretchr/testify/require"
)

func TestFindInputRequest(t *testing.T) {
	t.Run("省略時は空の検索条件", func(t *testing.T) {
		request, err := FindInput{}.Request()
		require.NoError(t, err)
		require.Equal(t, &FindRequest{}, request)
	})

	t.Run("JSON ファイルから検索条件を読み込む", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "find.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"Names":["is1a"],"Count":2,"From":1}`), 0o600))
		input := FindInput{}
		input.PlainRequestFlag.Request = new("@" + path)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, []string{"is1a"}, request.Names)
		require.Equal(t, 2, request.Count)
		require.Equal(t, 1, request.From)
	})

	t.Run("API リクエストにない項目はエラーにする", func(t *testing.T) {
		input := FindInput{}
		input.PlainRequestFlag.Request = new(`{"Unknown":1}`)
		_, err := input.Request()
		require.Error(t, err)
	})
}

func TestFindInputCallPassesRequestToAPI(t *testing.T) {
	api := &findTestAPI{zones: []*iaas.Zone{{ID: 1}}}
	request := &FindRequest{Count: 1}
	result, err := FindInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Same(t, request, api.request)
	require.Equal(t, api.zones, result)
}

type findTestAPI struct {
	API
	request *FindRequest
	zones   []*iaas.Zone
}

func (a *findTestAPI) FindWithContext(_ context.Context, request *FindRequest) ([]*iaas.Zone, error) {
	a.request = request
	return a.zones, nil
}
