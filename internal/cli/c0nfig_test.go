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
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestRunConfigList(t *testing.T) {
	profileDir := t.TempDir()
	t.Setenv("SAKURA_PROFILE_DIR", profileDir)

	profileOp, err := saclient.NewProfileOp(os.Environ())
	require.NoError(t, err)
	for _, name := range []string{"default", "production", "staging"} {
		require.NoError(t, profileOp.Create(&saclient.Profile{
			Name:       name,
			Attributes: map[string]any{},
		}))
	}
	err = profileOp.SetCurrentName("production")
	require.NoError(t, err)

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"config", "list"}, &stdout, &stderr), "stderr: %s", stderr.String())

	got := stdout.String()
	for _, name := range []string{"default", "production", "staging"} {
		require.Contains(t, got, name, "stdout = %q, want to contain %q", got, name)
	}
	// stdout は bytes.Buffer なので端末判定が false となり、マーカーは出力されない。
	require.NotContains(t, got, "* ", "stdout = %q, want no current-profile marker", got)
	got2 := stderr.String()
	require.Empty(t, got2, "stderr = %q, want empty", got2)
}

func TestRunConfigListWithoutSelection(t *testing.T) {
	profileDir := t.TempDir()
	t.Setenv("SAKURA_PROFILE_DIR", profileDir)

	profileOp, err := saclient.NewProfileOp(os.Environ())
	require.NoError(t, err)
	require.NoError(t, profileOp.Create(&saclient.Profile{
		Name:       "default",
		Attributes: map[string]any{},
	}))

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"config", "list"}, &stdout, &stderr), "stderr: %s", stderr.String())
	if got, want := stdout.String(), "default\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	got := stderr.String()
	require.Empty(t, got, "stderr = %q, want empty", got)
}

func TestRunConfigListWithUnreadableCurrentProfile(t *testing.T) {
	profileDir := t.TempDir()
	t.Setenv("SAKURA_PROFILE_DIR", profileDir)
	err := os.Mkdir(filepath.Join(profileDir, "current"), 0o700)
	require.NoError(t, err)

	var stdout, stderr bytes.Buffer
	require.NotEqual(t, 0, run([]string{"config", "list"}, &stdout, &stderr), "run should fail")
	got := stdout.String()
	require.Empty(t, got, "stdout = %q, want empty", got)
	if got := stderr.String(); got == "" {
		t.Error("stderr is empty, want an error reading the current profile")
	}
}

func TestRunConfigListEmpty(t *testing.T) {
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"config", "list"}, &stdout, &stderr), "stderr: %s", stderr.String())
	got := stdout.String()
	require.Empty(t, got, "stdout = %q, want empty", got)
	got2 := stderr.String()
	require.Empty(t, got2, "stderr = %q, want empty", got2)
}

func writeTestPrivateKey(t *testing.T, dir string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	path := filepath.Join(dir, "key.pem")
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	err = os.WriteFile(path, pem.EncodeToMemory(block), 0o600)
	require.NoError(t, err)
	return path
}

// newTestProfileStore は、一時ディレクトリを保存先とするプロファイルの保存先を返します。
// 環境変数を書き換えずに、入力の型へ直接渡して使います。
func newTestProfileStore(t *testing.T) *saclient.ProfileOp {
	t.Helper()
	store, err := saclient.NewProfileOp([]string{"SAKURA_PROFILE_DIR=" + t.TempDir()})
	require.NoError(t, err)
	return store
}

// createTestProfile は、指定した属性のプロファイルを保存先に作成します。
func createTestProfile(t *testing.T, store *saclient.ProfileOp, name string, attributes map[string]any) {
	t.Helper()
	require.NoError(t, store.Create(&saclient.Profile{Name: name, Attributes: attributes}))
}

