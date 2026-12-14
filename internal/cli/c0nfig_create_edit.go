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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/skr/internal/core"
)

const (
	attrServicePrincipalID    = "ServicePrincipalID"
	attrServicePrincipalKeyID = "ServicePrincipalKeyID"

	// attrServicePrincipalKeyKID は SDK v0.5.0 で正規化された KID の属性キーです。
	// 旧キー (ServicePrincipalKeyID) だけを更新すると、正規キーを優先して参照する SDK の読み込み処理で旧 KID が使われ続けるため、保存時に両方のキーへ同じ値を書き込みます。
	attrServicePrincipalKeyKID = "ServicePrincipalKeyKID"

	attrPrivateKeyPEMPath = "PrivateKeyPEMPath"
)

// profileCredentialFlags は、create と edit に共通するサービスプリンシパルキーのフラグです。
type profileCredentialFlags struct {
	ServicePrincipalID  string `name:"service-principal-id" help:"サービスプリンシパル ID。"`
	ServicePrincipalKey string `name:"service-principal-key-id" help:"サービスプリンシパルキーの ID (KID)。"`
	PrivateKeyFile      string `name:"private-key-file" help:"RSA 秘密鍵の PEM ファイルパス。"`
}

// createInput は、profile を新規作成する入力です。
type createInput struct {
	core.NoRequestJSON
	Name string `arg:"" optional:"" help:"Profile 名。省略時は default です。"`
	profileCredentialFlags
	Use bool `name:"use" help:"作成した profile を現在の profile に設定します。"`
}

// Request は、指定された profile 名を検証します。
// 残りの入力は、対話入力で補う場合があるため Call で検証します。
func (c createInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, validateOptionalProfileName(c.Name)
}

