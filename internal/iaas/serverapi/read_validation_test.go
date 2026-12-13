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

package serverapi

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReadRejectsMissingIDBeforeCallingAPI は、ID のない読み取りを API 呼び出し前に拒否することを確認します。
func TestReadRejectsMissingIDBeforeCallingAPI(t *testing.T) {
	caller := &recordingCaller{}
	api := NewAPI(caller)

	_, err := api.ReadWithContext(context.Background(), &ReadRequest{Zone: "is1b"})

	require.ErrorContains(t, err, "ID is required")
	require.Empty(t, caller.calls)
}

// recordingCaller は、API を呼び出したことを記録してエラーを返す呼び出し元です。
type recordingCaller struct {
	calls []string
}

func (caller *recordingCaller) Do(_ context.Context, method, uri string, _ any) ([]byte, error) {
	caller.calls = append(caller.calls, method+" "+uri)
	return nil, fmt.Errorf("unexpected API call: %s %s", method, uri)
}
