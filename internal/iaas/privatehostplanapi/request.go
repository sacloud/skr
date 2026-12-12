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

package privatehostplanapi

import (
	"fmt"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/iaas/findrequest"
)

// FindRequest は Find のリクエストです。検索条件の読み込みと変換は findrequest が共有します。
type FindRequest = findrequest.ZoneRequest

type ReadRequest struct {
	Zone string
	ID   types.ID
}

func (request *ReadRequest) Validate() error {
	if request.ID <= 0 {
		return fmt.Errorf("ID is required")
	}
	return nil
}

type FindResult struct {
	Total            int                     `json:"Total"`
	From             int                     `json:"From"`
	Count            int                     `json:"Count"`
	PrivateHostPlans []*iaas.PrivateHostPlan `json:"PrivateHostPlans"`
}