// callProfile は、入力の型の Request と Call を呼び出し、標準出力へ書き出す内容とエラーを返します。
// kong を使わず、入力の型に値を設定して確認します。
func callProfile[Op core.Operation[profileStore, core.NoRequest]](ctx context.Context, store profileStore, input Op) (string, error) {
	request, err := input.Request()
	if err != nil {
		return "", err
	}
	result, err := input.Call(ctx, store, request)
	if err != nil || result == nil {
		return "", err
	}
	raw, ok := result.(core.RawOutput)
	if !ok {
		return "", fmt.Errorf("result is %T, want core.RawOutput", result)
	}
	return string(raw), nil
}

// interactiveContext は、標準入力と標準出力がどちらも端末で、answers を順に入力する Console を設定した
// context と、プロンプトの書き出し先を返します。
func interactiveContext(t *testing.T, answers ...string) (context.Context, *bytes.Buffer) {
	t.Helper()
	var prompts bytes.Buffer
	stdin := ""
	for _, answer := range answers {
		stdin += answer + "\n"
	}
	return core.WithConsole(t.Context(), core.Console{
		Stdin:            strings.NewReader(stdin),
		Stdout:           &prompts,
		StdinIsTerminal:  true,
		StdoutIsTerminal: true,
	}), &prompts
}

// failingReadStore は、プロファイルの読み込みが失敗する保存先です。
type failingReadStore struct {
	profileStore
	err error
}

func (s failingReadStore) Read(string) (*saclient.Profile, error) { return nil, s.err }

func TestShowInput(t *testing.T) {
	store := newTestProfileStore(t)
	createTestProfile(t, store, "default", map[string]any{"name": "default"})
	createTestProfile(t, store, "production", map[string]any{"name": "production"})

	// 現在のプロファイルがない場合、名前を省略するとエラーになります
	_, err := callProfile(t.Context(), store, showInput{})
	require.ErrorContains(t, err, "current")

	require.NoError(t, store.SetCurrentName("default"))
	for name, want := range map[string]string{"": "default", "production": "production"} {
		stdout, err := callProfile(t.Context(), store, showInput{Name: name})
		require.NoError(t, err)
		require.True(t, strings.HasSuffix(stdout, "}\n"), "stdout = %q", stdout)
		var attrs map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &attrs))
		require.Equal(t, want, attrs["name"])
	}

	_, err = callProfile(t.Context(), store, showInput{Name: "missing"})
	require.ErrorContains(t, err, "missing")
}

func TestShowInputMasksSensitiveAttributes(t *testing.T) {
	store := newTestProfileStore(t)
	createTestProfile(t, store, "prod", map[string]any{
		"zone":                    "is1a",
		attrServicePrincipalID:    "spid-123",
		attrServicePrincipalKeyID: "kid-456",
		attrPrivateKeyPEMPath:     "/path/to/key.pem",
		"AccessToken":             "token",
		"AccessTokenSecret":       "secret",
		"PrivateKey":              "pem-content",
	})

	stdout, err := callProfile(t.Context(), store, showInput{Name: "prod"})
	require.NoError(t, err)
	var attrs map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &attrs))
	require.Equal(t, "is1a", attrs["zone"])
	require.Equal(t, "spid-123", attrs[attrServicePrincipalID])
	require.Equal(t, "kid-456", attrs[attrServicePrincipalKeyID])
	require.Equal(t, "kid-456", attrs[attrServicePrincipalKeyKID])
	for _, key := range []string{"AccessToken", "AccessTokenSecret", "PrivateKey", attrPrivateKeyPEMPath} {
		require.Equal(t, "(masked)", attrs[key], key)
	}
	for _, secret := range []string{"\"token\"", "\"secret\"", "pem-content", "/path/to/key.pem"} {
		require.NotContains(t, stdout, secret)
	}
}