// Call は profile を作成し、作成した profile の名前とパスを返します。
// 標準入力と標準出力がどちらも端末の場合は、指定されていない値を対話入力で補います。
func (c createInput) Call(ctx context.Context, store profileStore, _ core.NoRequest) (any, error) {
	prompter := newProfilePrompter(ctx)
	name := c.Name
	if name == "" && prompter.interactive {
		input, err := prompter.profileName("Enter profile name", "default")
		if err != nil {
			return nil, err
		}
		name = input
	}
	if name == "" {
		name = "default"
	}
	if err := validateProfileName(name); err != nil {
		return nil, err
	}

	if _, err := store.Read(name); err == nil {
		return nil, fmt.Errorf("profile %q already exists", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read profile %q: %w", name, err)
	}

	values, err := prompter.collectValues(c.profileCredentialFlags, nil)
	if err != nil {
		return nil, err
	}

	required := []string{attrServicePrincipalID, attrServicePrincipalKeyID, attrPrivateKeyPEMPath}
	if missing := missingKeys(values, required); len(missing) > 0 {
		return nil, fmt.Errorf("missing required values: %s", strings.Join(missing, ", "))
	}

	if err := validatePrivateKeyFile(values[attrPrivateKeyPEMPath].(string)); err != nil {
		return nil, err
	}

	profile := &saclient.Profile{
		Name:       name,
		Attributes: values,
	}
	if err := store.Create(profile); err != nil {
		return nil, fmt.Errorf("create profile %q: %w", name, err)
	}

	if c.Use {
		if err := store.SetCurrentName(name); err != nil {
			return nil, fmt.Errorf("set current profile %q: %w", name, err)
		}
	}

	return core.RawOutput(fmt.Sprintf("Profile %q created: %s\n", name, profile.Pathname())), nil
}

// editInput は、既存 profile を編集する入力です。
type editInput struct {
	core.NoRequestJSON
	Name string `arg:"" optional:"" help:"Profile 名。省略時は現在の profile です。"`
	profileCredentialFlags
	Use bool `name:"use" help:"編集した profile を現在の profile に設定します。"`
}

// Request は、指定された profile 名を検証します。
// 残りの入力は、対話入力で補う場合があるため Call で検証します。
func (c editInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, validateOptionalProfileName(c.Name)
}

// Call は profile を更新し、更新の結果を返します。
// 標準入力と標準出力がどちらも端末の場合は、指定されていない値を対話入力で補います。
func (c editInput) Call(ctx context.Context, store profileStore, _ core.NoRequest) (any, error) {
	prompter := newProfilePrompter(ctx)
	name := c.Name
	if name == "" && prompter.interactive {
		current, _ := store.GetCurrentName()
		input, err := prompter.profileName("Enter profile name", current)
		if err != nil {
			return nil, err
		}
		name = input
	}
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

	existing, err := store.Read(name)
	if err != nil {
		return nil, fmt.Errorf("read profile %q: %w", name, err)
	}
	values, err := prompter.collectValues(c.profileCredentialFlags, existing.Attributes)
	if err != nil {
		return nil, err
	}

	if !prompter.interactive && len(values) == 0 && !c.Use {
		return nil, fmt.Errorf("at least one of --service-principal-id, --service-principal-key-id, or --private-key-file is required")
	}

	if path, ok := values[attrPrivateKeyPEMPath].(string); ok {
		if err := validatePrivateKeyFile(path); err != nil {
			return nil, err
		}
	}

	hasChanges := len(values) > 0
	var pathname string
	if hasChanges {
		updated, err := store.Update(&saclient.Profile{
			Name:       name,
			Attributes: values,
		})
		if err != nil {
			return nil, fmt.Errorf("update profile %q: %w", name, err)
		}
		pathname = updated.Pathname()
	}

	current, err := store.GetCurrentName()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if current != name {
		switchToCurrent := c.Use
		if prompter.interactive && !c.Use {
			switchToCurrent, err = prompter.confirm(fmt.Sprintf("Switch current profile to %q?", name))
			if err != nil {
				return nil, err
			}
		}
		if switchToCurrent {
			if err := store.SetCurrentName(name); err != nil {
				return nil, fmt.Errorf("set current profile %q: %w", name, err)
			}
		}
	}

	if hasChanges {
		return core.RawOutput(fmt.Sprintf("Profile %q updated: %s\n", name, pathname)), nil
	}
	return core.RawOutput(fmt.Sprintf("Profile %q unchanged.\n", name)), nil
}

// profilePrompter は、profile の作成と編集で使う対話入力です。
// 入力は Console の Stdin から読み、プロンプトは従来どおり標準出力 (Console の Stdout) へ書き出します。
type profilePrompter struct {
	reader *bufio.Reader
	out    io.Writer
	// interactive は、標準入力と標準出力がどちらも端末かどうかです。false の場合は対話入力をしません。
	interactive bool
}

func newProfilePrompter(ctx context.Context) profilePrompter {
	console := core.ConsoleFrom(ctx)
	return profilePrompter{
		reader:      bufio.NewReader(console.Stdin),
		out:         console.Stdout,
		interactive: console.StdinIsTerminal && console.StdoutIsTerminal,
	}
}

// collectValues は、フラグと対話入力から profile に保存する値を集めます。
func (p profilePrompter) collectValues(flags profileCredentialFlags, existing map[string]any) (map[string]any, error) {
	values := make(map[string]any)
	if err := p.collectServicePrincipalValue(values, attrServicePrincipalID, "Service Principal ID", flags.ServicePrincipalID, existing); err != nil {
		return nil, err
	}
	if err := p.collectServicePrincipalKIDValue(values, flags.ServicePrincipalKey, existing); err != nil {
		return nil, err
	}
	if err := p.collectPrivateKeyPath(values, flags.PrivateKeyFile, existing); err != nil {
		return nil, err
	}
	return values, nil
}

// collectServicePrincipalKIDValue は KID を旧キー (ServicePrincipalKeyID) と正規キー (ServicePrincipalKeyKID) の両方に保存します。
// SDK は正規キーを優先して参照するため、旧キーだけを更新すると既存プロファイルの編集後に旧 KID が使われ続けます。
// 対話編集時の現在値表示も正規キーを優先し、SDK が認証に使う値と案内が食い違わないようにします。
func (p profilePrompter) collectServicePrincipalKIDValue(values map[string]any, flagValue string, existing map[string]any) error {
	if current := currentServicePrincipalKeyKID(existing); current != "" {
		// 現在値の取得先を正規キー優先に差し替える。collectServicePrincipalValue は指定キーの値のみを参照する。
		existing = map[string]any{attrServicePrincipalKeyID: current}
	}
	if err := p.collectServicePrincipalValue(values, attrServicePrincipalKeyID, "Service Principal Key ID", flagValue, existing); err != nil {
		return err
	}
	if kid, ok := values[attrServicePrincipalKeyID].(string); ok {
		values[attrServicePrincipalKeyKID] = kid
	}
	return nil
}

// currentServicePrincipalKeyKID は対話編集の現在値表示に使う KID を返します。
// SDK は正規キー (ServicePrincipalKeyKID) を優先して参照するため、正規キーが存在する場合はその値を使い、存在しない場合だけ旧キー (ServicePrincipalKeyID) にフォールバックします。
func currentServicePrincipalKeyKID(existing map[string]any) string {
	if v, ok := existing[attrServicePrincipalKeyKID].(string); ok && v != "" {
		return v
	}
	if v, ok := existing[attrServicePrincipalKeyID].(string); ok {
		return v
	}
	return ""
}

func (p profilePrompter) collectServicePrincipalValue(values map[string]any, key, label, flagValue string, existing map[string]any) error {
	if flagValue != "" {
		values[key] = flagValue
		return nil
	}
	if !p.interactive {
		return nil
	}

	current := ""
	if existing != nil {
		if v, ok := existing[key].(string); ok {
			current = v
		}
	}

	change := true
	if current != "" {
		var err error
		change, err = p.confirm(fmt.Sprintf("Change %s (current: %s)?", label, current))
		if err != nil {
			return err
		}
	}

	if !change {
		return nil
	}

	input, err := p.prompt(fmt.Sprintf("Enter %s", label))
	if err != nil {
		return err
	}
	if input != "" {
		values[key] = input
	}
	return nil
}

func (p profilePrompter) collectPrivateKeyPath(values map[string]any, flagValue string, existing map[string]any) error {
	if flagValue != "" {
		values[attrPrivateKeyPEMPath] = flagValue
		return nil
	}
	if !p.interactive {
		return nil
	}

	hasCurrent := false
	if existing != nil {
		if v, ok := existing[attrPrivateKeyPEMPath].(string); ok && v != "" {
			hasCurrent = true
		}
	}

	change := true
	if hasCurrent {
		var err error
		change, err = p.confirm("Change private key file?")
		if err != nil {
			return err
		}
	}

	if !change {
		return nil
	}

	input, err := p.prompt("Enter private key file path")
	if err != nil {
		return err
	}
	if input != "" {
		values[attrPrivateKeyPEMPath] = input
	}
	return nil
}

// validateOptionalProfileName は、profile 名が指定されている場合に検証します。
func validateOptionalProfileName(name string) error {
	if name == "" {
		return nil
	}
	return validateProfileName(name)
}

func validateProfileName(name string) error {
	if name == "" {
		return fmt.Errorf("profile name is required")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("invalid profile name: %q", name)
	}
	if strings.ContainsRune(name, filepath.Separator) || strings.ContainsRune(name, filepath.ListSeparator) {
		return fmt.Errorf("invalid profile name: %q", name)
	}
	return nil
}

func validatePrivateKeyFile(path string) error {
	if path == "" {
		return fmt.Errorf("private key file path is required")
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("private key file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("private key file %q is not a regular file", path)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("private key file %q permissions are too lax (%o): group and other permissions must be disabled", path, info.Mode().Perm())
	}

	//nolint:gosec // 秘密鍵のパスはユーザーが指定したものであり、意図的に読み込みます。
	buf, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read private key file %q: %w", path, err)
	}
	if _, err := jwt.ParseRSAPrivateKeyFromPEM(buf); err != nil {
		return fmt.Errorf("private key file %q is not a valid RSA private key PEM: %w", path, err)
	}
	return nil
}

func (p profilePrompter) prompt(message string) (string, error) {
	if _, err := fmt.Fprintf(p.out, "%s: ", message); err != nil {
		return "", err
	}
	line, err := p.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (p profilePrompter) profileName(message, defaultValue string) (string, error) {
	input, err := p.prompt(fmt.Sprintf("%s [%s]", message, defaultValue))
	if err != nil {
		return "", err
	}
	if input == "" {
		return defaultValue, nil
	}
	return input, nil
}

func (p profilePrompter) confirm(message string) (bool, error) {
	for {
		if _, err := fmt.Fprintf(p.out, "%s [y/N]: ", message); err != nil {
			return false, err
		}
		line, err := p.reader.ReadString('\n')
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		case "n", "no", "":
			return false, nil
		}
	}
}

func missingKeys(values map[string]any, keys []string) []string {
	var missing []string
	for _, key := range keys {
		if values[key] == nil || values[key] == "" {
			missing = append(missing, key)
		}
	}
	return missing
}
