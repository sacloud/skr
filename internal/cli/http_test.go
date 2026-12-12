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
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/skr/internal/core"
	skrSaclient "github.com/sacloud/skr/internal/saclient"
	"github.com/stretchr/testify/require"
)

type authenticatedHTTPDoerFunc func(*http.Request) (*http.Response, error)

func (f authenticatedHTTPDoerFunc) Do(request *http.Request) (*http.Response, error) {
	return f(request)
}

// callHTTP は、httpInput の Request と Call を呼び出し、標準出力へ書き出した内容とエラーを返します。
// kong を使わず、入力の型に値を設定して確認します。
func callHTTP(ctx context.Context, doer authenticatedHTTPDoer, stdin string, input httpInput) (string, error) {
	request, err := input.Request()
	if err != nil {
		return "", err
	}
	var stdout bytes.Buffer
	ctx = core.WithConsole(ctx, core.Console{Stdin: strings.NewReader(stdin), Stdout: &stdout})
	_, err = input.Call(ctx, doer, request)
	return stdout.String(), err
}

// httpResponse は、ステータスと本文だけを持つ応答を返します。
func httpResponse(statusCode int, status, body string) *http.Response {
	return &http.Response{StatusCode: statusCode, Status: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestHTTPInputSendsRequestAndWritesBodyUnchanged(t *testing.T) {
	requestBody := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(requestBody, []byte(`{"name":"sample"}`), 0o600))

	var got *http.Request
	var gotBody []byte
	doer := authenticatedHTTPDoerFunc(func(request *http.Request) (*http.Response, error) {
		got = request
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		gotBody = body
		return httpResponse(http.StatusOK, "200 OK", "{\"id\":\"123\"}\n"), nil
	})

	data := "@" + requestBody
	stdout, err := callHTTP(t.Context(), doer, "", httpInput{
		URL:    "https://api.example.test/v1/resources?limit=2",
		Method: http.MethodPost,
		Data:   &data,
		Header: []string{"Content-Type: application/json", "X-Feature: enabled"},
	})
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, got.Method)
	require.Equal(t, "https://api.example.test/v1/resources?limit=2", got.URL.String())
	require.Equal(t, "application/json", got.Header.Get("Content-Type"))
	require.Equal(t, "enabled", got.Header.Get("X-Feature"))
	require.Equal(t, skrSaclient.HTTPUserAgent(), got.Header.Get("User-Agent"))
	require.JSONEq(t, `{"name":"sample"}`, string(gotBody))
	require.Equal(t, "{\"id\":\"123\"}\n", stdout, "応答本文は形式を変えずに書き出します")
}

func TestHTTPInputDefaultsToGETWithoutBody(t *testing.T) {
	var got *http.Request
	doer := authenticatedHTTPDoerFunc(func(request *http.Request) (*http.Response, error) {
		got = request
		return httpResponse(http.StatusNoContent, "204 No Content", ""), nil
	})
	stdout, err := callHTTP(t.Context(), doer, "", httpInput{URL: "https://api.example.test/resource"})
	require.NoError(t, err)
	require.Equal(t, http.MethodGet, got.Method)
	require.Nil(t, got.Body)
	require.Empty(t, stdout)
}

func TestHTTPInputReadsBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "body.bin")
	binary := []byte{0, 1, 2, 255}
	require.NoError(t, os.WriteFile(path, binary, 0o600))

	for _, test := range []struct {
		name  string
		data  string
		stdin string
		want  []byte
	}{
		{name: "文字列", data: "inline body", want: []byte("inline body")},
		{name: "ファイル", data: "@" + path, want: binary},
		{name: "標準入力", data: "-", stdin: "stdin body", want: []byte("stdin body")},
		{name: "空の文字列", data: "", want: []byte{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var gotBody []byte
			var gotLength int64
			doer := authenticatedHTTPDoerFunc(func(request *http.Request) (*http.Response, error) {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					return nil, err
				}
				gotBody = body
				gotLength = request.ContentLength
				return httpResponse(http.StatusOK, "200 OK", ""), nil
			})
			_, err := callHTTP(t.Context(), doer, test.stdin, httpInput{
				URL:    "https://api.example.test/resource",
				Method: http.MethodPost,
				Data:   &test.data,
			})
			require.NoError(t, err)
			require.Equal(t, test.want, gotBody)
			require.EqualValues(t, len(test.want), gotLength)
		})
	}
}