func TestUseInput(t *testing.T) {
	store := newTestProfileStore(t)

	// 現在のプロファイルがない場合、名前を省略するとエラーになります
	_, err := callProfile(t.Context(), store, useInput{})
	require.ErrorContains(t, err, "current")

	createTestProfile(t, store, "default", map[string]any{})
	createTestProfile(t, store, "production", map[string]any{})
	require.NoError(t, store.SetCurrentName("default"))

	stdout, err := callProfile(t.Context(), store, useInput{Name: "production"})
	require.NoError(t, err)
	require.Empty(t, stdout, "成功時は何も出力しません")
	current, err := store.GetCurrentName()
	require.NoError(t, err)
	require.Equal(t, "production", current)

	// 名前を省略すると、現在のプロファイルを対象にします
	_, err = callProfile(t.Context(), store, useInput{})
	require.NoError(t, err)
	current, err = store.GetCurrentName()
	require.NoError(t, err)
	require.Equal(t, "production", current)

	_, err = callProfile(t.Context(), store, useInput{Name: "missing"})
	require.ErrorContains(t, err, `set current profile "missing"`)
	current, err = store.GetCurrentName()
	require.NoError(t, err)
	require.Equal(t, "production", current, "失敗した場合は切り替えません")
}

func TestProfileInputsRejectInvalidName(t *testing.T) {
	for _, name := range []string{".", "..", "a" + string(filepath.Separator) + "b"} {
		_, err := useInput{Name: name}.Request()
		require.ErrorContains(t, err, "invalid profile name", name)
		_, err = createInput{Name: name}.Request()
		require.ErrorContains(t, err, "invalid profile name", name)
		_, err = editInput{Name: name}.Request()
		require.ErrorContains(t, err, "invalid profile name", name)
	}
}

func TestCreateInput(t *testing.T) {
	store := newTestProfileStore(t)
	keyPath := writeTestPrivateKey(t, t.TempDir())
	flags := profileCredentialFlags{ServicePrincipalID: "spid-123", ServicePrincipalKey: "kid-456", PrivateKeyFile: keyPath}

	stdout, err := callProfile(t.Context(), store, createInput{Name: "prod", profileCredentialFlags: flags})
	require.NoError(t, err)
	profile, err := store.Read("prod")
	require.NoError(t, err)
	// 作成時に表示するパスは、保存先のディレクトリを含まない相対パスです (従来どおり)
	require.Equal(t, fmt.Sprintf("Profile %q created: %s\n", "prod", (&saclient.Profile{Name: "prod"}).Pathname()), stdout)
	// 成功時の表示に ID、KID、秘密鍵のパスを含めません
	for _, value := range []string{"spid-123", "kid-456", keyPath} {
		require.NotContains(t, stdout, value)
	}
	require.Equal(t, "spid-123", profile.Attributes[attrServicePrincipalID])
	require.Equal(t, "kid-456", profile.Attributes[attrServicePrincipalKeyID])
	// KID は旧キーと正規キーの両方に同じ値で保存されます
	require.Equal(t, "kid-456", profile.Attributes[attrServicePrincipalKeyKID])
	require.Equal(t, keyPath, profile.Attributes[attrPrivateKeyPEMPath])
	_, err = store.GetCurrentName()
	require.Error(t, err, "--use を指定しない場合は現在のプロファイルを設定しません")

	// 同名のプロファイルがある場合は上書きしません
	_, err = callProfile(t.Context(), store, createInput{Name: "prod", profileCredentialFlags: flags})
	require.EqualError(t, err, `profile "prod" already exists`)

	// 名前を省略すると default を作成し、--use で現在のプロファイルに設定します
	_, err = callProfile(t.Context(), store, createInput{profileCredentialFlags: flags, Use: true})
	require.NoError(t, err)
	current, err := store.GetCurrentName()
	require.NoError(t, err)
	require.Equal(t, "default", current)
}

