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
	"context"
	"os"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/skr/internal/apigen"
	"github.com/sacloud/skr/internal/iaas/serverapi"
	"github.com/stretchr/testify/require"
)

// TestIaaSRequestBodyValidationIsDelegated は、IaaS の生成操作がリクエスト本文の検証を API 側に任せ、
// 設定に request_validator を持たないことを確認します。例外は不明な OSType を拒否する Archive の Find だけです。
// 検証関数の呼び出しコードの生成は internal/apigen のテスト、request_transform などの手書きの処理は
// 各 package のテストで確認するため、ここでは操作ごとに CLI を起動しません。
func TestIaaSRequestBodyValidationIsDelegated(t *testing.T) {
	resources := []struct {
		name   string
		config string
	}{
		{name: "archive", config: "iaas-archive"},
		{name: "disk", config: "iaas-disk"},
		{name: "diskplan", config: "iaas-product-disk"},
		{name: "packetfilter", config: "iaas-packetfilter"},
		{name: "server", config: "iaas-server"},
		{name: "serverplan", config: "iaas-product-server"},
		{name: "switch", config: "iaas-switch"},
	}
	for _, resource := range resources {
		data, err := os.ReadFile(repositoryPath("api/commands/" + resource.config + ".json"))
		require.NoError(t, err)
		config, err := apigen.DecodeConfig(data, apigen.ModeIaaS)
		require.NoError(t, err)
		for _, operation := range config.Operations {
			if resource.name == "archive" && operation.Name == "Find" {
				require.Equal(t, "ValidateFindRequest", operation.RequestValidator, "Archive Find must retain unknown OSType validation")
				continue
			}
			require.Empty(t, operation.RequestValidator, "%s %s still configures a body validator", resource.name, operation.Name)
		}
	}
}

type serverAPITestDouble struct {
	findRequests  []serverapi.FindRequest
	readRequest   *serverapi.ReadRequest
	createRequest *serverapi.CreateRequest
	bootRequest   *serverapi.BootRequest
	updateRequest *serverapi.UpdateRequest
	deleteRequest *serverapi.DeleteRequest
}

func (api *serverAPITestDouble) FindWithContext(_ context.Context, request *serverapi.FindRequest) ([]*iaas.Server, error) {
	api.findRequests = append(api.findRequests, *request)
	return []*iaas.Server{{ID: 123, Name: request.Zone}}, nil
}

func (api *serverAPITestDouble) ReadWithContext(_ context.Context, request *serverapi.ReadRequest) (*iaas.Server, error) {
	api.readRequest = request
	return &iaas.Server{ID: request.ID, Name: "server"}, nil
}

func (api *serverAPITestDouble) CreateWithContext(_ context.Context, request *serverapi.CreateRequest) (*iaas.Server, error) {
	api.createRequest = request
	return &iaas.Server{ID: 123, Name: request.Name}, nil
}

func (api *serverAPITestDouble) BootWithContext(_ context.Context, request *serverapi.BootRequest) error {
	api.bootRequest = request
	return nil
}

func (api *serverAPITestDouble) UpdateWithContext(_ context.Context, request *serverapi.UpdateRequest) (*iaas.Server, error) {
	api.updateRequest = request
	return &iaas.Server{ID: request.ID, Name: "renamed"}, nil
}

func (api *serverAPITestDouble) DeleteWithContext(_ context.Context, request *serverapi.DeleteRequest) error {
	api.deleteRequest = request
	return nil
}
