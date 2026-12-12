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

// Package apprundedicated は AppRun 専有型の高レベルコマンド層です。
// 定義ファイル (--app) を入力として、デプロイ、ロールバック、状態の確認など
// 14 個の操作を提供します。
//
// service 層は service/apprun-dedicated-service-go モジュールに切り出してあり
// (ADR 0077、ADR 0079)、このパッケージは入力の型、定義の読み込み、確認プロンプト、
// service 層へのリクエストの組み立てだけを持ちます。低レベルの apprun-dedicated-api と
// JSON 入力の経路には変更を加えません (ADR 0027、ADR 0075)。
package apprundedicated

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	v1 "github.com/sacloud/sacloud-sdk-go/api/apprun-dedicated/apis/v1"

	"github.com/sacloud/skr/internal/core"
	"github.com/sacloud/skr/internal/textjson"
	apprundedicatedservice "github.com/sacloud/skr/service/apprun-dedicated-service-go"
)

// ServiceFactory は service/apprun-dedicated-service-go の Service を返します。
// API へ接続するすべての高レベル操作で同じ factory を使います。
type ServiceFactory func() (*apprundedicatedservice.Service, error)

// noAPI は、API に接続しない操作 (render) の API の型です。
// 認証情報がなくても実行できるように、Service を構築しません。
type noAPI struct{}

// errAborted は確認プロンプトで操作を中止したことを表します。
var errAborted = errors.New("操作を中止しました")

