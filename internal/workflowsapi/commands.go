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

// Package workflowsapi は Workflows API (skr workflows-api) のコマンドを実装します。
// ワークフロー定義、Runbook リビジョン、実行、サブスクリプションの 4 グループ 21 操作を提供します。
// コマンド名は SDK の operationId から機械派生しています (ADR 0074)。
package workflowsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	v1 "github.com/sacloud/sacloud-sdk-go/api/workflows/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

// Commands は Workflows のコマンド集合です。リソース別のグループ階層を Kong の embed で
// 展開して 1 階層のフラット構造にしています (ADR 0074)。
type Commands struct {
	Workflow     WorkflowCommands             `embed:""`
	Revision     WorkflowRevisionCommands     `embed:""`
	Execution    WorkflowExecutionCommands    `embed:""`
	Subscription WorkflowSubscriptionCommands `embed:""`
}

// WorkflowCreateInput は create-workflow の入力です。
// Runbook に認証情報を書けるため、--request は JSON の直接指定を受け付けず、
// 保護したファイルまたは標準入力からのみ読み込みます。
type WorkflowCreateInput struct {
	core.ProtectedRequestFlag `set:"request_help=CreateWorkflowReq の項目 (Name、Runbook、Description、Publish、Logging、Tags、RevisionAlias、ConcurrencyMode、ServicePrincipalId) を指定できます。ServicePrincipalId は JSON でのみ指定できます。"`
	Name                      *string  `name:"name" help:"必須: ワークフロー名。例: daily-backup"`
	RunbookFile               *string  `name:"runbook-file" help:"必須: Runbook (YAML) のファイル。- の場合は標準入力から読み込みます。"`
	Description               *string  `name:"description" help:"任意: ワークフローの説明。"`
	Publish                   *bool    `name:"publish" help:"任意: 作成後に公開します。未指定時は非公開で作成します。"`
	Logging                   *bool    `name:"logging" help:"任意: 実行ログの記録を有効にします。"`
	Tags                      []string `name:"tags" sep:"none" help:"任意: 設定するタグ。--tags 名前 の形式で繰り返し指定します。"`
	RevisionAlias             *string  `name:"revision-alias" help:"任意: 作成時の Runbook リビジョンに付けるエイリアス。"`
	ConcurrencyMode           *string  `name:"concurrency-mode" help:"任意: 同時実行の制御方法。parallel、lock、queue のいずれか。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in WorkflowCreateInput) Request() (*v1.CreateWorkflowReq, error) {
	var request v1.CreateWorkflowReq
	flagsSet := in.Name != nil || in.RunbookFile != nil || in.Description != nil ||
		in.Publish != nil || in.Logging != nil || in.ConcurrencyMode != nil ||
		in.RevisionAlias != nil || len(in.Tags) != 0
	decoded, err := in.DecodeRequest(&request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &request, nil
	}
	if in.Name == nil || *in.Name == "" {
		return nil, fmt.Errorf("--name が必要です (--request JSON も指定できます)")
	}
	if in.RunbookFile == nil || *in.RunbookFile == "" {
		return nil, fmt.Errorf("--runbook-file が必要です (--request JSON も指定できます)")
	}
	runbook, err := readRunbookFile(*in.RunbookFile)
	if err != nil {
		return nil, err
	}
	request = v1.CreateWorkflowReq{
		Name:    *in.Name,
		Runbook: runbook,
		Publish: in.Publish != nil && *in.Publish,
		Logging: in.Logging != nil && *in.Logging,
	}
	if in.Description != nil {
		request.Description = v1.NewOptString(*in.Description)
	}
	if in.RevisionAlias != nil {
		request.RevisionAlias = v1.NewOptString(*in.RevisionAlias)
	}
	if in.ConcurrencyMode != nil {
		if err := validateConcurrencyModeValue(*in.ConcurrencyMode); err != nil {
			return nil, err
		}
		request.ConcurrencyMode = NewOptWorkflowConcurrencyMode(*in.ConcurrencyMode)
	}
	if len(in.Tags) != 0 {
		tags := make([]v1.CreateWorkflowReqTagsItem, 0, len(in.Tags))
		for _, name := range in.Tags {
			tags = append(tags, v1.CreateWorkflowReqTagsItem{Name: name})
		}
		request.Tags = tags
	}
	return &request, nil
}

// Call はワークフローを作成します。
func (in WorkflowCreateInput) Call(ctx context.Context, api WorkflowAPI, request *v1.CreateWorkflowReq) (any, error) {
	return api.Create(ctx, *request)
}

// validateConcurrencyModeValue は create-workflow の --concurrency-mode の値を検証します。
func validateConcurrencyModeValue(value string) error {
	switch v1.CreateWorkflowReqConcurrencyMode(value) {
	case v1.CreateWorkflowReqConcurrencyModeParallel, v1.CreateWorkflowReqConcurrencyModeLock, v1.CreateWorkflowReqConcurrencyModeQueue:
		return nil
	default:
		return fmt.Errorf("--concurrency-mode には parallel、lock、queue のいずれかを指定してください")
	}
}

// readRunbookFile は --runbook-file の内容を読み込みます。- で標準入力から読み込めます。
func readRunbookFile(path string) (string, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read runbook from standard input: %w", err)
		}
		return string(data), nil
	}
	//nolint:gosec // パスは --runbook-file でユーザーが明示的に指定したものです。
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read runbook file: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return "", fmt.Errorf("runbook file is empty")
	}
	return string(data), nil
}

// WorkflowRevisionCreateInput は create-revision の入力です。
// Runbook に認証情報を書けるため、--request は JSON の直接指定を受け付けず、
// 保護したファイルまたは標準入力からのみ読み込みます。
type WorkflowRevisionCreateInput struct {
	core.ProtectedRequestFlag `set:"request_help=CreateRevisionReq の項目 (Runbook、RevisionAlias) を指定できます。Runbook には Runbook (YAML) 全文を指定します。"`
	WorkflowID                string  `arg:"" name:"workflow-id" help:"リビジョンを登録するワークフロー ID。"`
	RunbookFile               *string `name:"runbook-file" help:"必須: Runbook (YAML) のファイル。- の場合は標準入力から読み込みます。"`
	RevisionAlias             *string `name:"revision-alias" help:"任意: 登録するリビジョンに付けるエイリアス。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
func (in WorkflowRevisionCreateInput) Request() (*v1.CreateRevisionReq, error) {
	var request v1.CreateRevisionReq
	flagsSet := in.RunbookFile != nil || in.RevisionAlias != nil
	decoded, err := in.DecodeRequest(&request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return &request, nil
	}
	if in.RunbookFile == nil || *in.RunbookFile == "" {
		return nil, fmt.Errorf("--runbook-file が必要です (--request JSON も指定できます)")
	}
	runbook, err := readRunbookFile(*in.RunbookFile)
	if err != nil {
		return nil, err
	}
	request = v1.CreateRevisionReq{Runbook: runbook}
	if in.RevisionAlias != nil {
		request.RevisionAlias = v1.NewOptString(*in.RevisionAlias)
	}
	return &request, nil
}

// Call はワークフローに Runbook リビジョンを登録します。
func (in WorkflowRevisionCreateInput) Call(ctx context.Context, api WorkflowRevisionAPI, request *v1.CreateRevisionReq) (any, error) {
	return api.Create(ctx, in.WorkflowID, *request)
}

// WorkflowRevisionListInput は list-revisions の入力です。query params だけを受け取るため、--request はありません。
type WorkflowRevisionListInput struct {
	core.NoRequestJSON
	WorkflowID string  `arg:"" name:"workflow-id" help:"リビジョンを一覧表示するワークフロー ID。"`
	Page       *int    `name:"page" help:"任意: ページ番号。"`
	PageLimit  *int    `name:"page-limit" help:"任意: 1 ページあたりの取得件数。"`
	SortBy     *string `name:"sort-by" help:"任意: ソートに使うプロパティ。createdAt、updatedAt、id のいずれか。"`
	Order      *string `name:"order" help:"任意: ソートの順序。asc または desc。"`
	Published  *bool   `name:"published" help:"任意: 公開状態で絞り込みます。"`
}

// Request は、個別フラグから一覧のパラメータを組み立てて列挙値を検証します。
func (in WorkflowRevisionListInput) Request() (*v1.ListRevisionsParams, error) {
	request := v1.ListRevisionsParams{ID: in.WorkflowID}
	if in.Page != nil {
		request.Page = v1.NewOptInt(*in.Page)
	}
	if in.PageLimit != nil {
		request.PageLimit = v1.NewOptInt(*in.PageLimit)
	}
	if in.SortBy != nil {
		request.SortBy = NewOptRevisionSortBy(*in.SortBy)
	}
	if in.Order != nil {
		request.Order = NewOptRevisionOrder(*in.Order)
	}
	if in.Published != nil {
		request.Published = v1.NewOptBool(*in.Published)
	}
	if err := validateRevisionListRequest(&request); err != nil {
		return nil, err
	}
	return &request, nil
}

// Call はワークフローのリビジョンを一覧表示します。
func (in WorkflowRevisionListInput) Call(ctx context.Context, api WorkflowRevisionAPI, request *v1.ListRevisionsParams) (any, error) {
	return api.List(ctx, *request)
}

// validateRevisionListRequest は list-revisions の列挙値フラグを検証します。
func validateRevisionListRequest(request *v1.ListRevisionsParams) error {
	if request.SortBy.Set {
		switch request.SortBy.Value {
		case v1.ListRevisionsSortByCreatedAt, v1.ListRevisionsSortByUpdatedAt, v1.ListRevisionsSortByID:
		default:
			return fmt.Errorf("--sort-by には createdAt、updatedAt、id のいずれかを指定してください")
		}
	}
	if request.Order.Set {
		switch request.Order.Value {
		case v1.ListRevisionsOrderAsc, v1.ListRevisionsOrderDesc:
		default:
			return fmt.Errorf("--order には asc または desc を指定してください")
		}
	}
	return nil
}

// WorkflowExecutionCreateInput は create-execution の入力です。
// 実行時の引数 (Args) に認証情報を渡せるため、--request は JSON の直接指定を受け付けず、
// 保護したファイルまたは標準入力からのみ読み込みます。
type WorkflowExecutionCreateInput struct {
	core.ProtectedRequestFlag `set:"request_help=CreateExecutionReq の項目 (RevisionId、RevisionAlias、Args、Name) を指定できます。"`
	WorkflowID                string  `arg:"" name:"workflow-id" help:"実行するワークフロー ID。"`
	RevisionID                *int    `name:"revision-id" help:"任意: 実行するリビジョン番号。--revision-alias と同時に指定できません。"`
	RevisionAlias             *string `name:"revision-alias" help:"任意: 実行するリビジョンのエイリアス。--revision-id と同時に指定できません。"`
	Args                      *string `name:"args" help:"任意: 実行時に Runbook へ渡す JSON。JSON 文字列を直接指定するか、@path.json、- (標準入力) で読み込みます。秘密情報を含む値は @path または - (標準入力) で指定してください。"`
	Name                      *string `name:"name" help:"任意: 実行の名前。"`
}

// Request は、--request の JSON または個別フラグから実行リクエストを組み立てます。
func (in WorkflowExecutionCreateInput) Request() (*v1.OptCreateExecutionReq, error) {
	var request v1.CreateExecutionReq
	flagsSet := in.RevisionID != nil || in.RevisionAlias != nil || in.Args != nil || in.Name != nil
	decoded, err := in.DecodeRequest(&request, flagsSet)
	if err != nil {
		return nil, err
	}
	if !decoded {
		if in.RevisionID != nil && in.RevisionAlias != nil {
			return nil, fmt.Errorf("--revision-id と --revision-alias は同時に指定できません")
		}
		if in.Args != nil {
			args, err := readArgsValue(*in.Args)
			if err != nil {
				return nil, err
			}
			request.Args = v1.NewOptString(args)
		}
		if in.RevisionID != nil {
			request.RevisionId = v1.NewOptInt(*in.RevisionID)
		}
		if in.RevisionAlias != nil {
			request.RevisionAlias = v1.NewOptString(*in.RevisionAlias)
		}
		if in.Name != nil {
			request.Name = v1.NewOptString(*in.Name)
		}
	}
	opt := v1.NewOptCreateExecutionReq(request)
	return &opt, nil
}

// Call はワークフローを実行します。
func (in WorkflowExecutionCreateInput) Call(ctx context.Context, api WorkflowExecutionAPI, request *v1.OptCreateExecutionReq) (any, error) {
	return api.Create(ctx, in.WorkflowID, *request)
}

// readArgsValue は --args の値を受け取ります。@path と - (標準入力) でファイルから読み込み、
// 内容が JSON として妥当か検証します。Args は API に JSON 文字列として送信されます。
func readArgsValue(input string) (string, error) {
	var data []byte
	switch {
	case input == "-":
		read, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read args from standard input: %w", err)
		}
		data = read
	case strings.HasPrefix(input, "@"):
		path := strings.TrimPrefix(input, "@")
		if path == "" {
			return "", fmt.Errorf("--args のファイルパスが空です")
		}
		//nolint:gosec // パスは --args でユーザーが明示的に指定したものです。
		read, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read args file: %w", err)
		}
		data = read
	default:
		data = []byte(input)
	}
	if !json.Valid(data) {
		return "", fmt.Errorf("--args には JSON として妥当な文字列を指定してください")
	}
	return string(data), nil
}

