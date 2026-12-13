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

package archiveapi

import (
	"context"
	"maps"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/ostype"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/stretchr/testify/require"
)

// TestFindBuildsFilter は、OS 種別の検索条件に Names、Tags、Scope の条件を重ね、
// 同じキーの条件は Names と Tags の指定で上書きすることを確認します。
func TestFindBuildsFilter(t *testing.T) {
	osCriteria := ostype.ArchiveCriteria[ostype.Ubuntu2404]
	require.NotEmpty(t, osCriteria)
	withOSCriteria := func(overrides search.Filter) search.Filter {
		filter := search.Filter{}
		maps.Copy(filter, osCriteria)
		maps.Copy(filter, overrides)
		return filter
	}
	for _, test := range []struct {
		name    string
		request FindRequest
		want    search.Filter
	}{
		{name: "条件なし", request: FindRequest{}, want: search.Filter{}},
		{name: "OS 種別だけ", request: FindRequest{OSType: ostype.Ubuntu2404}, want: withOSCriteria(nil)},
		{
			name:    "OS 種別に Names と Tags を重ねる",
			request: FindRequest{OSType: ostype.Ubuntu2404, Names: []string{"image"}, Tags: []string{"custom"}},
			want: withOSCriteria(search.Filter{
				search.Key("Name"):      search.AndEqual("image"),
				search.Key("Tags.Name"): search.TagsAndEqual("custom"),
			}),
		},
		{
			name:    "Names、Tags、Scope",
			request: FindRequest{Names: []string{"cloud-init"}, Tags: []string{"public"}, Scope: types.Scopes.Shared},
			want: search.Filter{
				search.Key("Name"):      search.AndEqual("cloud-init"),
				search.Key("Tags.Name"): search.TagsAndEqual("public"),
				search.Key("Scope"):     search.OrEqual(types.Scopes.Shared),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := maps.Clone(osCriteria)
			op := &archiveAPIFake{}
			api := &sdkAPI{op: op}
			test.request.Zone = "is1b"
			test.request.Sort = search.SortKeys{search.SortKeyDesc("CreatedAt")}
			test.request.Count = 5
			test.request.From = 2

			_, err := api.FindWithContext(context.Background(), &test.request)

			require.NoError(t, err)
			require.Equal(t, "is1b", op.zone)
			require.Equal(t, test.want, op.condition.Filter)
			require.Equal(t, test.request.Sort, op.condition.Sort)
			require.Equal(t, 5, op.condition.Count)
			require.Equal(t, 2, op.condition.From)
			// SDK が共有する OS 種別の検索条件を書き換えません。
			require.Equal(t, before, osCriteria)
		})
	}
}

type archiveAPIFake struct {
	iaas.ArchiveAPI
	zone      string
	condition *iaas.FindCondition
}

func (api *archiveAPIFake) Find(_ context.Context, zone string, condition *iaas.FindCondition) (*iaas.ArchiveFindResult, error) {
	api.zone = zone
	api.condition = condition
	return &iaas.ArchiveFindResult{}, nil
}