func TestHTTPInputReportsUnreadableBody(t *testing.T) {
	doer := authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("本文を読み込めない場合はリクエストを送りません")
		return nil, nil
	})

	missing := "@" + filepath.Join(t.TempDir(), "missing.json")
	_, err := httpInput{URL: "https://api.example.test/resource", Data: &missing}.Request()
	require.ErrorContains(t, err, "read HTTP request body file")

	// 標準入力の読み込み中にキャンセルされた場合も、リクエストを送らずにエラーを返します
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	stdin := "-"
	input := httpInput{URL: "https://api.example.test/resource", Data: &stdin}
	request, err := input.Request()
	require.NoError(t, err)
	ctx = core.WithConsole(ctx, core.Console{Stdin: core.CancelableReader(ctx, strings.NewReader("body"))})
	_, err = input.Call(ctx, doer, request)
	require.ErrorContains(t, err, "read HTTP request body from standard input")
	require.ErrorIs(t, err, context.Canceled)
}

func TestHTTPInputWritesBodyBeforeReturningStatusError(t *testing.T) {
	doer := authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		return httpResponse(http.StatusBadGateway, "502 Bad Gateway", "upstream unavailable"), nil
	})
	stdout, err := callHTTP(t.Context(), doer, "", httpInput{URL: "https://api.example.test/resource"})
	require.EqualError(t, err, "HTTP request returned 502 Bad Gateway")
	require.Equal(t, "upstream unavailable", stdout)

	// Status が空の応答では、ステータスコードから文言を補います
	doer = func(*http.Request) (*http.Response, error) {
		return httpResponse(http.StatusNotFound, "", ""), nil
	}
	_, err = callHTTP(t.Context(), doer, "", httpInput{URL: "https://api.example.test/resource"})
	require.EqualError(t, err, "HTTP request returned Not Found")
}

func TestHTTPInputReportsClientFailures(t *testing.T) {
	input := httpInput{URL: "https://api.example.test/resource"}

	_, err := callHTTP(t.Context(), authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	}), "", input)
	require.EqualError(t, err, "send HTTP request: connection refused")

	_, err = callHTTP(t.Context(), authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		return nil, nil
	}), "", input)
	require.EqualError(t, err, "send HTTP request: received an empty response")

	_, err = callHTTP(t.Context(), authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK}, nil
	}), "", input)
	require.EqualError(t, err, "read HTTP response: received an empty body")
}

func TestHTTPInputRequestRejectsInvalidInput(t *testing.T) {
	for _, rawURL := range []string{
		"http://api.example.test/resource",
		"https:///resource",
		"https://user:password@api.example.test/resource",
		"https://api.example.test/resource#section",
	} {
		_, err := httpInput{URL: rawURL}.Request()
		require.Error(t, err, "URL %q", rawURL)
		require.NotContains(t, err.Error(), "password", "エラーに URL の内容を含めません")
	}

	_, err := httpInput{URL: "https://api.example.test/resource", Method: "BAD METHOD"}.Request()
	require.ErrorContains(t, err, "create HTTP request")

	_, err = httpInput{URL: "https://api.example.test/resource", Header: []string{"MissingSeparator"}}.Request()
	require.ErrorContains(t, err, "invalid --header")
}

func TestAddHTTPHeadersValidatesInput(t *testing.T) {
	for _, header := range []string{
		"MissingSeparator",
		"Invalid Name: value",
		"X-Feature: first\r\nInjected: second",
	} {
		request, err := http.NewRequest(http.MethodGet, "https://api.example.test", nil)
		require.NoError(t, err)
		err = addHTTPHeaders(request, []string{header})
		require.Error(t, err, "addHTTPHeaders(%q) succeeded, want an error", header)
	}
}

