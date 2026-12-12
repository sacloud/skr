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

package nfs

import (
	"context"
	"fmt"

	"github.com/sacloud/skr/internal/core"
)

// ServiceFactory は API クライアントを構築して Service を返します。
type ServiceFactory func() (*Service, error)

// Commands は skr nfs 配下のコマンド群です。
type Commands struct {
	Plans core.Command[*Service, plansRequest, PlansInput] `cmd:"" name:"plans" help:"ゾーンで利用できる NFS プランの一覧を表示します。ストレージ種別 (SSD / HDD) とディスク容量ごとに、skr nfs-api create の --plan-id に指定するプラン ID を出力します。省略時は利用可能 (available) なプランのみを出力し、--all で利用不可 (disabled) のプランも含めます。"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory ServiceFactory) Commands {
	var commands Commands
	core.Bind(&commands.Plans, runtime, factory)
	return commands
}

// PlansInput はゾーンの NFS プラン一覧を表示する入力です。
type PlansInput struct {
	core.NoRequestJSON

	Zone string `flag:"" name:"zone" required:"" placeholder:"ZONE" help:"必須: プラン一覧を取得するゾーン名 (is1a など)。"`
	All  bool   `flag:"" name:"all" help:"利用不可 (disabled) のプランも含めて出力します。省略時は利用可能 (available) なプランのみを出力します。"`
}

// plansRequest は service 層へ渡す NFS プラン一覧の取得条件です。
type plansRequest struct {
	zone string
	all  bool
}

// Request は入力を検証して、service 層へのリクエストを組み立てます。
func (in PlansInput) Request() (plansRequest, error) {
	if in.Zone == "" {
		return plansRequest{}, fmt.Errorf("ゾーンを指定してください")
	}
	return plansRequest{zone: in.Zone, all: in.All}, nil
}

// Call はゾーンの NFS プラン一覧を取得します。
func (in PlansInput) Call(ctx context.Context, svc *Service, request plansRequest) (any, error) {
	return svc.ListPlans(ctx, request.zone, request.all)
}