// WorkflowExecutionListInput は list-executions の入力です。query params だけを受け取るため、--request はありません。
type WorkflowExecutionListInput struct {
	core.NoRequestJSON
	WorkflowID string  `arg:"" name:"workflow-id" help:"実行を一覧表示するワークフロー ID。"`
	Page       *int    `name:"page" help:"任意: ページ番号。"`
	PageLimit  *int    `name:"page-limit" help:"任意: 1 ページあたりの取得件数。"`
	Order      *string `name:"order" help:"任意: ソートの順序。asc または desc。"`
}

// Request は、個別フラグから一覧のパラメータを組み立てて列挙値を検証します。
func (in WorkflowExecutionListInput) Request() (*v1.ListExecutionsParams, error) {
	request := v1.ListExecutionsParams{ID: in.WorkflowID}
	if in.Page != nil {
		request.Page = v1.NewOptInt(*in.Page)
	}
	if in.PageLimit != nil {
		request.PageLimit = v1.NewOptInt(*in.PageLimit)
	}
	if in.Order != nil {
		request.Order = NewOptExecutionOrder(*in.Order)
	}
	if request.Order.Set {
		switch request.Order.Value {
		case v1.ListExecutionsOrderAsc, v1.ListExecutionsOrderDesc:
		default:
			return nil, fmt.Errorf("--order には asc または desc を指定してください")
		}
	}
	return &request, nil
}

