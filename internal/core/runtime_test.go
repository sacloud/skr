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

package core

import (
	"errors"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

func TestRuntimeReportsMissingCallbacks(t *testing.T) {
	var runtime Runtime
	require.ErrorContains(t, runtime.PrepareOutput(&kong.Context{}), "API 出力処理が設定されていません")
	require.ErrorContains(t, runtime.Output(&kong.Context{}, nil), "API 出力処理が設定されていません")
}

func TestRuntimePrepareOutputRequiresWriteOutput(t *testing.T) {
	// API を呼び出したあとで出力に失敗しないよう、事前検証の段階で拒否します
	runtime := Runtime{ValidateOutput: func(*kong.Context) error { return nil }}
	require.ErrorContains(t, runtime.PrepareOutput(&kong.Context{}), "API 出力処理が設定されていません")
}

func TestRuntimeDelegatesToCallbacks(t *testing.T) {
	validateErr := errors.New("validate failed")
	var written any
	runtime := Runtime{
		ValidateOutput: func(*kong.Context) error { return validateErr },
		WriteOutput: func(_ *kong.Context, value any) error {
			written = value
			return nil
		},
	}
	require.ErrorIs(t, runtime.PrepareOutput(&kong.Context{}), validateErr)
	require.NoError(t, runtime.Output(&kong.Context{}, "value"))
	require.Equal(t, "value", written)
}
