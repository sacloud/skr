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

// Package eventbus は EventBus の高レベルコマンド層です。
// 実行設定 (process-configuration)、スケジュール (schedule)、トリガー (trigger) の
// 操作を宛先別の個別入力と反復可能なオプションで提供します。
//
// service 層は service/eventbus-service-go モジュールに切り出してあり (ADR 0077)、
// このパッケージは入力の型とリクエストの組み立て、出力の射影だけを持ちます。
// このファイルは手書きで、低レベルの eventbus-api と JSON 入力の経路には
// 変更を加えません (ADR 0075、ADR 0076)。
package eventbus

import (
	"context"
	"fmt"
	"time"

	v1 "github.com/sacloud/sacloud-sdk-go/api/eventbus/apis/v1"
	"github.com/sacloud/skr/internal/core"

	eventbusapi "github.com/sacloud/skr/service/eventbus-service-go"
)

// deref は未指定のフラグを空文字列へ変換します。
// create 用のリクエストは Name と Description が string で、未指定は空文字列です。
func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// ServiceFactory は API クライアントを構築して service/eventbus-service-go の
// Service を返します。
type ServiceFactory func() (*eventbusapi.Service, error)

type Commands struct {
	ProcessConfiguration ProcessConfigurationCommands `cmd:"" name:"process-configuration" help:"実行設定 (ジョブの宛先) を操作します。実行設定は SimpleMQ、シンプル通知、オートスケールのいずれかの宛先を持ち、スケジュールとトリガーから ID で参照されます。"`
	Schedule             ScheduleCommands             `cmd:"" name:"schedule" help:"スケジュールを操作します。スケジュールは実行設定を開始日時から、分・時間・日の間隔または Crontab で実行します。間隔と Crontab は同時に指定できません。"`
	Trigger              TriggerCommands              `cmd:"" name:"trigger" help:"トリガーを操作します。トリガーは実行設定を指定した送信元のイベントと結び付け、条件に一致するイベントでジョブを実行します。"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory ServiceFactory) Commands {
	var commands Commands
	core.Bind(&commands.ProcessConfiguration.List, runtime, factory)
	core.Bind(&commands.ProcessConfiguration.Read, runtime, factory)
	core.Bind(&commands.ProcessConfiguration.Create, runtime, factory)
	core.Bind(&commands.ProcessConfiguration.Update, runtime, factory)
	core.Bind(&commands.ProcessConfiguration.Delete, runtime, factory)
	core.Bind(&commands.ProcessConfiguration.SetSecret, runtime, factory)
	core.Bind(&commands.Schedule.List, runtime, factory)
	core.Bind(&commands.Schedule.Read, runtime, factory)
	core.Bind(&commands.Schedule.Create, runtime, factory)
	core.Bind(&commands.Schedule.Update, runtime, factory)
	core.Bind(&commands.Schedule.Delete, runtime, factory)
	core.Bind(&commands.Trigger.List, runtime, factory)
	core.Bind(&commands.Trigger.Read, runtime, factory)
	core.Bind(&commands.Trigger.Create, runtime, factory)
	core.Bind(&commands.Trigger.Update, runtime, factory)
	core.Bind(&commands.Trigger.Delete, runtime, factory)
	return commands
}

// ProcessConfigurationCommands は実行設定のコマンド群です。
type ProcessConfigurationCommands struct {
	List      core.Command[*eventbusapi.Service, core.NoRequest, ProcessListInput]                                         `cmd:"" help:"実行設定を一覧表示します。出力は宛先別の個別フィールドへ射影され、低レベルの list-common-service-items より少ない情報を表示します。完全な応答が必要なときは低レベルコマンドを使ってください。"`
	Read      core.Command[*eventbusapi.Service, *eventbusapi.ReadRequest, ProcessReadInput]                               `cmd:"" help:"ID を指定して実行設定を表示します。"`
	Create    core.Command[*eventbusapi.Service, *eventbusapi.CreateProcessConfigurationRequest, ProcessCreateInput]       `cmd:"" help:"実行設定を作成します。宛先 (--destination) に応じてパラメーターが変わります: simplenotification は --group-id と --message、simplemq は --queue-name と --content、autoscale は --action と --resource-id を指定します。未指定のパラメーターは空文字列として送信します。"`
	Update    core.Command[*eventbusapi.Service, *eventbusapi.UpdateProcessConfigurationRequest, ProcessUpdateInput]       `cmd:"" help:"実行設定を更新します。指定した項目だけを変更し、未指定の項目は現状維持します。--destination を変更した場合、旧宛先のパラメーターは引き継がれず、指定のないパラメーターは空文字列として送信されるため、新宛先のパラメーターを指定してください。読み取りと更新の間に他の変更がないことは検証しません。"`
	Delete    core.Command[*eventbusapi.Service, *eventbusapi.DeleteRequest, ProcessDeleteInput]                           `cmd:"" help:"実行設定を削除します。削除対象は API から再取得し、リソース種別 (Provider.Class) と設定の種類が一致しない場合は削除しません。"`
	SetSecret core.Command[*eventbusapi.Service, *eventbusapi.SetProcessConfigurationSecretRequest, ProcessSetSecretInput] `cmd:"" name:"set-secret" help:"実行設定の secret を登録または置き換えます。secret は --secret-file で保護したファイル (@path) または標準入力 (-) から読み込みます。値を引数やインライン JSON に含めることはできません。SimpleMQ 宛先は {\"APIKey\":\"...\"}、それ以外の宛先は {\"AccessToken\":\"...\",\"AccessTokenSecret\":\"...\"} を指定します。トレース (--trace、または SAKURA_TRACE_MODE などの SDK 設定) が有効な場合は、secret の値がログへ出力されます。"`
}

// ProcessListInput は実行設定の一覧を表示します。
type ProcessListInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (in ProcessListInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は一覧を取得し、出力用に射影します。
func (in ProcessListInput) Call(ctx context.Context, svc *eventbusapi.Service, _ core.NoRequest) (any, error) {
	items, err := svc.ListProcessConfigurations(ctx)
	if err != nil {
		return nil, err
	}
	projected := make([]*eventbusapi.ProcessConfigurationOutput, 0, len(items))
	for i := range items {
		output, err := eventbusapi.ProjectProcessConfiguration(&items[i])
		if err != nil {
			return nil, err
		}
		projected = append(projected, output)
	}
	return projected, nil
}

// ProcessReadInput は ID を指定して実行設定を表示します。
type ProcessReadInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"表示する実行設定 ID。skr eventbus process-configuration list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ProcessReadInput) Request() (*eventbusapi.ReadRequest, error) {
	return &eventbusapi.ReadRequest{ID: in.ID}, nil
}

// Call は対象を取得し、出力用に射影します。
func (in ProcessReadInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.ReadRequest) (any, error) {
	item, err := svc.ReadProcessConfiguration(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectProcessConfiguration(item)
	if err != nil {
		return nil, err
	}
	return output, nil
}

// ProcessCreateInput は宛先別の個別入力で実行設定を作成します。
type ProcessCreateInput struct {
	core.NoRequestJSON
	Name        string  `required:"" help:"実行設定の名前。"`
	Description *string `help:"説明。空文字列は null として送信します。"`
	Destination string  `required:"" help:"ジョブの宛先。simplenotification、simplemq、autoscale のいずれか。"`
	GroupID     *string `help:"--destination simplenotification のときのグループ ID。"`
	Message     *string `help:"--destination simplenotification のときのメッセージ。"`
	QueueName   *string `help:"--destination simplemq のときのキュー名。"`
	Content     *string `help:"--destination simplemq のときに配送するメッセージの本文。"`
	Action      *string `help:"--destination autoscale のときのアクション。scale_up または scale_down。"`
	ResourceID  *string `help:"--destination autoscale のときの対象リソース ID。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ProcessCreateInput) Request() (*eventbusapi.CreateProcessConfigurationRequest, error) {
	return &eventbusapi.CreateProcessConfigurationRequest{
		Name:        in.Name,
		Description: deref(in.Description),
		Settings: eventbusapi.ProcessConfigurationSettings{
			Destination: in.Destination,
			GroupID:     in.GroupID,
			Message:     in.Message,
			QueueName:   in.QueueName,
			Content:     in.Content,
			Action:      in.Action,
			ResourceID:  in.ResourceID,
		},
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in ProcessCreateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.CreateProcessConfigurationRequest) (any, error) {
	item, err := svc.CreateProcessConfiguration(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectProcessConfiguration(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// ProcessUpdateInput は指定した項目だけを変更して実行設定を更新します。
type ProcessUpdateInput struct {
	core.NoRequestJSON
	ID          string  `arg:"" name:"id" help:"更新する実行設定 ID。skr eventbus process-configuration list の出力で確認できます。"`
	Name        *string `help:"新しい名前。未指定のときは現状維持します。"`
	Description *string `help:"新しい説明。未指定のときは現状維持します。空文字列はそのまま送信します (作成時と異なり null にはなりません)。"`
	Destination *string `help:"新しい宛先。simplenotification、simplemq、autoscale のいずれか。変更した場合、旧宛先のパラメーターは引き継がれません。"`
	GroupID     *string `help:"--destination simplenotification のときのグループ ID。"`
	Message     *string `help:"--destination simplenotification のときのメッセージ。"`
	QueueName   *string `help:"--destination simplemq のときのキュー名。"`
	Content     *string `help:"--destination simplemq のときに配送するメッセージの本文。"`
	Action      *string `help:"--destination autoscale のときのアクション。scale_up または scale_down。"`
	ResourceID  *string `help:"--destination autoscale のときの対象リソース ID。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ProcessUpdateInput) Request() (*eventbusapi.UpdateProcessConfigurationRequest, error) {
	return &eventbusapi.UpdateProcessConfigurationRequest{
		ID:          in.ID,
		Name:        in.Name,
		Description: in.Description,
		Destination: in.Destination,
		GroupID:     in.GroupID,
		Message:     in.Message,
		QueueName:   in.QueueName,
		Content:     in.Content,
		Action:      in.Action,
		ResourceID:  in.ResourceID,
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in ProcessUpdateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.UpdateProcessConfigurationRequest) (any, error) {
	item, err := svc.UpdateProcessConfiguration(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectProcessConfiguration(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// ProcessDeleteInput は ID を指定して実行設定を削除します。
type ProcessDeleteInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"削除する実行設定 ID。skr eventbus process-configuration list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ProcessDeleteInput) Request() (*eventbusapi.DeleteRequest, error) {
	return &eventbusapi.DeleteRequest{ID: in.ID}, nil
}

// Call は削除を実行します。結果は出力しません。
func (in ProcessDeleteInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.DeleteRequest) (any, error) {
	return nil, svc.DeleteProcessConfiguration(ctx, request)
}

// ProcessSetSecretInput は実行設定へ secret を登録します。
// 入力はファイルまたは標準入力のみで、インライン指定は行いません。
type ProcessSetSecretInput struct {
	core.NoRequestJSON
	ID         string `arg:"" name:"id" help:"secret を登録する実行設定 ID。skr eventbus process-configuration list の出力で確認できます。"`
	SecretFile string `name:"secret-file" required:"" help:"secret の JSON。@path で保護したファイル、- で標準入力から読み込みます。SimpleMQ 宛先は {\"APIKey\":\"...\"}、それ以外は {\"AccessToken\":\"...\",\"AccessTokenSecret\":\"...\"} の形式です。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ProcessSetSecretInput) Request() (*eventbusapi.SetProcessConfigurationSecretRequest, error) {
	secret, err := LoadSecretInput(in.SecretFile)
	if err != nil {
		return nil, err
	}
	return &eventbusapi.SetProcessConfigurationSecretRequest{
		ID:     in.ID,
		Secret: secret,
	}, nil
}

// Call は secret を登録します。結果は出力しません。エラーからは secret の値を除きます。
func (in ProcessSetSecretInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.SetProcessConfigurationSecretRequest) (any, error) {
	if err := svc.SetProcessConfigurationSecret(ctx, request); err != nil {
		return nil, SanitizeSecretError(err)
	}
	return nil, nil
}

// projectionError は、変更は成功したが応答を出力用に射影できなかった場合のエラーを返します。
// 変更自体が成功していることと確認できた ID を伝え、自動再送は行いません。
func projectionError(item *v1.CommonServiceItem, err error) error {
	if item != nil {
		return fmt.Errorf("API 操作は成功しましたが、応答の処理に失敗しました (ID: %s): %w", item.ID, err)
	}
	return fmt.Errorf("API 操作は成功しましたが、応答の処理に失敗しました: %w", err)
}

// ScheduleCommands はスケジュールのコマンド群です。
type ScheduleCommands struct {
	List   core.Command[*eventbusapi.Service, core.NoRequest, ScheduleListInput]                       `cmd:"" help:"スケジュールを一覧表示します。StartsAt はエポックミリ秒から RFC3339 形式 (UTC) へ変換して表示します。完全な応答が必要なときは低レベルの list-common-service-items を使ってください。"`
	Read   core.Command[*eventbusapi.Service, *eventbusapi.ReadRequest, ScheduleReadInput]             `cmd:"" help:"ID を指定してスケジュールを表示します。"`
	Create core.Command[*eventbusapi.Service, *eventbusapi.CreateScheduleRequest, ScheduleCreateInput] `cmd:"" help:"スケジュールを作成します。開始日時 (--starts-at) から、分・時間・日の間隔 (--recurring-step と --recurring-unit) または Crontab (--crontab) のどちらかで繰り返します。両方は指定できません。--recurring-step と --recurring-unit は片方だけの指定ではエラーになります。"`
	Update core.Command[*eventbusapi.Service, *eventbusapi.UpdateScheduleRequest, ScheduleUpdateInput] `cmd:"" help:"スケジュールを更新します。指定した項目だけを変更し、未指定の項目は現状維持します。--recurring-step と --recurring-unit は組で指定し、片方だけの変更はエラーになります。繰り返しモードを切り替えるときは、切り替え先のモードのオプションを指定してください (例: Crontab から間隔指定へは --recurring-step と --recurring-unit を指定します)。読み取りと更新の間に他の変更がないことは検証しません。"`
	Delete core.Command[*eventbusapi.Service, *eventbusapi.DeleteRequest, ScheduleDeleteInput]         `cmd:"" help:"スケジュールを削除します。削除対象は API から再取得し、リソース種別 (Provider.Class) と設定の種類が一致しない場合は削除しません。"`
}

// ScheduleListInput はスケジュールの一覧を表示します。
type ScheduleListInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (in ScheduleListInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は一覧を取得し、出力用に射影します。
func (in ScheduleListInput) Call(ctx context.Context, svc *eventbusapi.Service, _ core.NoRequest) (any, error) {
	items, err := svc.ListSchedules(ctx)
	if err != nil {
		return nil, err
	}
	projected := make([]*eventbusapi.ScheduleOutput, 0, len(items))
	for i := range items {
		output, err := eventbusapi.ProjectSchedule(&items[i])
		if err != nil {
			return nil, err
		}
		projected = append(projected, output)
	}
	return projected, nil
}

// ScheduleReadInput は ID を指定してスケジュールを表示します。
type ScheduleReadInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"表示するスケジュール ID。skr eventbus schedule list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ScheduleReadInput) Request() (*eventbusapi.ReadRequest, error) {
	return &eventbusapi.ReadRequest{ID: in.ID}, nil
}

// Call は対象を取得し、出力用に射影します。
func (in ScheduleReadInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.ReadRequest) (any, error) {
	item, err := svc.ReadSchedule(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectSchedule(item)
	if err != nil {
		return nil, err
	}
	return output, nil
}

// ScheduleCreateInput は実行モード (間隔または Crontab) を指定してスケジュールを作成します。
type ScheduleCreateInput struct {
	core.NoRequestJSON
	Name                   string  `required:"" help:"スケジュールの名前。"`
	Description            *string `help:"説明。空文字列は null として送信します。"`
	ProcessConfigurationID string  `required:"" help:"実行する実行設定の ID。skr eventbus process-configuration list の出力で確認できます。"`
	StartsAt               string  `required:"" help:"実行を開始する日時。RFC3339 形式 (例: 2030-01-10T09:00:00+09:00、小数秒はミリ秒まで) で指定し、API へはエポックミリ秒で送信します。"`
	RecurringStep          *int    `help:"繰り返しの間隔。--recurring-unit と組み合わせます。"`
	RecurringUnit          *string `help:"繰り返しの単位。min、hour、day のいずれか。--recurring-step と組み合わせます。"`
	Crontab                *string `help:"繰り返しを Crontab 形式で指定します。--recurring-step、--recurring-unit と同時に指定できません。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ScheduleCreateInput) Request() (*eventbusapi.CreateScheduleRequest, error) {
	startsAt, err := parseStartsAt(in.StartsAt)
	if err != nil {
		return nil, err
	}
	return &eventbusapi.CreateScheduleRequest{
		Name:        in.Name,
		Description: deref(in.Description),
		Settings: eventbusapi.ScheduleSettings{
			ProcessConfigurationID: in.ProcessConfigurationID,
			StartsAt:               startsAt,
			RecurringStep:          in.RecurringStep,
			RecurringUnit:          in.RecurringUnit,
			Crontab:                in.Crontab,
		},
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in ScheduleCreateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.CreateScheduleRequest) (any, error) {
	item, err := svc.CreateSchedule(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectSchedule(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// ScheduleUpdateInput は指定した項目だけを変更してスケジュールを更新します。
type ScheduleUpdateInput struct {
	core.NoRequestJSON
	ID                     string  `arg:"" name:"id" help:"更新するスケジュール ID。skr eventbus schedule list の出力で確認できます。"`
	Name                   *string `help:"新しい名前。未指定のときは現状維持します。"`
	Description            *string `help:"新しい説明。未指定のときは現状維持します。空文字列はそのまま送信します (作成時と異なり null にはなりません)。"`
	ProcessConfigurationID *string `help:"実行する実行設定の新しい ID。未指定のときは現状維持します。"`
	StartsAt               *string `help:"実行を開始する新しい日時。RFC3339 形式 (例: 2030-01-10T09:00:00+09:00、小数秒はミリ秒まで) で指定し、API へはエポックミリ秒で送信します。"`
	RecurringStep          *int    `help:"繰り返しの新しい間隔。--recurring-unit と組み合わせます。片方だけの変更はエラーになります。"`
	RecurringUnit          *string `help:"繰り返しの新しい単位。min、hour、day のいずれか。--recurring-step と組み合わせます。片方だけの変更はエラーになります。"`
	Crontab                *string `help:"繰り返しを Crontab 形式で指定します。指定すると間隔指定 (step と unit) は解除されます。--recurring-step、--recurring-unit と同時に指定できません。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ScheduleUpdateInput) Request() (*eventbusapi.UpdateScheduleRequest, error) {
	startsAt, err := parseOptionalStartsAt(in.StartsAt)
	if err != nil {
		return nil, err
	}
	return &eventbusapi.UpdateScheduleRequest{
		ID:                     in.ID,
		Name:                   in.Name,
		Description:            in.Description,
		ProcessConfigurationID: in.ProcessConfigurationID,
		StartsAt:               startsAt,
		RecurringStep:          in.RecurringStep,
		RecurringUnit:          in.RecurringUnit,
		Crontab:                in.Crontab,
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in ScheduleUpdateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.UpdateScheduleRequest) (any, error) {
	item, err := svc.UpdateSchedule(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectSchedule(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// ScheduleDeleteInput は ID を指定してスケジュールを削除します。
type ScheduleDeleteInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"削除するスケジュール ID。skr eventbus schedule list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in ScheduleDeleteInput) Request() (*eventbusapi.DeleteRequest, error) {
	return &eventbusapi.DeleteRequest{ID: in.ID}, nil
}

// Call は削除を実行します。結果は出力しません。
func (in ScheduleDeleteInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.DeleteRequest) (any, error) {
	return nil, svc.DeleteSchedule(ctx, request)
}

// TriggerCommands はトリガーのコマンド群です。
type TriggerCommands struct {
	List   core.Command[*eventbusapi.Service, core.NoRequest, TriggerListInput]                      `cmd:"" help:"トリガーを一覧表示します。Conditions は等号 (eq) と包含 (in) の形へ射影します。完全な応答が必要なときは低レベルの list-common-service-items を使ってください。"`
	Read   core.Command[*eventbusapi.Service, *eventbusapi.ReadRequest, TriggerReadInput]            `cmd:"" help:"ID を指定してトリガーを表示します。"`
	Create core.Command[*eventbusapi.Service, *eventbusapi.CreateTriggerRequest, TriggerCreateInput] `cmd:"" help:"トリガーを作成します。--source で送信元を指定し、--type でイベントタイプを、--condition で条件を指定します (どちらも省略できます)。--type と --condition は反復可能で、指定した値全体で置き換えます。値にカンマを含めても分割しません。"`
	Update core.Command[*eventbusapi.Service, *eventbusapi.UpdateTriggerRequest, TriggerUpdateInput] `cmd:"" help:"トリガーを更新します。指定した項目だけを変更し、未指定の項目は現状維持します。--type と --condition は指定時に既存値の全体を置き換えます。Types や Conditions を空にする (null への変更) は低レベルの eventbus-api で行ってください。読み取りと更新の間に他の変更がないことは検証しません。"`
	Delete core.Command[*eventbusapi.Service, *eventbusapi.DeleteRequest, TriggerDeleteInput]        `cmd:"" help:"トリガーを削除します。削除対象は API から再取得し、リソース種別 (Provider.Class) と設定の種類が一致しない場合は削除しません。"`
}

// TriggerListInput はトリガーの一覧を表示します。
type TriggerListInput struct {
	core.NoRequestJSON
}

// Request は入力を検証します。この操作は API リクエストを持ちません。
func (in TriggerListInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は一覧を取得し、出力用に射影します。
func (in TriggerListInput) Call(ctx context.Context, svc *eventbusapi.Service, _ core.NoRequest) (any, error) {
	items, err := svc.ListTriggers(ctx)
	if err != nil {
		return nil, err
	}
	projected := make([]*eventbusapi.TriggerOutput, 0, len(items))
	for i := range items {
		output, err := eventbusapi.ProjectTrigger(&items[i])
		if err != nil {
			return nil, err
		}
		projected = append(projected, output)
	}
	return projected, nil
}

// TriggerReadInput は ID を指定してトリガーを表示します。
type TriggerReadInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"表示するトリガー ID。skr eventbus trigger list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in TriggerReadInput) Request() (*eventbusapi.ReadRequest, error) {
	return &eventbusapi.ReadRequest{ID: in.ID}, nil
}

// Call は対象を取得し、出力用に射影します。
func (in TriggerReadInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.ReadRequest) (any, error) {
	item, err := svc.ReadTrigger(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectTrigger(item)
	if err != nil {
		return nil, err
	}
	return output, nil
}

// TriggerCreateInput は反復可能な --type と --condition でトリガーを作成します。
type TriggerCreateInput struct {
	core.NoRequestJSON
	Name                   string   `required:"" help:"トリガーの名前。"`
	Description            *string  `help:"説明。空文字列は null として送信します。"`
	Source                 string   `required:"" help:"送信元イベントの URI。//eventbus.sakura.ad.jp/eventlog または //eventbus.sakura.ad.jp/monitoringsuite/alert のいずれか。"`
	Type                   []string `sep:"none" help:"対象のイベントタイプ。反復可能で、指定した値全体で置き換えます。"`
	Condition              []string `sep:"none" help:"イベントの一致条件。key=名前,op=eq|in,value=値 の形式で指定します。key は小文字英数字 (20 文字以内) で data は使えません。value は反復可能で、op=in のとき複数の値で包含を表します。反復可能で、指定した条件全体で置き換えます。"`
	ProcessConfigurationID string   `required:"" help:"実行する実行設定の ID。skr eventbus process-configuration list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in TriggerCreateInput) Request() (*eventbusapi.CreateTriggerRequest, error) {
	conditions, err := ParseConditions(in.Condition)
	if err != nil {
		return nil, err
	}
	return &eventbusapi.CreateTriggerRequest{
		Name:        in.Name,
		Description: deref(in.Description),
		Settings: eventbusapi.TriggerSettings{
			Source:                 in.Source,
			Types:                  in.Type,
			Conditions:             conditions,
			ProcessConfigurationID: in.ProcessConfigurationID,
		},
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in TriggerCreateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.CreateTriggerRequest) (any, error) {
	item, err := svc.CreateTrigger(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectTrigger(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// TriggerUpdateInput は指定した項目だけを変更してトリガーを更新します。
type TriggerUpdateInput struct {
	core.NoRequestJSON
	ID                     string   `arg:"" name:"id" help:"更新するトリガー ID。skr eventbus trigger list の出力で確認できます。"`
	Name                   *string  `help:"新しい名前。未指定のときは現状維持します。"`
	Description            *string  `help:"新しい説明。未指定のときは現状維持します。空文字列はそのまま送信します (作成時と異なり null にはなりません)。"`
	Source                 *string  `help:"送信元イベントの新しい URI。//eventbus.sakura.ad.jp/eventlog または //eventbus.sakura.ad.jp/monitoringsuite/alert のいずれか。未指定のときは現状維持します。"`
	Type                   []string `sep:"none" help:"対象の新しいイベントタイプ。反復可能で、指定時に既存値の全体を置き換えます。未指定のときは現状維持します。"`
	Condition              []string `sep:"none" help:"イベントの新しい一致条件。key=名前,op=eq|in,value=値 の形式で指定します。value は反復可能です。反復可能で、指定時に既存の条件全体を置き換えます。未指定のときは現状維持します。"`
	ProcessConfigurationID *string  `help:"実行する実行設定の新しい ID。未指定のときは現状維持します。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in TriggerUpdateInput) Request() (*eventbusapi.UpdateTriggerRequest, error) {
	conditions, err := ParseConditions(in.Condition)
	if err != nil {
		return nil, err
	}
	return &eventbusapi.UpdateTriggerRequest{
		ID:                     in.ID,
		Name:                   in.Name,
		Description:            in.Description,
		Source:                 in.Source,
		Types:                  in.Type,
		Conditions:             conditions,
		ProcessConfigurationID: in.ProcessConfigurationID,
	}, nil
}

// Call は変更を実行し、結果を出力用に射影します。
func (in TriggerUpdateInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.UpdateTriggerRequest) (any, error) {
	item, err := svc.UpdateTrigger(ctx, request)
	if err != nil {
		return nil, err
	}
	output, err := eventbusapi.ProjectTrigger(item)
	if err != nil {
		return nil, projectionError(item, err)
	}
	return output, nil
}

// TriggerDeleteInput は ID を指定してトリガーを削除します。
type TriggerDeleteInput struct {
	core.NoRequestJSON
	ID string `arg:"" name:"id" help:"削除するトリガー ID。skr eventbus trigger list の出力で確認できます。"`
}

// Request は入力を検証して service 層へのリクエストを組み立てます。
func (in TriggerDeleteInput) Request() (*eventbusapi.DeleteRequest, error) {
	return &eventbusapi.DeleteRequest{ID: in.ID}, nil
}

// Call は削除を実行します。結果は出力しません。
func (in TriggerDeleteInput) Call(ctx context.Context, svc *eventbusapi.Service, request *eventbusapi.DeleteRequest) (any, error) {
	return nil, svc.DeleteTrigger(ctx, request)
}

// parseStartsAt は --starts-at の RFC3339 形式を解析します。
func parseStartsAt(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("--starts-at に RFC3339 形式 (例: 2030-01-10T09:00:00+09:00) の日時を指定してください")
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("--starts-at に RFC3339 形式 (例: 2030-01-10T09:00:00+09:00) の日時を指定してください: %w", err)
	}
	return t, nil
}

// parseOptionalStartsAt は更新用の --starts-at を未指定のとき nil のまま解析します。
func parseOptionalStartsAt(value *string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	t, err := parseStartsAt(*value)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
