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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/skr/internal/core"
)

// listInput は config list の入力です。
type listInput struct {
	core.NoRequestJSON
}

// Request は、検証する入力がないため何もしません。
func (listInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

// Call は、プロファイル名の一覧を 1 行ずつ返します。
// 標準入力と標準出力がどちらも端末のときは、現在のプロファイルに印を付けます。
func (listInput) Call(ctx context.Context, store profileStore, _ core.NoRequest) (any, error) {
	names, err := store.List()
	if err != nil {
		return nil, err
	}
	current, err := store.GetCurrentName()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	console := core.ConsoleFrom(ctx)
	mark := console.StdinIsTerminal && console.StdoutIsTerminal
	var out bytes.Buffer
	for _, name := range names {
		if name == current && mark {
			fmt.Fprintf(&out, "* %s\n", name)
		} else {
			fmt.Fprintln(&out, name)
		}
	}
	return core.RawOutput(out.Bytes()), nil
}

// currentInput は config current の入力です。
type currentInput struct {
	core.NoRequestJSON
}

// Request は、検証する入力がないため何もしません。
func (currentInput) Request() (core.NoRequest, error) { return core.NoRequest{}, nil }

// Call は、現在のプロファイル名を返します。
func (currentInput) Call(_ context.Context, store profileStore, _ core.NoRequest) (any, error) {
	name, err := store.GetCurrentName()
	if err != nil {
		return nil, err
	}
	return core.RawOutput(name + "\n"), nil
}

// profileStore は、プロファイルの保存先です。
// config の各コマンドが外部に依存するのはこの保存先だけで、テストでは差し替えます。
type profileStore interface {
	List() ([]string, error)
	GetCurrentName() (string, error)
	SetCurrentName(name string) error
	Read(name string) (*saclient.Profile, error)
	Create(profile *saclient.Profile) error
	Update(profile *saclient.Profile) (*saclient.Profile, error)
}

// newProfileStore は、環境変数で決まるプロファイルディレクトリを保存先として返します。
func newProfileStore() (profileStore, error) {
	profileOp, err := saclient.NewProfileOp(os.Environ())
	if err != nil {
		return nil, err
	}
	return profileOp, nil
}

func (c *cli) initConfig() {
	core.Bind(&c.Config.Current, apiRuntime(), newProfileStore)
	core.Bind(&c.Config.List, apiRuntime(), newProfileStore)
	core.Bind(&c.Config.Show, apiRuntime(), newProfileStore)
	core.Bind(&c.Config.Create, apiRuntime(), newProfileStore)
	core.Bind(&c.Config.Edit, apiRuntime(), newProfileStore)
	core.Bind(&c.Config.Use, apiRuntime(), newProfileStore)
}

// showInput は、プロファイルの内容を表示する入力です。
type showInput struct {
	core.NoRequestJSON
	Name string `arg:"" optional:"" help:"Profile name to show. Defaults to the current profile."`
}

// Request は検証する入力を持たないため、何もしません。
func (c showInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は、秘密情報を伏せたプロファイルの内容を JSON で返します。
// 出力の整形は通さないため、--query と --query-raw は適用されません。
func (c showInput) Call(_ context.Context, store profileStore, _ core.NoRequest) (any, error) {
	name := c.Name
	if name == "" {
		current, err := store.GetCurrentName()
		if err != nil {
			return nil, err
		}
		name = current
	}

	profile, err := store.Read(name)
	if err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(maskSensitiveAttributes(profile.Attributes), "", "  ")
	if err != nil {
		return nil, err
	}
	return core.RawOutput(append(data, '\n')), nil
}

var sensitiveProfileAttributes = []string{"AccessToken", "AccessTokenSecret", "PrivateKey", "PrivateKeyPEMPath"}

func maskSensitiveAttributes(attrs map[string]any) map[string]any {
	if attrs == nil {
		return nil
	}
	masked := make(map[string]any, len(attrs))
	for k, v := range attrs {
		if isSensitiveAttribute(k) {
			if v != nil && v != "" {
				masked[k] = "(masked)"
				continue
			}
		}
		masked[k] = v
	}
	return masked
}

func isSensitiveAttribute(key string) bool {
	return slices.Contains(sensitiveProfileAttributes, key)
}

// useInput は、現在のプロファイルを切り替える入力です。
type useInput struct {
	core.NoRequestJSON
	Name string `arg:"" optional:"" help:"Profile name to set as current. Defaults to the current profile."`
}

// Request は、指定されたプロファイル名を検証します。
func (c useInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, validateOptionalProfileName(c.Name)
}

// Call は、現在のプロファイルを切り替えます。成功時は何も出力しません。
func (c useInput) Call(_ context.Context, store profileStore, _ core.NoRequest) (any, error) {
	name := c.Name
	if name == "" {
		current, err := store.GetCurrentName()
		if err != nil {
			return nil, err
		}
		name = current
	}
	if err := validateProfileName(name); err != nil {
		return nil, err
	}

	if err := store.SetCurrentName(name); err != nil {
		return nil, fmt.Errorf("set current profile %q: %w", name, err)
	}
	return nil, nil
}
