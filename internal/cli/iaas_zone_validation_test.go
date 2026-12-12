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
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/apigen"
	"github.com/sacloud/skr/internal/iaas/serverapi"
)

// TestIaaSCommonZoneValidation は、単一ゾーンを対象とする IaaS の生成操作すべてで、
// 設定の validate_zone が有効であることを確認します。
// 検証コードの生成と呼び出し順は internal/apigen のテスト、検証の内容は internal/iaas/zones の
// テストで確認するため、ここでは操作ごとに CLI を起動しません。
func TestIaaSCommonZoneValidation(t *testing.T) {
	resources := []struct {
		name    string
		config  string
		command string
	}{
		{name: "archive", config: "iaas-archive", command: "archive"},
		{name: "disk", config: "iaas-disk", command: "disk"},
		{name: "diskplan", config: "iaas-product-disk", command: "product disk"},
		{name: "internetplan", config: "iaas-product-internet", command: "product internet"},
		{name: "packetfilter", config: "iaas-packetfilter", command: "packetfilter"},
		{name: "privatehostplan", config: "iaas-product-privatehost", command: "product privatehost"},
		{name: "server", config: "iaas-server", command: "server"},
		{name: "serverplan", config: "iaas-product-server", command: "product server"},
		{name: "switch", config: "iaas-switch", command: "switch"},
	}
	for _, resource := range resources {
		data, err := os.ReadFile(repositoryPath("api/commands/" + resource.config + ".json"))
		require.NoError(t, err, "read %s config", resource.name)
		config, err := apigen.DecodeConfig(data, apigen.ModeIaaS)
		require.NoError(t, err, "decode %s config", resource.name)
		for _, operation := range config.Operations {
			if operation.Handwritten {
				continue
			}
			if !operation.ValidateZone {
				require.Fail(t, "common zone validation is not enabled", "%s %s", resource.name, operation.Name)
			}
		}
	}
}

func TestServerBootCommonZoneValidation(t *testing.T) {
	for _, zone := range []string{"", "all"} {
		t.Run(zone, func(t *testing.T) {
			commandLine := newCLI()
			factoryCalled := false
			commandLine.IaaSAPI.Server = serverapi.NewCommands(serverapi.Runtime{}, func() (serverapi.API, error) {
				factoryCalled = true
				return nil, errors.New("unexpected API setup")
			})
			var stdout, stderr bytes.Buffer
			code := runCLI([]string{"iaas-api", "server", "boot", "--zone", zone, "--id", "123"}, &stdout, &stderr, commandLine)
			want := "Zone が必要です"
			if zone == "all" {
				want = `Zone に "all"`
			}
			require.Equal(t, 1, code, "boot should fail with a zone error")
			require.Empty(t, stdout, "boot zone error should not write output")
			require.Contains(t, stderr.String(), want, "boot zone error %q", stderr.String())
			require.False(t, factoryCalled, "the API factory should not be called before zone validation")
		})
	}
}
