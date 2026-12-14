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

// コマンドの入力の単体テストです。入力の検証とリクエストの組み立てを Request で直接確認し、
// 取得条件が service 層へ渡ることを Call で直接確認します。
// service 層の検証は plans_test.go で行います。
package nfs

import (
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/stretchr/testify/require"
)

func testService(t *testing.T) *Service {
	t.Helper()
	return NewService(&fakeNoteFinder{notes: []*iaas.Note{
		planNote(113100243383, "tk1a",
			planContent(`[{"size":20,"availability":"available","planId":20,"cloneable":true}]`, `[]`),
			types.Availabilities.Available),
	}})
}

func TestPlansInputRequest(t *testing.T) {
	_, err := PlansInput{Zone: ""}.Request()
	require.Error(t, err)

	request, err := PlansInput{Zone: "tk1a", All: true}.Request()
	require.NoError(t, err)
	require.Equal(t, plansRequest{zone: "tk1a", all: true}, request)
}

func TestPlansInputCall(t *testing.T) {
	input := PlansInput{Zone: "tk1a"}
	request, err := input.Request()
	require.NoError(t, err)
	result, err := input.Call(t.Context(), testService(t), request)
	require.NoError(t, err)
	plans, ok := result.([]PlanOutput)
	require.True(t, ok)
	require.Len(t, plans, 1)
	require.Equal(t, "SSD", plans[0].Storage)
}
