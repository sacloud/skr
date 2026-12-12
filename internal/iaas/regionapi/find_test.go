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

package regionapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/stretchr/testify/require"
)

func TestFindInputRequestSupportsNoInputAndOptionalFlags(t *testing.T) {
	for _, test := range []struct {
		name  string
		input FindInput
		want  FindRequest
	}{
		{name: "no input", want: FindRequest{}},
		{name: "explicit zero count", input: FindInput{Count: new(0)}, want: FindRequest{Count: 0}},
		{name: "optional flags", input: FindInput{Count: new(10), From: new(2)}, want: FindRequest{Count: 10, From: 2}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := test.input.Request()
			require.NoError(t, err)
			require.Equal(t, test.want.Count, request.Count)
			require.Equal(t, test.want.From, request.From)
		})
	}
}

func TestFindInputRequestDecodesJSONWithoutMergingAndRejectsFlagCombination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "find.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"Names":["region"],"Sort":["Name"]}`), 0o600))

	input := FindInput{}
	input.PlainRequestFlag.Request = new("@" + path)
	request, err := input.Request()
	require.NoError(t, err)
	require.Equal(t, []string{"region"}, request.Names)
	require.Len(t, request.Sort, 1)
	require.Equal(t, "Name", request.Sort[0].Key)

	input = FindInput{Count: new(0)}
	input.PlainRequestFlag.Request = new(`{"Names":["region"]}`)
	_, err = input.Request()
	require.ErrorContains(t, err, "併用できません")
}

func TestFindInputRequestRejectsUnknownJSONFields(t *testing.T) {
	input := FindInput{}
	input.PlainRequestFlag.Request = new(`{"Unknown":1}`)
	_, err := input.Request()
	require.Error(t, err)
}

func TestFindInputCallPassesRequestToAPI(t *testing.T) {
	api := &findAPITestDouble{regions: []*iaas.Region{{ID: 1}}}
	request := &FindRequest{Count: 3}
	result, err := FindInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, 1, api.calls)
	require.Same(t, request, api.request)
	require.Equal(t, api.regions, result)
}

type findAPITestDouble struct {
	request *FindRequest
	regions []*iaas.Region
	calls   int
}

func (api *findAPITestDouble) FindWithContext(_ context.Context, request *FindRequest) ([]*iaas.Region, error) {
	api.calls++
	api.request = request
	return api.regions, nil
}

func (*findAPITestDouble) ReadWithContext(context.Context, *ReadRequest) (*iaas.Region, error) {
	return nil, nil
}

var _ API = (*findAPITestDouble)(nil)
