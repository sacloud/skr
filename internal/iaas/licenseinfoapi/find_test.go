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

package licenseinfoapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFindInputRequestPassesOptionalPaginationFlags(t *testing.T) {
	for _, test := range []struct {
		name  string
		input FindInput
		want  FindRequest
	}{
		{name: "no input", want: FindRequest{}},
		{name: "nonzero pagination", input: FindInput{Count: new(25), From: new(10)}, want: FindRequest{Count: 25, From: 10}},
		{name: "explicit zero count", input: FindInput{Count: new(0)}, want: FindRequest{Count: 0}},
		{name: "explicit zero from", input: FindInput{From: new(0)}, want: FindRequest{From: 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := test.input.Request()
			require.NoError(t, err)
			require.Equal(t, test.want.Count, request.Count)
			require.Equal(t, test.want.From, request.From)
		})
	}
}

func TestFindInputRequestDecodesJSONWithoutMergingFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "find.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"Filter":{"Name":"license"},"Count":3}`), 0o600))

	var input FindInput
	input.PlainRequestFlag.Request = new("@" + path)
	request, err := input.Request()
	require.NoError(t, err)
	require.Equal(t, 3, request.Count)
	require.Contains(t, request.Filter, "Name")
}

func TestFindInputRequestRejectsRequestWithPaginationFlags(t *testing.T) {
	for _, test := range []struct {
		name  string
		input FindInput
	}{
		{name: "count", input: FindInput{Count: new(0)}},
		{name: "from", input: FindInput{From: new(0)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := test.input
			input.PlainRequestFlag.Request = new(`{"Filter":{"Name":"license"}}`)
			_, err := input.Request()
			require.Error(t, err)
		})
	}
}

func TestFindInputCallPassesRequestToAPI(t *testing.T) {
	api := &findCommandAPITestDouble{}
	request := &FindRequest{Count: 5}
	result, err := FindInput{}.Call(context.Background(), api, request)
	require.NoError(t, err)
	require.Equal(t, 1, api.calls)
	require.Same(t, request, api.request)
	require.IsType(t, &FindResult{}, result)
}

type findCommandAPITestDouble struct {
	request *FindRequest
	calls   int
}

func (api *findCommandAPITestDouble) FindWithContext(_ context.Context, request *FindRequest) (*FindResult, error) {
	api.calls++
	api.request = request
	return &FindResult{}, nil
}

var _ API = (*findCommandAPITestDouble)(nil)