// Commands は skr apprun-dedicated 配下のコマンド群です。
type Commands struct {
	Init                   core.Command[*apprundedicatedservice.Service, core.NoRequest, InitInput]                                                          `cmd:"" help:"デプロイ済みのアプリケーションから定義ファイルを生成します。アクティブバージョンがあればその内容から、なければ最新のバージョンから定義を復元します。バージョンが 1 つもない場合は識別子だけの定義を生成します。registryPassword と secret=true の環境変数の値は API から取得できないため、生成される定義には含まれません。同名のファイルが既に存在する場合は上書きせずにエラーになります。"`
	Deploy                 core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.DeployOptions, DeployInput]                                 `cmd:"" help:"定義ファイルの内容をデプロイします。クラスタとアプリケーションを検索し、見つからなければアプリケーションを作成して、定義から新しいバージョンを作成して有効化します。registryPassword は定義に値があれば新しく登録し (registryPasswordAction: new)、値がなくアクティブバージョンがあれば維持し (keep)、初回デプロイで値がなければ削除します (remove)。有効化後、要求されたコンテナ数と同じ数のコンテナが running になるまで待ちます (--no-wait で省略)。トレース (--trace、または SAKURA_TRACE_MODE などの SDK 設定) が有効な場合は、秘密情報がログへ出力されます。"`
	Diff                   core.Command[*apprundedicatedservice.Service, core.NoRequest, DiffInput]                                                          `cmd:"" help:"ローカルの定義とデプロイ済みの現状を比較し、unified diff 形式で標準出力へ出力します。現状はアクティブバージョンの内容です。アプリケーションが存在しないか非活性の場合は、識別子だけの定義を現状とします。registryPassword と secret=true の環境変数の値、registryPasswordAction は応答で取得できないため比較から除外し、その旨を標準エラー出力に示します。差分がなければ標準出力には何も出力しません。このコマンドは --query と --query-raw には対応せず、指定した場合はエラーになります。"`
	Render                 core.Command[noAPI, core.NoRequest, RenderInput]                                                                                  `cmd:"" help:"定義を読み込み、検証と正規化を行った結果を JSON で出力します。registryPassword と secret=true の環境変数の値は出力に含めません。API には接続しません。"`
	Status                 core.Command[*apprundedicatedservice.Service, core.NoRequest, StatusInput]                                                        `cmd:"" help:"アプリケーションの状態を表示します。アプリケーションの ID、名前、アクティブバージョン、DesiredCount と、アクティブバージョンの内容 (イメージ、CPU、メモリ、スケーリング方式、アクティブノード数) を表示します。registryPassword は表示しません。"`
	Versions               core.Command[*apprundedicatedservice.Service, core.NoRequest, VersionsInput]                                                      `cmd:"" help:"アプリケーションのバージョンの一覧を表示します。バージョン番号、イメージ、アクティブノード数、アクティブかどうか、作成日時 (UTC) を表示します。"`
	Containers             core.Command[*apprundedicatedservice.Service, core.NoRequest, ContainersInput]                                                    `cmd:"" help:"コンテナの配置を表示します。ノードごとのコンテナの状態を表示します。"`
	Rollback               core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.RollbackOptions, RollbackInput]                             `cmd:"" help:"既存のバージョンを有効化して、有効なバージョンを切り替えます。新しいバージョンは作成しません。--target でバージョン番号を指定できます。省略した場合、活性ならアクティブバージョンより前のバージョンのうち最大のものを、非活性なら最新のバージョンを切り替え先にします。実行前に現在の状態を表示して確認します (--force で省略)。"`
	Deactivate             core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.WaitOptions, DeactivateInput]                               `cmd:"" help:"アプリケーションのアクティブバージョンを解除して停止します。アプリケーションとバージョンは残ります。実行前に現在の状態を表示して確認します (--force で省略)。"`
	Delete                 core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.WaitOptions, DeleteInput]                                   `cmd:"" help:"アプリケーションを削除します。アクティブバージョンがあれば解除して停止を待ってから削除します。実行前に現在の状態を表示して確認します (--force で省略)。"`
	CreateAutoScalingGroup core.Command[*apprundedicatedservice.Service, *CreateAutoScalingGroupRequest, CreateAutoScalingGroupInput]                        `cmd:"" name:"create-auto-scaling-group" help:"クラスタにオートスケーリンググループを作成し、ワーカノードが healthy になるまで待ちます。ネットワークインターフェースは共有セグメントに接続する既定の設定を使います。"`
	DeleteAutoScalingGroup core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.DeleteAutoScalingGroupOptions, DeleteAutoScalingGroupInput] `cmd:"" name:"delete-auto-scaling-group" help:"クラスタのオートスケーリンググループを削除します。削除 API の呼び出しと削除後の不在確認 (対象が見つからなくなるまでのポーリング) を行います。削除は API 側で非同期に完了するため、不在確認が削除完了の確認を兼ね、--no-wait を指定しても行われます。実行前に確認を求めます (--force で省略)。"`
	DeleteCluster          core.Command[*apprundedicatedservice.Service, *apprundedicatedservice.DeleteClusterOptions, DeleteClusterInput]                   `cmd:"" name:"delete-cluster" help:"クラスタを削除します。関連リソース (アプリケーション、オートスケーリンググループなど) が残っていれば列挙して中断します。削除 API の呼び出しと削除後の不在確認 (対象が見つからなくなるまでのポーリング) を行います。削除は API 側で非同期に完了するため、不在確認が削除完了の確認を兼ね、--no-wait を指定しても行われます。実行前に確認を求めます (--force で省略)。"`
	CreateCluster          core.Command[*apprundedicatedservice.Service, *CreateClusterRequest, CreateClusterInput]                                          `cmd:"" name:"create-cluster" help:"クラスタを作成します。同名のクラスタが存在しないことを確認してから作成し、作成後に API から読み戻して、指定した内容 (名前、サービスプリンシパル ID、待受ポート、Let's Encrypt の設定) を照合します。ロードバランサの待受ポートと Let's Encrypt の利用設定は省略できます。"`
}

// NewCommands は runtime と factory を各コマンドへ一括注入します。
func NewCommands(runtime core.Runtime, factory ServiceFactory) Commands {
	var commands Commands
	core.Bind(&commands.Init, runtime, factory)
	core.Bind(&commands.Deploy, runtime, factory)
	core.Bind(&commands.Diff, runtime, factory)
	core.Bind(&commands.Status, runtime, factory)
	core.Bind(&commands.Versions, runtime, factory)
	core.Bind(&commands.Containers, runtime, factory)
	core.Bind(&commands.Rollback, runtime, factory)
	core.Bind(&commands.Deactivate, runtime, factory)
	core.Bind(&commands.Delete, runtime, factory)
	core.Bind(&commands.CreateAutoScalingGroup, runtime, factory)
	core.Bind(&commands.DeleteAutoScalingGroup, runtime, factory)
	core.Bind(&commands.DeleteCluster, runtime, factory)
	core.Bind(&commands.CreateCluster, runtime, factory)
	// render は API に接続しないため、Service の factory を使いません。
	core.Bind(&commands.Render, runtime, func() (noAPI, error) { return noAPI{}, nil })
	return commands
}