func TestCreateInputRejectsIncompleteOrInvalidValues(t *testing.T) {
	dir := t.TempDir()
	keyPath := writeTestPrivateKey(t, dir)
	invalidKey := filepath.Join(dir, "invalid.pem")
	require.NoError(t, os.WriteFile(invalidKey, []byte("not a key"), 0o600))

	for _, test := range []struct {
		name  string
		flags profileCredentialFlags
		want  string
	}{
		{"ID なし", profileCredentialFlags{ServicePrincipalKey: "kid", PrivateKeyFile: keyPath}, "missing required values: ServicePrincipalID"},
		{"KID なし", profileCredentialFlags{ServicePrincipalID: "spid", PrivateKeyFile: keyPath}, "missing required values: ServicePrincipalKeyID"},
		{"秘密鍵なし", profileCredentialFlags{ServicePrincipalID: "spid", ServicePrincipalKey: "kid"}, "missing required values: PrivateKeyPEMPath"},
		{"秘密鍵ではないファイル", profileCredentialFlags{ServicePrincipalID: "spid", ServicePrincipalKey: "kid", PrivateKeyFile: invalidKey}, "is not a valid RSA private key PEM"},
		{"存在しないファイル", profileCredentialFlags{ServicePrincipalID: "spid", ServicePrincipalKey: "kid", PrivateKeyFile: filepath.Join(dir, "missing.pem")}, "private key file"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newTestProfileStore(t)
			_, err := callProfile(t.Context(), store, createInput{Name: "prod", profileCredentialFlags: test.flags})
			require.ErrorContains(t, err, test.want)
			_, err = store.Read("prod")
			require.ErrorIs(t, err, os.ErrNotExist, "失敗した場合はプロファイルを作成しません")
		})
	}
}

func TestCreateInputReportsProfileReadFailure(t *testing.T) {
	store := failingReadStore{profileStore: newTestProfileStore(t), err: errors.New("permission denied")}
	_, err := callProfile(t.Context(), store, createInput{Name: "prod"})
	require.EqualError(t, err, `read profile "prod": permission denied`)
}

func TestCreateInputInsecurePrivateKeyPermissionsFail(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("private key permission validation is not supported on Windows")
	}
	store := newTestProfileStore(t)
	keyPath := writeTestPrivateKey(t, t.TempDir())
	require.NoError(t, os.Chmod(keyPath, 0o644)) // #nosec G302 -- 緩いパーミッションは意図的なものであり、このテストは CLI が安全でない秘密鍵ファイルを拒否することを検証する。

	flags := profileCredentialFlags{ServicePrincipalID: "spid-123", ServicePrincipalKey: "kid-456", PrivateKeyFile: keyPath}
	_, err := callProfile(t.Context(), store, createInput{Name: "prod", profileCredentialFlags: flags})
	require.ErrorContains(t, err, "permissions are too lax")
	_, err = store.Read("prod")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCreateInputInteractive(t *testing.T) {
	store := newTestProfileStore(t)
	keyPath := writeTestPrivateKey(t, t.TempDir())

	// 名前は空の入力で既定値を使い、ID はフラグで指定済みのため尋ねません
	ctx, prompts := interactiveContext(t, "", "kid-456", keyPath)
	stdout, err := callProfile(ctx, store, createInput{ServicePrincipalID: "spid-123"})
	require.NoError(t, err)
	require.Equal(t, "Enter profile name [default]: Enter Service Principal Key ID: Enter private key file path: ", prompts.String())
	require.Contains(t, stdout, `Profile "default" created: `)

	profile, err := store.Read("default")
	require.NoError(t, err)
	require.Equal(t, "spid-123", profile.Attributes[attrServicePrincipalID])
	require.Equal(t, "kid-456", profile.Attributes[attrServicePrincipalKeyID])
	require.Equal(t, "kid-456", profile.Attributes[attrServicePrincipalKeyKID])
	require.Equal(t, keyPath, profile.Attributes[attrPrivateKeyPEMPath])

	// 対話入力で指定した名前も検証します
	ctx, _ = interactiveContext(t, "..")
	_, err = callProfile(ctx, store, createInput{})
	require.ErrorContains(t, err, "invalid profile name")

	// 入力が途中で終わった場合はエラーにし、プロファイルを作成しません
	ctx, _ = interactiveContext(t, "prod", "spid")
	_, err = callProfile(ctx, store, createInput{})
	require.ErrorIs(t, err, io.EOF)
	_, err = store.Read("prod")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestEditInput(t *testing.T) {
	store := newTestProfileStore(t)
	oldKey := writeTestPrivateKey(t, t.TempDir())
	newKey := writeTestPrivateKey(t, t.TempDir())
	createTestProfile(t, store, "prod", map[string]any{
		attrServicePrincipalID:    "old-spid",
		attrServicePrincipalKeyID: "old-kid",
		attrPrivateKeyPEMPath:     oldKey,
		"zone":                    "is1a",
	})
	require.NoError(t, store.SetCurrentName("prod"))

	// 名前を省略すると現在のプロファイルを編集し、指定した項目だけを更新します
	stdout, err := callProfile(t.Context(), store, editInput{ServicePrincipalKey: "new-kid", PrivateKeyFile: newKey})
	require.NoError(t, err)
	profile, err := store.Read("prod")
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("Profile %q updated: %s\n", "prod", profile.Pathname()), stdout)
	require.Equal(t, "old-spid", profile.Attributes[attrServicePrincipalID])
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyID])
	// 旧形式 (ServicePrincipalKeyID のみ) のプロファイルでも、正規キー (ServicePrincipalKeyKID) が更新されます
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyKID])
	require.Equal(t, newKey, profile.Attributes[attrPrivateKeyPEMPath])
	require.Equal(t, "is1a", profile.Attributes["zone"])

	// 対話を使わない場合は、1 項目以上の指定か --use が必要です
	_, err = callProfile(t.Context(), store, editInput{})
	require.ErrorContains(t, err, "at least one of --service-principal-id")

	_, err = callProfile(t.Context(), store, editInput{Name: "missing", Use: true})
	require.ErrorContains(t, err, `read profile "missing"`)
}