func TestHTTPInputUsesSDKAuthenticationAndUserAgent(t *testing.T) {
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "http-test-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "http-test-secret")

	for _, test := range []struct {
		name             string
		header           []string
		wantAgent        string
		wantAgentPresent bool
	}{
		{
			name:             "default",
			wantAgent:        skrSaclient.HTTPUserAgent(),
			wantAgentPresent: true,
		},
		{
			name:             "explicit override",
			header:           []string{"User-Agent: custom-agent/1.0"},
			wantAgent:        "custom-agent/1.0",
			wantAgentPresent: true,
		},
		{
			name:      "empty override",
			header:    []string{"User-Agent:"},
			wantAgent: "",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var authorization, userAgent string
			var userAgentPresent bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				authorization = request.Header.Get("Authorization")
				userAgent = request.UserAgent()
				_, userAgentPresent = request.Header["User-Agent"]
				writer.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(server.Close)

			// SDK の認証付きクライアントをテストサーバーへ向けて、認証ヘッダーが付くことを確認します
			client, err := skrSaclient.NewHTTP(false)
			require.NoError(t, err)
			require.NoError(t, client.SetWith(saclient.WithTestServer(server)))

			_, err = callHTTP(t.Context(), client, "", httpInput{URL: server.URL, Header: test.header})
			require.NoError(t, err)
			require.NotEmpty(t, authorization, "request has no Authorization header")
			require.Equal(t, test.wantAgent, userAgent)
			require.Equal(t, test.wantAgentPresent, userAgentPresent)
			require.NotContains(t, authorization, "http-test-secret", "request exposed the access token secret")
		})
	}
}

func TestHTTPInputPropagatesCancelToRequest(t *testing.T) {
	// シグナルに依存せず、Call に渡した context のキャンセルがリクエストへ伝播し、
	// エラーとして報告されることを確認します。
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	doer := authenticatedHTTPDoerFunc(func(request *http.Request) (*http.Response, error) {
		cancel()
		// 実際の HTTP クライアントと同じく、キャンセル済み context をエラーとして返します。
		return nil, request.Context().Err()
	})
	_, err := callHTTP(ctx, doer, "", httpInput{URL: "https://api.example.test/resource"})
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "interrupted by signal")
}

// canceledBody は、先頭を返したあとの読み込みで context をキャンセルしてエラーを返す応答本文です。
type canceledBody struct {
	cancel context.CancelFunc
	sent   bool
}

func (b *canceledBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, "partial"), nil
	}
	b.cancel()
	return 0, context.Canceled
}

func (*canceledBody) Close() error { return nil }

func TestHTTPInputReportsInterruptedResponseBody(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	doer := authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: &canceledBody{cancel: cancel}}, nil
	})
	stdout, err := callHTTP(ctx, doer, "", httpInput{URL: "https://api.example.test/resource"})
	require.ErrorContains(t, err, "write HTTP response body")
	require.ErrorContains(t, err, "interrupted by signal")
	require.Equal(t, "partial", stdout, "中断までに受け取った本文は書き出し済みです")
}

// CLI から起動したときの配線を確認します。http は --query を受け付けますが、応答本文には適用せず、
// 式の検証もしません。クライアントの構築の失敗は、利用者向けの文言を付けて返します。
func TestRunHTTPCommandWiring(t *testing.T) {
	commandLine := newCLI()
	bindHTTP(commandLine, func() (authenticatedHTTPDoer, error) {
		return authenticatedHTTPDoerFunc(func(*http.Request) (*http.Response, error) {
			return httpResponse(http.StatusOK, "200 OK", "{\"id\":\"123\"}\n"), nil
		}), nil
	})
	for _, query := range []string{".id", "["} {
		var stdout, stderr bytes.Buffer
		args := []string{"http", "https://api.example.test/v1/resources", "--query", query}
		require.Equal(t, 0, runCLI(args, &stdout, &stderr, commandLine), "stderr: %s", stderr.String())
		require.Equal(t, "{\"id\":\"123\"}\n", stdout.String())
		require.Empty(t, stderr.String())
	}

	called := false
	bindHTTP(commandLine, func() (authenticatedHTTPDoer, error) {
		called = true
		return nil, errors.New("no credentials")
	})
	var stdout, stderr bytes.Buffer
	require.Equal(t, 1, runCLI([]string{"http", "https://api.example.test/resource"}, &stdout, &stderr, commandLine))
	require.Equal(t, "initialize authenticated HTTP client: no credentials\n", stderr.String())
	require.Empty(t, stdout.String())

	// 入力の誤りは、クライアントを構築する前に報告します
	called = false
	stderr.Reset()
	require.Equal(t, 1, runCLI([]string{"http", "http://api.example.test/resource"}, &stdout, &stderr, commandLine))
	require.False(t, called, "HTTP client factory was called for an invalid URL")

	bindHTTP(commandLine, func() (authenticatedHTTPDoer, error) { return nil, nil })
	stderr.Reset()
	require.Equal(t, 1, runCLI([]string{"http", "https://api.example.test/resource"}, &stdout, &stderr, commandLine))
	require.Equal(t, "initialize authenticated HTTP client: received an empty client\n", stderr.String())
}