// InitInput はデプロイ済みのアプリケーションから定義ファイルを生成します。
type InitInput struct {
	core.NoRequestJSON
	core.TextOutput
	Cluster     string `arg:"" name:"cluster" help:"クラスタの名前。"`
	Application string `arg:"" name:"application" help:"アプリケーションの名前。"`
	OutputFile  string `name:"output-file" default:"application.json" help:"出力先のファイル。既存のファイルは上書きしません。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in InitInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義を復元してファイルへ書き出します。結果は出力せず、書き出し先を標準エラーへ案内します。
func (in InitInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, _ core.NoRequest) (any, error) {
	def, err := svc.Init(ctx, in.Cluster, in.Application)
	if err != nil {
		return nil, err
	}
	data, err := marshalDefinition(def)
	if err != nil {
		return nil, err
	}
	// 定義には秘密情報を書けるため、所有者だけが読める権限で書き出します。
	// O_EXCL で作成するため、既存ファイルの存在確認と作成の間に上書きが
	// 挿入されることはありません。
	f, err := os.OpenFile(in.OutputFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) // #nosec G304 -- パスは --output-file で利用者が明示的に指定したものです。
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("出力先のファイル %q が既に存在します。上書きはしないため、--output-file で別のパスを指定してください", in.OutputFile)
		}
		return nil, fmt.Errorf("出力先のファイル %q を作成できません: %w", in.OutputFile, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("出力先のファイル %q を書き込めません: %w", in.OutputFile, err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("出力先のファイル %q を閉じられません: %w", in.OutputFile, err)
	}
	// 進行状況のログは補足情報のため、書き込みエラーを無視します (ベストエフォート)。
	stderr := core.ConsoleFrom(ctx).Stderr
	_, _ = fmt.Fprintf(stderr, "定義を %s に書き出しました\n", in.OutputFile)
	_, _ = fmt.Fprintln(stderr, "registryPassword と secret=true の環境変数の値は API から取得できないため、生成される定義には含まれません。必要な場合は手動で追記してください。")
	return nil, nil
}

// DeployInput は定義の内容をデプロイします。
type DeployInput struct {
	core.NoRequestJSON
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
	// Wait は negatable な単一フラグで --wait / --no-wait の両方を受け付ける。
	// 値付き指定 (--wait=true / --no-wait=false) のときも名前と意味が一致する。
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"有効化後の反映待ちを行います。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"待機のタイムアウト。待機中の API 呼び出しもこの期限で打ち切ります。有効化や停止などの変更自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は入力から待機の指定を組み立てます。
func (in DeployInput) Request() (*apprundedicatedservice.DeployOptions, error) {
	return &apprundedicatedservice.DeployOptions{
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は定義を読み込んでデプロイします。
func (in DeployInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.DeployOptions) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	result, err := svc.Deploy(ctx, def, options)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// DiffInput はローカルの定義と現状の差分を表示します。
type DiffInput struct {
	core.NoRequestJSON
	core.TextOutput
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in DiffInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義と現状を比較し、unified diff のテキストを返します。
// 差分がない場合は結果を出力せず、標準エラーへ案内します。
func (in DiffInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, _ core.NoRequest) (any, error) {
	console := core.ConsoleFrom(ctx)
	def, err := loadDefinition(console.Stdin, in.App)
	if err != nil {
		return nil, err
	}
	result, err := svc.Diff(ctx, def)
	if err != nil {
		return nil, err
	}
	_, _ = fmt.Fprintln(console.Stderr, "registryPassword と secret=true の環境変数の値、registryPasswordAction は応答で取得できないため比較から除外しています。")
	diffText := unifiedDiff(definitionText(result.Local), definitionText(result.Remote), diffContextLines)
	if diffText == "" {
		_, _ = fmt.Fprintln(console.Stderr, "差分はありません")
		return nil, nil
	}
	// 標準出力が端末のときだけ色を付けます。
	if console.StdoutIsTerminal {
		diffText = colorizeDiff(diffText)
	}
	return core.RawOutput(diffText), nil
}

// RenderInput は検証と正規化を行った定義を表示します。
type RenderInput struct {
	core.NoRequestJSON
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in RenderInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義を読み込み、検証と正規化を行った結果を返します。API には接続しません。
func (in RenderInput) Call(ctx context.Context, _ noAPI, _ core.NoRequest) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	rendered, err := apprundedicatedservice.RenderDefinition(def)
	if err != nil {
		return nil, err
	}
	return rendered, nil
}

// StatusInput はアプリケーションの状態を表示します。
type StatusInput struct {
	core.NoRequestJSON
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in StatusInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義を読み込み、アプリケーションの状態を取得します。
func (in StatusInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, _ core.NoRequest) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	status, err := svc.Status(ctx, def)
	if err != nil {
		return nil, err
	}
	return status, nil
}

// VersionsInput はバージョンの一覧を表示します。
type VersionsInput struct {
	core.NoRequestJSON
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in VersionsInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義を読み込み、バージョンの一覧を取得します。
func (in VersionsInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, _ core.NoRequest) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	entries, err := svc.Versions(ctx, def)
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// ContainersInput はコンテナの配置を表示します。
type ContainersInput struct {
	core.NoRequestJSON
	App string `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
}

