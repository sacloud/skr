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
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	switchapi "github.com/sacloud/skr/internal/iaas/switchapi"
	iaasmock "github.com/sacloud/skr/internal/sakumock/iaas"
	"github.com/stretchr/testify/require"
)

// newSwitchTestCLI は、Switch API を sakumock に差し替えた CLI を返します。
// 出力に関するグローバルフラグを、代表のコマンド 1 つで確認するために使います。
func newSwitchTestCLI(t *testing.T) *cli {
	t.Helper()
	server := iaasmock.NewTestServer(iaasmock.Config{})
	t.Cleanup(server.Close)
	commandLine := newCLI()
	setSwitchAPIFactory(commandLine, func() (switchapi.API, error) { return switchapi.NewAPI(server), nil })
	return commandLine
}

// newSwitchTestCLIWithoutAPI は、API クライアントの構築をテストの失敗にする CLI を返します。
func newSwitchTestCLIWithoutAPI(t *testing.T) *cli {
	t.Helper()
	commandLine := newCLI()
	setSwitchAPIFactory(commandLine, func() (switchapi.API, error) {
		t.Fatal("API factory called for invalid output flags")
		return nil, nil
	})
	return commandLine
}

// 廃止した --output は、形式や --query の有無によらず kong が未定義のフラグとして拒否します。
func TestOutputFlagIsRejectedBeforeAPICall(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"iaas-api", "switch", "create", "--zone", "test-zone", "--name", "test", "--output", "json"}
	code := runCLI(args, &stdout, &stderr, newSwitchTestCLIWithoutAPI(t))
	require.NotEqual(t, 0, code, "removed flag: stdout %q, stderr %q", stdout.String(), stderr.String())
	require.Empty(t, stdout.String())
	require.Contains(t, stderr.String(), "--output")
}

