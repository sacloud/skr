// Copyright 2022-2026 The sacloud/skr Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build unix

package core

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

// signalOperation は、Call の中で自プロセスへシグナルを送り、context のキャンセルを待つ入力です。
type signalOperation struct{ NoRequestJSON }

func (signalOperation) Request() (NoRequest, error) { return NoRequest{}, nil }

func (signalOperation) Call(ctx context.Context, _ string, _ NoRequest) (any, error) {
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return "not canceled", nil
	}
}

func TestCommandRunCancelsContextOnSignal(t *testing.T) {
	command := &Command[string, NoRequest, signalOperation]{}
	Bind(command, Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return nil },
	}, func() (string, error) { return "api", nil })

	err := command.Run(&kong.Context{})

	require.ErrorIs(t, err, context.Canceled)
}
