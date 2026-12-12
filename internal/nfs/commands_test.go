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
// kong に渡したコマンド構造体で service 層の結果が出力まで届くことを確認します。
// service 層の検証は plans_test.go で行います。
package nfs

import (
	"testing"

	"github.com/alecthomas/kong"
	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// commandHarness はコマンドの実行と出力の記録を行います。
type commandHarness struct {
	outputs []any
}

func (h *commandHarness) runtime() core.Runtime {
	return core.Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(_ *kong.Context, value any) error { h.outputs = append(h.outputs, value); return nil },
	}
}

// run は kong でコマンドを解析して実行します。引数は skr CLI 全体と同じ形式 (先頭に "nfs") で受け取り、
// ルート分を除いて解析します。
func (h *commandHarness) run(t *testing.T, factory ServiceFactory, args ...string) error {
	t.Helper()
	commands := NewCommands(h.runtime(), factory)
	parser, err := kong.New(&commands, kong.Name("skr"))
	require.NoError(t, err)
	ctx, err := parser.Parse(args[1:])
	require.NoError(t, err)
	return ctx.Run()
}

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

func TestPlansCommand(t *testing.T) {
	h := &commandHarness{}
	svc := testService(t)
	err := h.run(t, func() (*Service, error) { return svc, nil }, "nfs", "plans", "--zone", "tk1a")
	require.NoError(t, err)
	require.Len(t, h.outputs, 1)
	plans, ok := h.outputs[0].([]PlanOutput)
	require.True(t, ok)
	require.Len(t, plans, 1)
	require.Equal(t, "SSD", plans[0].Storage)
}

func TestPlansCommandServiceError(t *testing.T) {
	h := &commandHarness{}
	svc := NewService(&fakeNoteFinder{notes: nil})
	err := h.run(t, func() (*Service, error) { return svc, nil }, "nfs", "plans", "--zone", "tk9x")
	require.Error(t, err)
	require.Contains(t, err.Error(), "NFS プラン情報が見つかりません")
	require.Empty(t, h.outputs)
}
