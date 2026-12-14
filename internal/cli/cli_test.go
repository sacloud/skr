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

package cli

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sacloud/skr/version"
	"github.com/stretchr/testify/require"
)

func repositoryPath(path string) string {
	return filepath.Join("..", "..", path)
}

func TestRunVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, run(args, &stdout, &stderr), "stderr: %s", stderr.String())
			require.Equal(t, version.FullVersion()+"\n", stdout.String())
			require.Empty(t, stderr.String())
		})
	}
}

func TestRunWithoutArgumentsShowsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run(nil, &stdout, &stderr), "stderr: %s", stderr.String())
	for _, text := range []string{"Usage: skr <command> [flags]", "基本:", "サービス:", "低レベル API", "version", "config"} {
		require.Contains(t, stdout.String(), text, "help output does not contain %q", text)
	}
	got := stderr.String()
	require.Empty(t, got, "stderr = %q, want empty", got)
}

func TestRunIncompleteCommandShowsHelp(t *testing.T) {
	for _, test := range []struct {
		args []string
		want []string
	}{
		{args: []string{"iaas-api"}, want: []string{"Usage: skr iaas-api", "switch", "server"}},
		{args: []string{"iaas-api", "switch"}, want: []string{"Usage: skr iaas-api switch", "find", "create"}},
	} {
		t.Run(strings.Join(test.args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, run(test.args, &stdout, &stderr), "stderr: %s", stderr.String())
			for _, text := range test.want {
				require.Contains(t, stdout.String(), text, "help output does not contain %q", text)
			}
			got := stderr.String()
			require.Empty(t, got, "stderr = %q, want empty", got)
		})
	}
}

func TestRunUnknownCommandDoesNotShowHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.NotEqual(t, 0, run([]string{"iam-api", "unknown"}, &stdout, &stderr), "run should fail")
	require.NotContains(t, stdout.String(), "Usage:", "stdout = %q, stderr = %q; want an unknown-command error without help", stdout.String(), stderr.String())
	require.NotEqualValues(t, 0, stderr.Len(), "unexpected value")
}

// TestRunTraceFlag は、グローバルフラグ --trace が API クライアントのトレース出力に反映されることを確認します。
func TestRunTraceFlag(t *testing.T) {
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "test-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "test-secret")
	t.Setenv("SAKURA_TRACE_MODE", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"From":0,"Count":0,"Total":0,"CommonServiceItems":[]}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("SAKURA_ENDPOINTS_SIMPLE_NOTIFICATION", server.URL+"/")
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
	for _, trace := range []bool{false, true} {
		var output, stderr, logs bytes.Buffer
		log.SetOutput(&logs)
		args := []string{"simple-notification-api", "list-common-service-items", "--provider-class", "saknoticedestination"}
		if trace {
			args = append([]string{"--trace"}, args...)
		}
		require.Equal(t, 0, run(args, &output, &stderr), "stderr: %s", stderr.String())
		require.Equal(t, trace, strings.Contains(logs.String(), "[TRACE]"), "trace output with --trace=%v", trace)
	}
}