// SDK v0.5.0 は旧 ServicePrincipalKeyID から ServicePrincipalKeyKID を補完するため、
// 旧キーだけを更新すると編集後も認証に使う KID が旧値のまま残ります。旧形式のプロファイルを編集した場合も
// SDK が参照する正規キー (ServicePrincipalKeyKID) が更新されることを確認します。
func TestEditInputUpdatesServicePrincipalKeyKIDFromLegacyProfile(t *testing.T) {
	store := newTestProfileStore(t)
	keyPath := writeTestPrivateKey(t, t.TempDir())
	// 旧バージョンで作成されたプロファイルを想定し、正規キー (ServicePrincipalKeyKID) を持たない状態で作成します
	createTestProfile(t, store, "legacy", map[string]any{
		attrServicePrincipalID:    "old-spid",
		attrServicePrincipalKeyID: "old-kid",
		attrPrivateKeyPEMPath:     keyPath,
	})
	// 旧キーのみの状態では SDK の認証設定も旧 KID を参照します
	legacy, err := store.Read("legacy")
	require.NoError(t, err)
	kid, ok := legacy.Credentials.ServicePrincipalKeyKID.Get()
	require.True(t, ok)
	require.Equal(t, "old-kid", kid)

	_, err = callProfile(t.Context(), store, editInput{Name: "legacy", ServicePrincipalKey: "new-kid"})
	require.NoError(t, err)

	profile, err := store.Read("legacy")
	require.NoError(t, err)
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyID])
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyKID])
	// 編集・再読み込み後に SDK が参照する正規キーの KID も更新されています
	kid, ok = profile.Credentials.ServicePrincipalKeyKID.Get()
	require.True(t, ok, "Credentials.ServicePrincipalKeyKID should be set after editing a legacy profile")
	require.Equal(t, "new-kid", kid)
}

func TestEditInputInsecurePrivateKeyPermissionsFail(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("private key permission validation is not supported on Windows")
	}
	store := newTestProfileStore(t)
	dir := t.TempDir()
	oldKey := writeTestPrivateKey(t, dir)
	newKey := filepath.Join(dir, "insecure.pem")
	require.NoError(t, os.WriteFile(newKey, []byte("not used"), 0o644)) // #nosec G306 -- 緩いパーミッションは意図的なものであり、このテストは CLI が安全でない秘密鍵ファイルを拒否することを検証する。
	createTestProfile(t, store, "prod", map[string]any{
		attrServicePrincipalID:    "old-spid",
		attrServicePrincipalKeyID: "old-kid",
		attrPrivateKeyPEMPath:     oldKey,
	})

	_, err := callProfile(t.Context(), store, editInput{Name: "prod", PrivateKeyFile: newKey})
	require.ErrorContains(t, err, "permissions are too lax")
	profile, err := store.Read("prod")
	require.NoError(t, err)
	require.Equal(t, oldKey, profile.Attributes[attrPrivateKeyPEMPath])
}

