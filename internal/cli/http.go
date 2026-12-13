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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/sacloud/skr/internal/core"
	skrSaclient "github.com/sacloud/skr/internal/saclient"
)

// authenticatedHTTPDoer は、SDK の認証情報を付けて HTTP リクエストを送るクライアントです。
// http コマンドが外部に依存するのはこのクライアントだけで、テストでは差し替えます。
type authenticatedHTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type authenticatedHTTPDoerFactory func() (authenticatedHTTPDoer, error)

// httpCommand は、httpInput を共通の実行処理で実行する http コマンドです。
type httpCommand = core.Command[authenticatedHTTPDoer, httpRequest, httpInput]

// httpInput は、HTTPS URL へ直接リクエストを送る入力です。
type httpInput struct {
	core.NoRequestJSON
	URL    string   `arg:"" name:"url" help:"呼び出す HTTPS URL。指定したホストへ SDK の認証情報が送信されます。"`
	Method string   `name:"method" short:"X" default:"GET" help:"HTTP メソッド。省略時は GET です。例: PATCH"`
	Data   *string  `name:"data" short:"d" help:"リクエスト本文。文字列、@ファイルパス、または -（標準入力）を指定します。秘密情報を含む本文はファイルまたは標準入力で渡してください。"`
	Header []string `name:"header" short:"H" help:"追加する HTTP ヘッダー。'名前: 値' の形式で複数指定できます。"`
}

// httpRequest は、検証済みの HTTP リクエストの内容です。
type httpRequest struct {
	method string
	url    string
	header http.Header
	// hasBody は、リクエスト本文が指定されたかどうかです。空の本文と未指定を区別します。
	hasBody bool
	// body は、文字列またはファイルで指定した本文です。
	body []byte
	// bodyFromStdin が true の場合は、本文を標準入力から読み込みます。
	bodyFromStdin bool
}

func (c *cli) initHTTP() {
	bindHTTP(c, func() (authenticatedHTTPDoer, error) {
		return newAuthenticatedHTTPDoer(c.Trace)
	})
}

// bindHTTP は、http コマンドに共通処理と認証付きクライアントの構築関数を設定します。
// テストでは、差し替えたクライアントの構築関数を渡します。
func bindHTTP(c *cli, factory authenticatedHTTPDoerFactory) {
	core.Bind(&c.HTTP, apiRuntime(), func() (authenticatedHTTPDoer, error) {
		doer, err := factory()
		if err != nil {
			return nil, fmt.Errorf("initialize authenticated HTTP client: %w", err)
		}
		if doer == nil {
			return nil, fmt.Errorf("initialize authenticated HTTP client: received an empty client")
		}
		return doer, nil
	})
}

