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

package databaseapi

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/helper/power"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/helper/wait"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
)

// databaseAPI は生成コマンドが使う API 実装です。
// すべての操作で api 層の DatabaseOp を直接呼び出し、service 層は使いません。
// 削除・起動・シャットダウンのワークフロー (強制終了と停止・起動待ち) もこの層で実装します。
type databaseAPI struct {
	op iaas.DatabaseAPI
}

// NewAPI は生成コマンドが使う API 実装を構築します。wiring の sdk_factory から呼ばれます。
func NewAPI(caller iaas.APICaller) API {
	return &databaseAPI{op: iaas.NewDatabaseOp(caller)}
}

// Find は api 層の DatabaseOp.Find を直接呼び出します。名前とタグの検索条件は
// api 層の FindCondition に変換します。単一名の部分一致検索は Names の1要素に変換します。
func (a *databaseAPI) FindWithContext(ctx context.Context, req *FindRequest) ([]*iaas.Database, error) {
	condition := &iaas.FindCondition{
		Filter: map[search.FilterKey]any{},
	}
	if len(req.Names) > 0 {
		condition.Filter[search.Key("Name")] = search.AndEqual(req.Names...)
	}
	if len(req.Tags) > 0 {
		condition.Filter[search.Key("Tags.Name")] = search.TagsAndEqual(req.Tags...)
	}
	condition.Sort = req.Sort
	condition.Count = req.Count
	condition.From = req.From
	found, err := a.op.Find(ctx, req.Zone, condition)
	if err != nil {
		return nil, err
	}
	return found.Databases, nil
}

// Read は api 層の DatabaseOp.Read を直接呼び出します。
func (a *databaseAPI) ReadWithContext(ctx context.Context, req *ReadRequest) (*iaas.Database, error) {
	return a.op.Read(ctx, req.Zone, req.ID)
}

// Delete は削除のワークフローを含めて api 層の DatabaseOp を呼び出します。
// 電源が起動中で Force が指定されていない場合はエラーにし、Force の場合は
// 強制終了してから停止を待ち、その後削除します。FailIfNotFound を指定しない場合、
// 対象が見つからないときはエラーにしません。
func (a *databaseAPI) DeleteWithContext(ctx context.Context, req *DeleteRequest) error {
	target, err := a.op.Read(ctx, req.Zone, req.ID)
	if err != nil {
		return handleNotFoundError(err, !req.FailIfNotFound)
	}
	if !req.Force && target.InstanceStatus.IsUp() {
		return fmt.Errorf("target %s:%q has not yet shut down", req.Zone, req.ID)
	}
	if target.InstanceStatus.IsUp() {
		if err := a.op.Shutdown(ctx, req.Zone, req.ID, &iaas.ShutdownOption{Force: true}); err != nil {
			return err
		}
		// 強制終了後に停止を待ちます
		if _, err := wait.UntilDatabaseIsDown(ctx, a.op, req.Zone, req.ID); err != nil {
			return err
		}
	} else if target.InstanceStatus != types.ServerInstanceStatuses.Unknown &&
		!(target.InstanceStatus == types.ServerInstanceStatuses.Down && target.Availability == types.Availabilities.Available) {
		// Unknown は状態が確認できないため待たずに削除します (移行前の service 層と同様)。
		// 停止済みでも可用性が準備中 (unknown や failed) の場合は待ちます。
		// Cleaning など停止処理中の状態も待ちます。可用性が available で停止済みの
		// 場合は待たずに削除します
		if _, err := wait.UntilDatabaseIsDown(ctx, a.op, req.Zone, req.ID); err != nil {
			return err
		}
	}
	if err := a.op.Delete(ctx, req.Zone, req.ID); err != nil {
		return handleNotFoundError(err, !req.FailIfNotFound)
	}
	return nil
}

// handleNotFoundError は対象が見つからない場合のエラーを、許可されているときは無視します。
func handleNotFoundError(err error, ignore bool) error {
	if ignore && iaas.IsNotFoundError(err) {
		return nil
	}
	return err
}

// Boot は起動のワークフローを含めて api 層の DatabaseOp を呼び出します。
// NoWait を指定しない場合は起動の完了を待ちます。
func (a *databaseAPI) BootWithContext(ctx context.Context, req *BootRequest) error {
	if req.NoWait {
		return a.op.Boot(ctx, req.Zone, req.ID)
	}
	return power.BootDatabase(ctx, a.op, req.Zone, req.ID)
}

// Shutdown は停止のワークフローを含めて api 層の DatabaseOp を呼び出します。
// NoWait を指定しない場合は停止の完了を待ちます。
func (a *databaseAPI) ShutdownWithContext(ctx context.Context, req *ShutdownRequest) error {
	if req.NoWait {
		return a.op.Shutdown(ctx, req.Zone, req.ID, &iaas.ShutdownOption{Force: req.ForceShutdown})
	}
	return power.ShutdownDatabase(ctx, a.op, req.Zone, req.ID, req.ForceShutdown)
}

// Reset は api 層の DatabaseOp.Reset を直接呼び出します。
func (a *databaseAPI) ResetWithContext(ctx context.Context, req *ResetRequest) error {
	return a.op.Reset(ctx, req.Zone, req.ID)
}

// MonitorCPU は api 層の DatabaseOp.MonitorCPU を直接呼び出します。
func (a *databaseAPI) MonitorCPUWithContext(ctx context.Context, req *MonitorCPURequest) ([]*iaas.MonitorCPUTimeValue, error) {
	condition, err := monitorCondition(req.Start, req.End)
	if err != nil {
		return nil, err
	}
	values, err := a.op.MonitorCPU(ctx, req.Zone, req.ID, condition)
	if err != nil {
		return nil, err
	}
	return values.Values, nil
}

