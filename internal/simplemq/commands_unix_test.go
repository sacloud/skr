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

//go:build unix

package simplemq

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSendInputStopsReadingFileOnCancel(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	// 書き込み側を開いたまま何も書かず、読み込みが入力を待ち続ける状態にします
	writer, err := os.OpenFile(fifo, os.O_RDWR, 0) // #nosec G304 -- テストが一時ディレクトリに作った FIFO です
	require.NoError(t, err)
	t.Cleanup(func() { _ = writer.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	input := SendInput{queueFlags: queue, ContentFile: fifo, EachLine: true}
	request, err := input.Request()
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, err := input.Call(ctx, &fakeAPI{}, request)
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("キャンセル後も読み込みが解除されません")
	}
}