// Request は入力を検証します。この操作は service 層へのリクエストを持ちません。
func (in ContainersInput) Request() (core.NoRequest, error) {
	return core.NoRequest{}, nil
}

// Call は定義を読み込み、コンテナの配置を取得します。
func (in ContainersInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, _ core.NoRequest) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	placements, err := svc.Containers(ctx, def)
	if err != nil {
		return nil, err
	}
	return placements, nil
}

// RollbackInput は既存のバージョンを有効化して切り替えます。
type RollbackInput struct {
	core.NoRequestJSON
	App         string        `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
	Target      *int          `name:"target" placeholder:"VERSION" help:"有効化するバージョン番号。省略した場合、活性ならアクティブバージョンより前のバージョンのうち最大のものを、非活性なら最新のバージョンを切り替え先にします。"`
	Force       bool          `name:"force" help:"確認プロンプトを省略します。標準入力が端末でない場合や --app - の場合は必須です。"`
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"有効化後の反映待ちを行います。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"待機のタイムアウト。待機中の API 呼び出しもこの期限で打ち切ります。有効化や停止などの変更自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は --target を検証し、切り替え先と待機の指定を組み立てます。
func (in RollbackInput) Request() (*apprundedicatedservice.RollbackOptions, error) {
	target, err := versionNumberFlag(in.Target)
	if err != nil {
		return nil, err
	}
	return &apprundedicatedservice.RollbackOptions{
		Target:  target,
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は定義を読み込み、確認のあとでバージョンを切り替えます。
func (in RollbackInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.RollbackOptions) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	if err := confirmOperation(ctx, svc, def, in.Force, in.App == "-"); err != nil {
		return nil, err
	}
	result, err := svc.Rollback(ctx, def, options)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// DeactivateInput はアクティブバージョンを解除して停止します。
type DeactivateInput struct {
	core.NoRequestJSON
	App         string        `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
	Force       bool          `name:"force" help:"確認プロンプトを省略します。標準入力が端末でない場合や --app - の場合は必須です。"`
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"停止待ちを行います。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"待機のタイムアウト。待機中の API 呼び出しもこの期限で打ち切ります。有効化や停止などの変更自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は入力から待機の指定を組み立てます。
func (in DeactivateInput) Request() (*apprundedicatedservice.WaitOptions, error) {
	return &apprundedicatedservice.WaitOptions{
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は定義を読み込み、確認のあとでアクティブバージョンを解除します。
func (in DeactivateInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.WaitOptions) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	if err := confirmOperation(ctx, svc, def, in.Force, in.App == "-"); err != nil {
		return nil, err
	}
	result, err := svc.Deactivate(ctx, def, options)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteInput はアプリケーションを削除します。
type DeleteInput struct {
	core.NoRequestJSON
	core.TextOutput
	App         string        `name:"app" required:"" placeholder:"FILE|-" help:"定義ファイルのパス。- で標準入力から読み込みます。skr apprun-dedicated init で生成したファイルを指定できます。"`
	Force       bool          `name:"force" help:"確認プロンプトを省略します。標準入力が端末でない場合や --app - の場合は必須です。"`
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"停止待ちを行います。削除自体と削除後の不在確認は行います。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"待機のタイムアウト。待機中の API 呼び出しもこの期限で打ち切ります。有効化や停止などの変更自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は入力から待機の指定を組み立てます。
func (in DeleteInput) Request() (*apprundedicatedservice.WaitOptions, error) {
	return &apprundedicatedservice.WaitOptions{
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は定義を読み込み、確認のあとでアプリケーションを削除します。
// 結果は出力しません (低レベルの delete と同じです)。
func (in DeleteInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.WaitOptions) (any, error) {
	def, err := loadDefinitionFromConsole(ctx, in.App)
	if err != nil {
		return nil, err
	}
	if err := confirmOperation(ctx, svc, def, in.Force, in.App == "-"); err != nil {
		return nil, err
	}
	_, err = svc.Delete(ctx, def, options)
	return nil, err
}

// CreateAutoScalingGroupRequest は、検証を終えたオートスケーリンググループの作成内容です。
type CreateAutoScalingGroupRequest struct {
	// NameServers は検証済みのネームサーバーの IPv4 アドレスです。
	NameServers []v1.Ipv4
	// MinNodes と MaxNodes は検証済みのノード数です。
	MinNodes int32
	MaxNodes int32
	// Options は待機の指定です。
	Options *apprundedicatedservice.CreateAutoScalingGroupOptions
}

// CreateAutoScalingGroupInput はクラスタにオートスケーリンググループを作成します。
type CreateAutoScalingGroupInput struct {
	core.NoRequestJSON
	Cluster                string        `arg:"" name:"cluster" help:"クラスタの名前。"`
	Name                   string        `arg:"" name:"name" help:"オートスケーリンググループの名前。クラスタ内で一意である必要があります。"`
	Zone                   string        `name:"zone" required:"" help:"オートスケーリンググループのゾーン。"`
	WorkerServiceClassPath string        `name:"worker-service-class-path" required:"" help:"ワーカノードのサービスクラスパス。"`
	NameServers            []string      `name:"name-servers" required:"" sep:"," help:"ネームサーバーの IPv4 アドレス。カンマ区切りで 1 ～ 3 個指定します。"`
	MinNodes               int           `name:"min-nodes" required:"" placeholder:"N" help:"最小ノード数。"`
	MaxNodes               int           `name:"max-nodes" required:"" placeholder:"N" help:"最大ノード数。"`
	Wait                   bool          `name:"wait" negatable:"" default:"true" help:"作成後のワーカノード healthy 待ちを行います。"`
	WaitTimeout            time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"待機のタイムアウト。待機中の API 呼び出しもこの期限で打ち切ります。作成自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request はノード数とネームサーバーを検証し、作成内容を組み立てます。
func (in CreateAutoScalingGroupInput) Request() (*CreateAutoScalingGroupRequest, error) {
	minNodes, maxNodes, err := nodeCountFlags(in.MinNodes, in.MaxNodes)
	if err != nil {
		return nil, err
	}
	nameServers, err := parseNameServers(in.NameServers)
	if err != nil {
		return nil, err
	}
	return &CreateAutoScalingGroupRequest{
		NameServers: nameServers,
		MinNodes:    minNodes,
		MaxNodes:    maxNodes,
		Options: &apprundedicatedservice.CreateAutoScalingGroupOptions{
			NoWait:  !in.Wait,
			Timeout: in.WaitTimeout,
		},
	}, nil
}

// Call はオートスケーリンググループを作成します。
func (in CreateAutoScalingGroupInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, request *CreateAutoScalingGroupRequest) (any, error) {
	result, err := svc.CreateAutoScalingGroup(ctx, in.Cluster, in.Name, in.Zone, in.WorkerServiceClassPath, request.NameServers, request.MinNodes, request.MaxNodes, request.Options)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteAutoScalingGroupInput はクラスタのオートスケーリンググループを削除します。
type DeleteAutoScalingGroupInput struct {
	core.NoRequestJSON
	core.TextOutput
	Cluster     string        `arg:"" name:"cluster" help:"クラスタの名前。"`
	Name        string        `arg:"" name:"name" help:"オートスケーリンググループの名前。"`
	Force       bool          `name:"force" help:"確認プロンプトを省略します。標準入力が端末でない場合は必須です。"`
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"削除後の不在確認 (対象が見つからなくなるまでのポーリング) を行います。削除は API 側で非同期に完了するため、不在確認が削除完了の確認を兼ね、--no-wait を指定しても行われます。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"不在確認のタイムアウト。確認中の API 呼び出しもこの期限で打ち切ります。削除自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は入力から待機の指定を組み立てます。
func (in DeleteAutoScalingGroupInput) Request() (*apprundedicatedservice.DeleteAutoScalingGroupOptions, error) {
	return &apprundedicatedservice.DeleteAutoScalingGroupOptions{
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は確認のあとでオートスケーリンググループを削除します。結果は出力しません。
func (in DeleteAutoScalingGroupInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.DeleteAutoScalingGroupOptions) (any, error) {
	if err := confirmResourceDeletion(ctx, in.Cluster, "オートスケーリンググループ", in.Name, in.Force); err != nil {
		return nil, err
	}
	_, err := svc.DeleteAutoScalingGroup(ctx, in.Cluster, in.Name, options)
	return nil, err
}

// DeleteClusterInput はクラスタを削除します。
type DeleteClusterInput struct {
	core.NoRequestJSON
	core.TextOutput
	Cluster     string        `arg:"" name:"cluster" help:"クラスタの名前。"`
	Force       bool          `name:"force" help:"確認プロンプトを省略します。標準入力が端末でない場合は必須です。"`
	Wait        bool          `name:"wait" negatable:"" default:"true" help:"依存確認、削除 API の呼び出し、削除後の不在確認 (対象が見つからなくなるまでのポーリング) を行います。削除は API 側で非同期に完了するため、不在確認が削除完了の確認を兼ね、--no-wait を指定しても行われます。"`
	WaitTimeout time.Duration `name:"wait-timeout" placeholder:"DURATION" help:"不在確認のタイムアウト。確認中の API 呼び出しもこの期限で打ち切ります。削除自体は完了している場合があります。未指定のときは 5 分です。"`
}

// Request は入力から待機の指定を組み立てます。
func (in DeleteClusterInput) Request() (*apprundedicatedservice.DeleteClusterOptions, error) {
	return &apprundedicatedservice.DeleteClusterOptions{
		NoWait:  !in.Wait,
		Timeout: in.WaitTimeout,
	}, nil
}

// Call は確認のあとでクラスタを削除します。結果は出力しません。
func (in DeleteClusterInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, options *apprundedicatedservice.DeleteClusterOptions) (any, error) {
	if err := confirmResourceDeletion(ctx, in.Cluster, "", "", in.Force); err != nil {
		return nil, err
	}
	_, err := svc.DeleteCluster(ctx, in.Cluster, options)
	return nil, err
}

// CreateClusterRequest は、検証を終えたクラスタの作成内容です。
type CreateClusterRequest struct {
	// Ports は --port から変換したロードバランサの待受ポートです。指定がなければ nil です。
	Ports []v1.ClusterLoadBalancerPort
}

// CreateClusterInput はクラスタを作成します。
type CreateClusterInput struct {
	core.NoRequestJSON
	Name               string   `arg:"" name:"name" help:"クラスタの名前。プロジェクト内で一意な英数字、アンダースコア、ハイフンで指定します。"`
	ServicePrincipalID string   `name:"service-principal-id" required:"" help:"クラスタで利用するサービスプリンシパルの ID。サービスプリンシパルの作成方法は AppRun 専有型のクイックスタートを参照してください。"`
	Port               []string `name:"port" sep:"none" placeholder:"'port=80,protocol=http'" help:"クラスタロードバランサの待受ポート。'port=80,protocol=http' 形式の 1 指定が 1 ポートに対応し、繰り返し指定できます。port はポート番号、protocol は http、https、tcp のいずれかです。省略した場合は待受ポートなしで作成します。"`
	LetsEncryptEmail   *string  `name:"lets-encrypt-email" help:"Let's Encrypt の証明書発行に使うメールアドレス。証明書発行は HTTP-01 チャレンジになるため、80 番ポートを HTTP プロトコルで外向きに解放する必要があります。"`
}

// Request は --port を検証し、作成内容を組み立てます。
func (in CreateClusterInput) Request() (*CreateClusterRequest, error) {
	ports, err := parseClusterPorts(in.Port)
	if err != nil {
		return nil, err
	}
	return &CreateClusterRequest{Ports: ports}, nil
}

// Call はクラスタを作成します。
func (in CreateClusterInput) Call(ctx context.Context, svc *apprundedicatedservice.Service, request *CreateClusterRequest) (any, error) {
	result, err := svc.CreateCluster(ctx, in.Name, in.ServicePrincipalID, request.Ports, in.LetsEncryptEmail)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// loadDefinitionFromConsole は --app の指定から定義を読み込みます。
// --app - の読み込み元は Console の Stdin です。
func loadDefinitionFromConsole(ctx context.Context, input string) (*apprundedicatedservice.ApplicationDefinition, error) {
	return loadDefinition(core.ConsoleFrom(ctx).Stdin, input)
}

// confirmResourceDeletion は定義を持たないリソースの削除前に確認プロンプトを出します。
// force が true の場合は表示と確認を行わずに続行します。標準入力が端末でない場合は、
// 確認への応答を読み込めないため --force を必須にします。
func confirmResourceDeletion(ctx context.Context, cluster, kind, name string, force bool) error {
	if force {
		return nil
	}
	console := core.ConsoleFrom(ctx)
	if name == "" {
		_, _ = fmt.Fprintf(console.Stderr, "対象: クラスタ %s\n", cluster)
	} else {
		_, _ = fmt.Fprintf(console.Stderr, "対象: クラスタ %s の %s %s\n", cluster, kind, name)
	}
	if !console.StdinIsTerminal {
		return errors.New("確認プロンプトを利用できないため --force を指定してください。標準入力が端末でない場合は確認への応答を読み込めません")
	}
	confirmed, err := readConfirm(console.Stdin, console.Stderr)
	if err != nil {
		return err
	}
	if !confirmed {
		return errAborted
	}
	return nil
}

// confirmOperation は変更系操作の実行前に、対象の現在の状態を表示して確認します。
// force が true の場合は表示と確認を行わずに続行します。
// 定義が標準入力から読まれた場合や標準入力が端末でない場合は、確認への応答を
// 読み込めないため --force を必須にします。
func confirmOperation(ctx context.Context, svc *apprundedicatedservice.Service, def *apprundedicatedservice.ApplicationDefinition, force bool, stdinDefinition bool) error {
	if force {
		return nil
	}
	status, err := svc.Status(ctx, def)
	if err != nil {
		return err
	}
	console := core.ConsoleFrom(ctx)
	_, _ = fmt.Fprintf(console.Stderr, "対象: クラスタ %s のアプリケーション %s (ID: %s)\n", status.Cluster, status.Application.Name, formatApplicationID(status.Application.ID))
	_, _ = fmt.Fprintf(console.Stderr, "現在の状態: %s\n", statusSummary(status))
	if !console.StdinIsTerminal || stdinDefinition {
		return errors.New("確認プロンプトを利用できないため --force を指定してください。標準入力が端末でない場合や --app - の場合は確認への応答を読み込めません")
	}
	confirmed, err := readConfirm(console.Stdin, console.Stderr)
	if err != nil {
		return err
	}
	if !confirmed {
		return errAborted
	}
	return nil
}

// parseClusterPorts は反復可能な --port の各指定をロードバランサの待受ポートへ変換します。
// 構文は skr 全体で統一された text → JSON 簡易表記 (ADR 0078) の共通パーサーで解析し、
// 値の検証 (ポート番号とプロトコル) と API リクエストの構造への変換はこの関数が行います。
// 指定がなければ nil を返し、service 層が空配列に変換します。
func parseClusterPorts(inputs []string) ([]v1.ClusterLoadBalancerPort, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	ports := make([]v1.ClusterLoadBalancerPort, 0, len(inputs))
	for _, input := range inputs {
		fields, err := textjson.Parse(input, []textjson.Field{
			{Name: "port", Required: true},
			{Name: "protocol", Required: true},
		})
		if err != nil {
			return nil, err
		}
		port, err := clusterPortNumber(fields, "port")
		if err != nil {
			return nil, err
		}
		protocol := v1.ClusterLoadBalancerPortProtocol(fields.Get("protocol"))
		switch protocol {
		case v1.ClusterLoadBalancerPortProtocolHTTP, v1.ClusterLoadBalancerPortProtocolHTTPS, v1.ClusterLoadBalancerPortProtocolTCP:
		default:
			return nil, fmt.Errorf("protocol は http、https、tcp のいずれかで指定してください")
		}
		ports = append(ports, v1.ClusterLoadBalancerPort{Port: port, Protocol: protocol})
	}
	return ports, nil
}

// clusterPortNumber は指定されたキーの値をポート番号 (1 ～ 65535 の整数) として検証して返します。
func clusterPortNumber(fields textjson.Fields, key string) (uint16, error) {
	value := fields.Get(key)
	for _, char := range value {
		if char < '0' || char > '9' {
			return 0, fmt.Errorf("%s は 1 ～ 65535 の整数で指定してください", key)
		}
	}
	number, err := strconv.ParseUint(value, 10, 16)
	if err != nil || number == 0 {
		return 0, fmt.Errorf("%s は 1 ～ 65535 の整数で指定してください", key)
	}
	return uint16(number), nil
}

// parseNameServers は --name-servers の値を検証して v1.Ipv4 のスライスに変換します。
func parseNameServers(values []string) ([]v1.Ipv4, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("--name-servers には 1 ～ 3 個の IPv4 アドレスを指定してください")
	}
	if len(values) > 3 {
		return nil, fmt.Errorf("--name-servers には 3 個以下の IPv4 アドレスを指定してください")
	}
	servers := make([]v1.Ipv4, 0, len(values))
	for _, v := range values {
		ip := net.ParseIP(v)
		if ip == nil || ip.To4() == nil {
			return nil, fmt.Errorf("--name-servers に IPv4 アドレスではない値が含まれています: %s", v)
		}
		servers = append(servers, v1.Ipv4(v))
	}
	return servers, nil
}

// nodeCountFlags は --min-nodes と --max-nodes の値を検証して int32 に変換します。
func nodeCountFlags(minNodes, maxNodes int) (int32, int32, error) {
	if minNodes < 1 || minNodes > math.MaxInt32 {
		return 0, 0, fmt.Errorf("--min-nodes には 1 以上 %d 以下の整数を指定してください", math.MaxInt32)
	}
	if maxNodes < 1 || maxNodes > math.MaxInt32 {
		return 0, 0, fmt.Errorf("--max-nodes には 1 以上 %d 以下の整数を指定してください", math.MaxInt32)
	}
	if maxNodes < minNodes {
		return 0, 0, fmt.Errorf("--max-nodes は --min-nodes 以上である必要があります")
	}
	return int32(minNodes), int32(maxNodes), nil
}

// formatApplicationID はアプリケーション ID を表示用に整形します。
func formatApplicationID(id v1.ApplicationID) string {
	return uuid.UUID(id).String()
}

// statusSummary は確認表示用に現在の状態を 1 行の説明へ整えます。
func statusSummary(status *apprundedicatedservice.Status) string {
	if status.Application.ActiveVersion == nil {
		return "非活性 (アクティブバージョンなし)"
	}
	summary := fmt.Sprintf("アクティブバージョン %d", *status.Application.ActiveVersion)
	if status.Application.DesiredCount != nil {
		summary += fmt.Sprintf("、コンテナ数 %d", *status.Application.DesiredCount)
	}
	return summary
}

// versionNumberFlag は --target のバージョン番号を検証して API の型へ変換します。
func versionNumberFlag(target *int) (*v1.ApplicationVersionNumber, error) {
	if target == nil {
		return nil, nil
	}
	if *target < 0 || *target > math.MaxInt32 {
		return nil, fmt.Errorf("--target には 0 以上 %d 以下のバージョン番号を指定してください", math.MaxInt32)
	}
	number := v1.ApplicationVersionNumber(*target)
	return &number, nil
}