// MonitorDisk は api 層の DatabaseOp.MonitorDisk を直接呼び出します。
func (a *databaseAPI) MonitorDiskWithContext(ctx context.Context, req *MonitorDiskRequest) ([]*iaas.MonitorDiskValue, error) {
	condition, err := monitorCondition(req.Start, req.End)
	if err != nil {
		return nil, err
	}
	values, err := a.op.MonitorDisk(ctx, req.Zone, req.ID, condition)
	if err != nil {
		return nil, err
	}
	return values.Values, nil
}

// MonitorInterface は api 層の DatabaseOp.MonitorInterface を直接呼び出します。
func (a *databaseAPI) MonitorInterfaceWithContext(ctx context.Context, req *MonitorInterfaceRequest) ([]*iaas.MonitorInterfaceValue, error) {
	condition, err := monitorCondition(req.Start, req.End)
	if err != nil {
		return nil, err
	}
	values, err := a.op.MonitorInterface(ctx, req.Zone, req.ID, condition)
	if err != nil {
		return nil, err
	}
	return values.Values, nil
}

// MonitorDatabase は api 層の DatabaseOp.MonitorDatabase を直接呼び出します。
func (a *databaseAPI) MonitorDatabaseWithContext(ctx context.Context, req *MonitorDatabaseRequest) ([]*iaas.MonitorDatabaseValue, error) {
	condition, err := monitorCondition(req.Start, req.End)
	if err != nil {
		return nil, err
	}
	values, err := a.op.MonitorDatabase(ctx, req.Zone, req.ID, condition)
	if err != nil {
		return nil, err
	}
	return values.Values, nil
}

// monitorCondition は取得期間の未指定値を既定に補完し、開始と終了の整合を検証します。
// 終了の未指定は現在時刻、開始の未指定は終了の 1 時間前です。
func monitorCondition(start, end time.Time) (*iaas.MonitorCondition, error) {
	e := end
	if e.IsZero() {
		e = time.Now()
	}
	s := start
	if s.IsZero() {
		s = e.Add(-1 * time.Hour)
	}
	if !(s.Unix() <= e.Unix()) {
		return nil, fmt.Errorf("start(%s) or end(%s) is invalid", start.String(), end.String())
	}
	return &iaas.MonitorCondition{Start: s, End: e}, nil
}

// ListParameter は api 層の DatabaseOp.GetParameter を直接呼び出し、
// パラメータのメタ情報と現在の設定値を対応付けて返します。
func (a *databaseAPI) ListParameterWithContext(ctx context.Context, req *ListParameterRequest) ([]*Parameter, error) {
	parameters, err := a.op.GetParameter(ctx, req.Zone, req.ID)
	if err != nil {
		return nil, err
	}
	var results []*Parameter
	for _, p := range parameters.MetaInfo {
		var setting any
		for k, v := range parameters.Settings {
			if p.Name == k {
				setting = v
				break
			}
		}
		results = append(results, &Parameter{
			Key:   p.Label,
			Value: setting,
			Meta:  p,
		})
	}
	return results, nil
}

// Create は api 層の DatabaseOp を直接呼びます。起動の完了待ちなどのワークフローは
// この層では行わず、リクエストをそのまま API に送ります。
func (a *databaseAPI) Create(ctx context.Context, zone string, param *iaas.DatabaseCreateRequest) (*iaas.Database, error) {
	return a.op.Create(ctx, zone, param)
}

// Update は api 層の DatabaseOp を直接呼びます。現在値の読み取りと送信内容の
// マージは行わないため、送信した内容で設定が置き換わります。
func (a *databaseAPI) Update(ctx context.Context, zone string, id types.ID, param *iaas.DatabaseUpdateRequest) (*iaas.Database, error) {
	return a.op.Update(ctx, zone, id, param)
}

// SetMonitorDatabasePeriod は取得期間が未指定の場合に、秒精度の既定期間 (直近 1 時間) を設定します。
// データベースのモニタリング API はナノ秒精度の時刻を受け付けないため、
// 未指定時に設定する現在時刻の値を秒精度に丸めます。
func SetMonitorDatabasePeriod(request *MonitorDatabaseRequest) error {
	if request.End.IsZero() {
		request.End = time.Now().Truncate(time.Second)
	}
	if request.Start.IsZero() {
		request.Start = request.End.Add(-1 * time.Hour)
	}
	return nil
}

// derefValue は nil のときにゼロ値を返します。省略したフラグをリクエストに
// 展開するときに使います。
func derefValue[T any](v *T) T {
	if v == nil {
		var zero T
		return zero
	}
	return *v
}

// readSecret は秘密情報を @path または標準入力から読み込みます。
// インライン値は受け付けず、シェルの履歴に秘密情報が残らないようにします。
func readSecret(input string, stdin io.Reader, flag string) (string, error) {
	var data []byte
	switch {
	case input == "-":
		var err error
		data, err = io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("read %s from standard input: %w", flag, err)
		}
	case strings.HasPrefix(input, "@") && len(input) > 1:
		var err error
		data, err = os.ReadFile(strings.TrimPrefix(input, "@"))
		if err != nil {
			return "", fmt.Errorf("read %s file: %w", flag, err)
		}
	default:
		return "", fmt.Errorf("%s は @path または - で指定してください。インライン値は指定できません", flag)
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}