func TestEditInputUseSwitchesCurrent(t *testing.T) {
	keyPath := writeTestPrivateKey(t, t.TempDir())
	for _, test := range []struct {
		name  string
		flags profileCredentialFlags
		want  string
	}{
		{"変更あり", profileCredentialFlags{ServicePrincipalID: "new-spid"}, `Profile "prod" updated: `},
		{"変更なし", profileCredentialFlags{}, "Profile \"prod\" unchanged.\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newTestProfileStore(t)
			for _, name := range []string{"default", "prod"} {
				createTestProfile(t, store, name, map[string]any{attrServicePrincipalID: "spid", attrServicePrincipalKeyID: "kid", attrPrivateKeyPEMPath: keyPath})
			}
			require.NoError(t, store.SetCurrentName("default"))

			stdout, err := callProfile(t.Context(), store, editInput{Name: "prod", profileCredentialFlags: test.flags, Use: true})
			require.NoError(t, err)
			require.Contains(t, stdout, test.want)
			current, err := store.GetCurrentName()
			require.NoError(t, err)
			require.Equal(t, "prod", current)
		})
	}
}

func TestEditInputInteractive(t *testing.T) {
	store := newTestProfileStore(t)
	keyPath := writeTestPrivateKey(t, t.TempDir())
	for _, name := range []string{"default", "prod"} {
		createTestProfile(t, store, name, map[string]any{
			attrServicePrincipalID:     "old-spid",
			attrServicePrincipalKeyID:  "legacy-kid",
			attrServicePrincipalKeyKID: "canonical-kid",
			attrPrivateKeyPEMPath:      keyPath,
		})
	}
	require.NoError(t, store.SetCurrentName("default"))

	// 対象は現在のプロファイル (空の入力)、ID は変更せず、KID だけを変更し、秘密鍵は維持します。
	// 判定できない応答は聞き直します。現在のプロファイルを編集した場合は、切り替えを確認しません。
	ctx, prompts := interactiveContext(t, "", "n", "maybe", "yes", "new-kid", "")
	stdout, err := callProfile(ctx, store, editInput{})
	require.NoError(t, err)
	require.Equal(t, strings.Join([]string{
		"Enter profile name [default]: ",
		"Change Service Principal ID (current: old-spid)? [y/N]: ",
		// 現在値は、SDK が認証に使う正規キーの値を表示します
		"Change Service Principal Key ID (current: canonical-kid)? [y/N]: ",
		"Change Service Principal Key ID (current: canonical-kid)? [y/N]: ",
		"Enter Service Principal Key ID: ",
		// 秘密鍵ファイルのパスは表示しません
		"Change private key file? [y/N]: ",
	}, ""), prompts.String())
	require.Contains(t, stdout, `Profile "default" updated: `)
	profile, err := store.Read("default")
	require.NoError(t, err)
	require.Equal(t, "old-spid", profile.Attributes[attrServicePrincipalID])
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyID])
	require.Equal(t, "new-kid", profile.Attributes[attrServicePrincipalKeyKID])
	require.Equal(t, keyPath, profile.Attributes[attrPrivateKeyPEMPath])

	// 現在のプロファイル以外を編集した場合は、変更がなくても切り替えを確認します
	for answer, want := range map[string]string{"n": "default", "y": "prod"} {
		require.NoError(t, store.SetCurrentName("default"))
		ctx, prompts = interactiveContext(t, "n", "n", "n", answer)
		stdout, err = callProfile(ctx, store, editInput{Name: "prod"})
		require.NoError(t, err)
		require.Equal(t, "Profile \"prod\" unchanged.\n", stdout)
		require.True(t, strings.HasSuffix(prompts.String(), `Switch current profile to "prod"? [y/N]: `), "prompts = %q", prompts.String())
		current, err := store.GetCurrentName()
		require.NoError(t, err)
		require.Equal(t, want, current)
	}

	// --use を指定した場合は、確認せずに切り替えます
	require.NoError(t, store.SetCurrentName("default"))
	ctx, prompts = interactiveContext(t, "n", "n", "n")
	_, err = callProfile(ctx, store, editInput{Name: "prod", Use: true})
	require.NoError(t, err)
	require.NotContains(t, prompts.String(), "Switch current profile")
	current, err := store.GetCurrentName()
	require.NoError(t, err)
	require.Equal(t, "prod", current)
}