// Call はワークフローの実行を一覧表示します。
func (in WorkflowExecutionListInput) Call(ctx context.Context, api WorkflowExecutionAPI, request *v1.ListExecutionsParams) (any, error) {
	return api.List(ctx, *request)
}

// WorkflowExecutionListHistoryInput は list-execution-histories の入力です。query params だけを受け取るため、--request はありません。
type WorkflowExecutionListHistoryInput struct {
	core.NoRequestJSON
	WorkflowID  string  `arg:"" name:"workflow-id" help:"実行が属するワークフロー ID。"`
	ExecutionID string  `arg:"" name:"execution-id" help:"履歴を見る実行 ID。create-execution の出力にある ExecutionId。"`
	Page        *int    `name:"page" help:"任意: ページ番号。"`
	PageLimit   *int    `name:"page-limit" help:"任意: 1 ページあたりの取得件数。"`
	SortOrder   *string `name:"sort-order" help:"任意: ソートの順序。asc または desc。"`
}

// Request は、個別フラグから一覧のパラメータを組み立てて列挙値を検証します。
func (in WorkflowExecutionListHistoryInput) Request() (*v1.ListExecutionHistoriesParams, error) {
	request := v1.ListExecutionHistoriesParams{ID: in.WorkflowID, ExecutionId: in.ExecutionID}
	if in.Page != nil {
		request.Page = v1.NewOptInt(*in.Page)
	}
	if in.PageLimit != nil {
		request.PageLimit = v1.NewOptInt(*in.PageLimit)
	}
	if in.SortOrder != nil {
		request.SortOrder = NewOptExecutionHistorySortOrder(*in.SortOrder)
	}
	if request.SortOrder.Set {
		switch request.SortOrder.Value {
		case v1.ListExecutionHistoriesSortOrderAsc, v1.ListExecutionHistoriesSortOrderDesc:
		default:
			return nil, fmt.Errorf("--sort-order には asc または desc を指定してください")
		}
	}
	return &request, nil
}

// Call は実行のステップ履歴を一覧表示します。
func (in WorkflowExecutionListHistoryInput) Call(ctx context.Context, api WorkflowExecutionAPI, request *v1.ListExecutionHistoriesParams) (any, error) {
	return api.ListHistory(ctx, *request)
}