func newAuthenticatedHTTPDoer(trace bool) (authenticatedHTTPDoer, error) {
	client, err := skrSaclient.NewHTTP(trace)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// Request は URL、メソッド、ヘッダーを検証し、文字列またはファイルで指定した本文を読み込みます。
// 標準入力の本文は、割り込みで打ち切れるように Call で読み込みます。
func (c httpInput) Request() (httpRequest, error) {
	if err := validateHTTPSURL(c.URL); err != nil {
		return httpRequest{}, err
	}
	request := httpRequest{method: c.Method, url: c.URL}
	if c.Data != nil {
		request.hasBody = true
		if *c.Data == "-" {
			request.bodyFromStdin = true
		} else {
			data, err := readHTTPData(*c.Data)
			if err != nil {
				return httpRequest{}, err
			}
			request.body = data
		}
	}
	if request.method == "" {
		request.method = http.MethodGet
	}
	// メソッドとヘッダーの誤りを、クライアントの構築より先に報告します
	probe, err := http.NewRequest(request.method, request.url, nil)
	if err != nil {
		return httpRequest{}, fmt.Errorf("create HTTP request: %w", err)
	}
	if err := addHTTPHeaders(probe, c.Header); err != nil {
		return httpRequest{}, err
	}
	if _, explicitlySet := probe.Header[http.CanonicalHeaderKey("User-Agent")]; !explicitlySet {
		probe.Header.Set("User-Agent", skrSaclient.HTTPUserAgent())
	}
	request.header = probe.Header
	return request, nil
}

// Call はリクエストを送り、応答本文を読み込みながら標準出力へそのまま書き出します。
// 2xx 以外の応答では、本文を書き出してからステータスを含むエラーを返します。
// ctx がキャンセルされると、リクエストの送信、応答の受信、本文の読み込み、リトライの待ち時間を含む
// 実行全体を中断します。共通の実行処理は、SIGINT と SIGTERM で ctx をキャンセルします。
func (c httpInput) Call(ctx context.Context, doer authenticatedHTTPDoer, input httpRequest) (any, error) {
	console := core.ConsoleFrom(ctx)
	var body io.Reader
	if input.hasBody {
		data := input.body
		if input.bodyFromStdin {
			if err := core.ClaimStdin(console.Stdin, "--data"); err != nil {
				return nil, err
			}
			read, err := io.ReadAll(console.Stdin)
			if err != nil {
				return nil, fmt.Errorf("read HTTP request body from standard input: %w", err)
			}
			data = read
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, input.method, input.url, body)
	if err != nil {
		return nil, fmt.Errorf("create HTTP request: %w", err)
	}
	request.Header = input.header.Clone()

	response, err := doer.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("send HTTP request: %w (interrupted by signal)", err)
		}
		return nil, fmt.Errorf("send HTTP request: %w", err)
	}
	if response == nil {
		return nil, fmt.Errorf("send HTTP request: received an empty response")
	}
	if response.Body == nil {
		return nil, fmt.Errorf("read HTTP response: received an empty body")
	}

	_, copyErr := io.Copy(console.Stdout, response.Body)
	closeErr := response.Body.Close()
	if copyErr != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("write HTTP response body: %w (interrupted by signal)", errors.Join(copyErr, closeErr))
		}
		return nil, fmt.Errorf("write HTTP response body: %w", errors.Join(copyErr, closeErr))
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close HTTP response body: %w", closeErr)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		status := response.Status
		if status == "" {
			status = http.StatusText(response.StatusCode)
		}
		return nil, fmt.Errorf("HTTP request returned %s", status)
	}
	return nil, nil
}

func validateHTTPSURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse HTTPS URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.Opaque != "" {
		return fmt.Errorf("URL must be an absolute HTTPS URL with a host")
	}
	if parsed.User != nil {
		return fmt.Errorf("URL must not contain user information")
	}
	if parsed.Fragment != "" || strings.Contains(rawURL, "#") {
		return fmt.Errorf("URL must not contain a fragment")
	}
	return nil
}

// readHTTPData は、文字列または @path (ファイル) で指定したリクエスト本文を返します。
func readHTTPData(input string) ([]byte, error) {
	if path, ok := strings.CutPrefix(input, "@"); ok {
		//nolint:gosec // パスはリクエストデータとしてユーザーが明示的に指定したものです。
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read HTTP request body file: %w", err)
		}
		return data, nil
	}
	return []byte(input), nil
}

func addHTTPHeaders(request *http.Request, headers []string) error {
	for _, value := range headers {
		name, headerValue, ok := strings.Cut(value, ":")
		if !ok {
			return fmt.Errorf("invalid --header %q: use 'name: value' format", value)
		}
		name = strings.TrimSpace(name)
		headerValue = strings.TrimSpace(headerValue)
		if !validHTTPHeaderName(name) {
			return fmt.Errorf("invalid --header %q: header name is not valid", value)
		}
		if strings.ContainsAny(headerValue, "\r\n") {
			return fmt.Errorf("invalid --header %q: header value must not contain a newline", value)
		}
		request.Header.Add(name, headerValue)
	}
	return nil
}

func validHTTPHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		char := name[i]
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			strings.ContainsRune("!#$%&'*+-.^_`|~", rune(char)) {
			continue
		}
		return false
	}
	return true
}