// 対話編集時に表示する KID の現在値は、SDK が認証に使う正規キー (ServicePrincipalKeyKID) を優先する。
func TestCurrentServicePrincipalKeyKID(t *testing.T) {
	tests := []struct {
		name     string
		existing map[string]any
		want     string
	}{
		{"正規キーのみ", map[string]any{attrServicePrincipalKeyKID: "canonical-kid"}, "canonical-kid"},
		{"正規キーを優先", map[string]any{attrServicePrincipalKeyID: "legacy-kid", attrServicePrincipalKeyKID: "canonical-kid"}, "canonical-kid"},
		{"旧キーへフォールバック", map[string]any{attrServicePrincipalKeyID: "legacy-kid"}, "legacy-kid"},
		{"空の正規キーは無視", map[string]any{attrServicePrincipalKeyID: "legacy-kid", attrServicePrincipalKeyKID: ""}, "legacy-kid"},
		{"既存値なし", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, currentServicePrincipalKeyKID(tt.existing))
		})
	}
}

// CLI から起動したときの配線を確認します。SAKURA_PROFILE_DIR のプロファイルを操作し、結果を標準出力へ、
// エラーを標準エラーへ書き出します。これらのコマンドは --query を受け付けますが、出力には適用せず、
// 式の検証もしません。端末ではない入出力では対話入力をしません。
func TestRunConfigCommandsWiring(t *testing.T) {
	profileDir := t.TempDir()
	t.Setenv("SAKURA_PROFILE_DIR", profileDir)
	keyPath := writeTestPrivateKey(t, profileDir)
	profileOp, err := saclient.NewProfileOp(os.Environ())
	require.NoError(t, err)

	runConfig := func(wantCode int, args ...string) (string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		require.Equal(t, wantCode, run(append([]string{"config"}, args...), &stdout, &stderr), "stderr: %s", stderr.String())
		return stdout.String(), stderr.String()
	}

	stdout, stderr := runConfig(0, "create", "prod",
		"--service-principal-id", "spid-123", "--service-principal-key-id", "kid-456", "--private-key-file", keyPath, "--query", "[")
	profile, err := profileOp.Read("prod")
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("Profile %q created: %s\n", "prod", (&saclient.Profile{Name: "prod"}).Pathname()), stdout)
	require.Empty(t, stderr)

	stdout, stderr = runConfig(0, "use", "prod")
	require.Empty(t, stdout)
	require.Empty(t, stderr)

	stdout, stderr = runConfig(0, "edit", "--service-principal-id", "spid-789")
	require.Equal(t, fmt.Sprintf("Profile %q updated: %s\n", "prod", profile.Pathname()), stdout)
	require.Empty(t, stderr)

	// show は整形済みの JSON をそのまま書き出し、--query を適用しません
	stdout, stderr = runConfig(0, "show", "--query", ".ServicePrincipalID")
	require.Empty(t, stderr)
	require.True(t, strings.HasPrefix(stdout, "{\n  \""), "stdout = %q", stdout)
	var attrs map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &attrs))
	require.Equal(t, "spid-789", attrs[attrServicePrincipalID])
	require.Equal(t, "(masked)", attrs[attrPrivateKeyPEMPath])

	// 端末ではないため対話入力をせず、指定がなければエラーで終了します
	stdout, stderr = runConfig(1, "edit")
	require.Empty(t, stdout)
	require.Contains(t, stderr, "at least one of --service-principal-id")

	stdout, stderr = runConfig(1, "show", "missing")
	require.Empty(t, stdout)
	require.Contains(t, stderr, "missing")
}