func TestJSONOutputIgnoresLegacyProfileFormat(t *testing.T) {
	for _, test := range []struct {
		name, filename, contents string
	}{
		{"v1", "config.yaml", "version: 1\ncli:\n  default_output_type: table\n"},
		{"v0", "config.json", `{"DefaultOutputType":"table"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			profileDir := t.TempDir()
			t.Setenv("SAKURA_PROFILE_DIR", profileDir)
			profilePath := filepath.Join(profileDir, "example")
			require.NoError(t, os.Mkdir(profilePath, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(profileDir, "current"), []byte("example\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(profilePath, test.filename), []byte(test.contents), 0o600))

			var stdout, stderr bytes.Buffer
			args := []string{"iaas-api", "switch", "create", "--zone", "test-zone", "--name", "output-test"}
			require.Equal(t, 0, runCLI(args, &stdout, &stderr, newSwitchTestCLI(t)), "stderr: %s", stderr.String())
			var created iaas.Switch
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &created))
			require.Equal(t, "output-test", created.Name, "JSON create returned %+v", created)
		})
	}
}

// --query と --query-raw が CLI の出力に適用されることを確認します。
// 式の評価と出力形式の詳細は TestWriteQueryOutput で確認します。
func TestQueryFlagsThroughCLI(t *testing.T) {
	for _, test := range []struct {
		flag, expression, want string
	}{
		{"--query", "{Name}", "{\n  \"Name\": \"query-test\"\n}\n"},
		// 文字列は引用符なしで取り込めます。
		{"--query-raw", ".Name", "query-test\n"},
	} {
		t.Run(test.flag, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := []string{"iaas-api", "switch", "create", "--zone", "test-zone", "--name", "query-test", test.flag, test.expression}
			require.Equal(t, 0, runCLI(args, &stdout, &stderr, newSwitchTestCLI(t)), "stderr: %s", stderr.String())
			require.Equal(t, test.want, stdout.String())
		})
	}
}

// 不正なクエリ式は、API クライアントを構築する前に報告します。
func TestQueryErrorsBeforeAPICall(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"iaas-api", "switch", "create", "--zone", "test-zone", "--name", "test", "--query", "("}
	code := runCLI(args, &stdout, &stderr, newSwitchTestCLIWithoutAPI(t))
	require.NotEqual(t, 0, code, "invalid query: stdout %q, stderr %q", stdout.String(), stderr.String())
	require.Empty(t, stdout.String())
	require.Contains(t, stderr.String(), "--query expression")
}

// validateOutput は、セットされたフラグの名前を付けて、式の構文エラーとコンパイルエラーを報告します。
func TestValidateOutputReportsInvalidExpression(t *testing.T) {
	for _, flag := range []string{"query", "query-raw"} {
		for _, expression := range []string{"(", "unknown_function"} {
			t.Run(flag+"/"+expression, func(t *testing.T) {
				var parsed struct {
					Query    *string `name:"query"`
					QueryRaw *string `name:"query-raw"`
				}
				parser, err := kong.New(&parsed, kong.Name("skr"), kong.Writers(io.Discard, io.Discard), kong.Exit(func(int) {}))
				require.NoError(t, err)
				ctx, err := parser.Parse([]string{"--" + flag, expression})
				require.NoError(t, err)
				require.ErrorContains(t, validateOutput(ctx), "--"+flag+" expression")
			})
		}
	}
	t.Run("valid", func(t *testing.T) {
		var parsed struct {
			Query *string `name:"query"`
		}
		parser, err := kong.New(&parsed, kong.Name("skr"), kong.Writers(io.Discard, io.Discard), kong.Exit(func(int) {}))
		require.NoError(t, err)
		ctx, err := parser.Parse([]string{"--query", "map({ID,Name})"})
		require.NoError(t, err)
		require.NoError(t, validateOutput(ctx))
	})
}

func TestQueryFlagFromContextRejectsUnexpectedValueType(t *testing.T) {
	var parsed struct {
		QueryRaw int `name:"query-raw"`
	}
	parser, err := kong.New(&parsed, kong.Name("skr"), kong.Writers(io.Discard, io.Discard), kong.Exit(func(int) {}))
	require.NoError(t, err)
	ctx, err2 := parser.Parse([]string{"--query-raw", "1"})
	require.NoError(t, err2)
	_, _, err3 := queryFlagFromContext(ctx)
	require.Error(t, err3, "queryFlagFromContext() error = %v, want unexpected value type error", err3)
	require.Contains(t, err3.Error(), "read --query-raw value", "missing expected text %q", "read --query-raw value")
}

func TestWriteQueryOutput(t *testing.T) {
	for _, test := range []struct {
		name, expression string
		raw              bool
		value            any
		want             string
	}{
		{"preserves large numbers", ".ID", false, map[string]any{"ID": json.Number("9007199254740993")}, "9007199254740993\n"},
		{"writes multiple results", ".[]", false, []int{1, 2}, "1\n2\n"},
		{"empty result", ".[]", false, []int{}, ""},
		{"empty projection", "map({ID,Name})", false, []any{}, "[]\n"},
		{"halt stops after previous results", `("before", halt, "after")`, false, map[string]any{}, "\"before\"\n"},
		// --query-raw は jq -r に準拠し、文字列だけ引用符なしで出力します。
		{"raw string drops quotes", ".ID", true, map[string]any{"ID": "123456789012"}, "123456789012\n"},
		{"raw multiple strings", ".[]", true, []string{"a", "b"}, "a\nb\n"},
		{"raw number stays json", ".ID", true, map[string]any{"ID": json.Number("1")}, "1\n"},
		{"raw boolean stays json", ".enabled", true, map[string]any{"enabled": true}, "true\n"},
		{"raw null stays json", ".Name", true, map[string]any{"Other": "x"}, "null\n"},
		{"raw object stays json", ".", true, map[string]any{"Name": "example"}, "{\n  \"Name\": \"example\"\n}\n"},
		{"raw empty result", ".[]", true, []int{}, ""},
		{"raw mixed results", ".[]", true, []any{"a", 1, map[string]any{"K": "v"}}, "a\n1\n{\n  \"K\": \"v\"\n}\n"},
		{"raw halt stops after previous results", `("before", halt, "after")`, true, map[string]any{}, "before\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			err := writeQueryOutput(&output, &queryFlag{expression: test.expression, raw: test.raw, name: map[bool]string{false: "query", true: "query-raw"}[test.raw]}, test.value)
			require.NoError(t, err)
			got := output.String()
			require.Equal(t, test.want, got, "writeQueryOutput() = %q, want %q", got, test.want)
		})
	}
}

func TestWriteQueryOutputDoesNotWritePartialResultsOnError(t *testing.T) {
	for _, raw := range []bool{false, true} {
		var output bytes.Buffer
		err := writeQueryOutput(&output, &queryFlag{expression: `(.Name, error("query failed"))`, raw: raw, name: "query"}, map[string]any{"Name": "example"})
		require.Error(t, err, "writeQueryOutput() succeeded, want evaluation error")
		got := output.String()
		require.Empty(t, got, "writeQueryOutput() wrote partial output %q", got)
	}
}
