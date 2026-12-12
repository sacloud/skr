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
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sacloud/skr/internal/apigen"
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
			// handwritten_input の操作は入力の型の Request でゾーンを検証し、その単体テストで確認します。
			if operation.Handwritten || operation.HandwrittenInput {
				continue
			}
			if !operation.ValidateZone {
				require.Fail(t, "common zone validation is not enabled", "%s %s", resource.name, operation.Name)
			}
		}
	}
}
