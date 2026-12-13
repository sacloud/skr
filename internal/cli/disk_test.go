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

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	diskapi "github.com/sacloud/skr/internal/iaas/diskapi"
)

// diskAPITestDouble は、Disk API へのリクエストを記録するテスト用の実装です。
// 他のリソースのテストが、Disk API を呼び出さないことの確認に使います。
type diskAPITestDouble struct {
	findRequests  []diskapi.FindRequest
	readRequest   *diskapi.ReadRequest
	createRequest *diskapi.CreateRequest
	updateRequest *diskapi.UpdateRequest
	deleteRequest *diskapi.DeleteRequest
}

func (api *diskAPITestDouble) FindWithContext(_ context.Context, request *diskapi.FindRequest) ([]*iaas.Disk, error) {
	api.findRequests = append(api.findRequests, *request)
	return []*iaas.Disk{{ID: 123, Name: request.Zone, SizeMB: 20480}}, nil
}

func (api *diskAPITestDouble) ReadWithContext(_ context.Context, request *diskapi.ReadRequest) (*iaas.Disk, error) {
	api.readRequest = request
	return &iaas.Disk{ID: request.ID, Name: "test-disk"}, nil
}

func (api *diskAPITestDouble) CreateWithContext(_ context.Context, request *diskapi.CreateRequest) (*iaas.Disk, error) {
	api.createRequest = request
	return &iaas.Disk{ID: 123, Name: request.Name}, nil
}

func (api *diskAPITestDouble) UpdateWithContext(_ context.Context, request *diskapi.UpdateRequest) (*iaas.Disk, error) {
	api.updateRequest = request
	name := "test-disk"
	if request.Name != nil {
		name = *request.Name
	}
	return &iaas.Disk{ID: request.ID, Name: name}, nil
}

func (api *diskAPITestDouble) DeleteWithContext(_ context.Context, request *diskapi.DeleteRequest) error {
	api.deleteRequest = request
	return nil
}
