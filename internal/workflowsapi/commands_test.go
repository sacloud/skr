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

package workflowsapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	v1 "github.com/sacloud/sacloud-sdk-go/api/workflows/apis/v1"
	"github.com/sacloud/skr/internal/core"
)

func TestReadRunbookFile(t *testing.T) {
	t.Run("標準入力の内容は、空や空白だけでも検査せずに返します", func(t *testing.T) {
		for _, content := range []string{"", "   \n"} {
			runbook, err := readRunbook("-", strings.NewReader(content))
			require.NoError(t, err)
			require.Equal(t, content, runbook)
		}
	})

	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "runbook.yaml")
		require.NoError(t, os.WriteFile(path, []byte("steps:\n  done:\n    return: hello\n"), 0o600))
		runbook, err := readRunbookFile(path)
		require.NoError(t, err)
		require.Equal(t, "steps:\n  done:\n    return: hello\n", runbook)
	})

	t.Run("empty file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "empty.yaml")
		require.NoError(t, os.WriteFile(path, []byte("   \n"), 0o600))
		_, err := readRunbookFile(path)
		require.Error(t, err)
		require.Equal(t, "--runbook-file: 内容が空です", err.Error())
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := readRunbookFile(filepath.Join(t.TempDir(), "not-found.yaml"))
		require.Error(t, err)
		require.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestReadArgsValue(t *testing.T) {
	t.Run("inline json", func(t *testing.T) {
		value, err := readArgsValue(`{"env":"prod"}`)
		require.NoError(t, err)
		require.JSONEq(t, `{"env":"prod"}`, value)
	})

	t.Run("inline array", func(t *testing.T) {
		value, err := readArgsValue(`[1,2,3]`)
		require.NoError(t, err)
		require.Equal(t, "[1,2,3]", value)
	})

	t.Run("file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "args.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"day":"mon"}`), 0o600))
		value, err := readArgsValue("@" + path)
		require.NoError(t, err)
		require.JSONEq(t, `{"day":"mon"}`, value)
	})

	t.Run("file not found", func(t *testing.T) {
		_, err := readArgsValue("@" + filepath.Join(t.TempDir(), "not-found.json"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "read args file")
	})

	t.Run("empty path", func(t *testing.T) {
		_, err := readArgsValue("@")
		require.Error(t, err)
		require.Contains(t, err.Error(), "--args のファイルパスが空です")
	})

	t.Run("invalid json", func(t *testing.T) {
		_, err := readArgsValue(`{"env":`)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--args には JSON として妥当な文字列を指定してください")
	})

	t.Run("file with invalid json", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "args.json")
		require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))
		_, err := readArgsValue("@" + path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--args には JSON として妥当な文字列を指定してください")
	})
}

func TestValidateConcurrencyModeValue(t *testing.T) {
	require.NoError(t, validateConcurrencyModeValue("parallel"))
	require.NoError(t, validateConcurrencyModeValue("lock"))
	require.NoError(t, validateConcurrencyModeValue("queue"))
	err := validateConcurrencyModeValue("serial")
	require.Error(t, err)
	require.Contains(t, err.Error(), "parallel、lock、queue のいずれか")
}

func TestValidateWorkflowListRequest(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		request := &v1.ListWorkflowsParams{
			SortBy:        NewOptWorkflowSortBy("createdAt"),
			Order:         NewOptWorkflowOrder("desc"),
			NameMatchType: NewOptWorkflowNameMatchType("prefix"),
		}
		require.NoError(t, ValidateWorkflowListRequest(request))
	})

	t.Run("invalid sort by", func(t *testing.T) {
		request := &v1.ListWorkflowsParams{SortBy: NewOptWorkflowSortBy("name")}
		err := ValidateWorkflowListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--sort-by には createdAt、updatedAt、id のいずれか")
	})

	t.Run("invalid order", func(t *testing.T) {
		request := &v1.ListWorkflowsParams{Order: NewOptWorkflowOrder("ascending")}
		err := ValidateWorkflowListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--order には asc または desc")
	})

	t.Run("invalid name match type", func(t *testing.T) {
		request := &v1.ListWorkflowsParams{NameMatchType: NewOptWorkflowNameMatchType("suffix")}
		err := ValidateWorkflowListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--name-match-type には partial または prefix")
	})
}

func TestValidateSuggestionListRequest(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		request := &v1.ListSuggestionsParams{
			SortBy: NewOptSuggestionSortBy("count"),
			Order:  NewOptSuggestionOrder("asc"),
		}
		require.NoError(t, ValidateSuggestionListRequest(request))
	})

	t.Run("invalid sort by", func(t *testing.T) {
		request := &v1.ListSuggestionsParams{SortBy: NewOptSuggestionSortBy("createdAt")}
		err := ValidateSuggestionListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--sort-by には name または count")
	})

	t.Run("invalid order", func(t *testing.T) {
		request := &v1.ListSuggestionsParams{Order: NewOptSuggestionOrder("ascending")}
		err := ValidateSuggestionListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--order には asc または desc")
	})
}

func TestValidatePatchWorkflowRequest(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		request := &v1.PatchWorkflowReq{
			ConcurrencyMode: NewOptPatchWorkflowConcurrencyMode("queue"),
		}
		require.NoError(t, ValidatePatchWorkflowRequest(request))
	})

	t.Run("invalid", func(t *testing.T) {
		request := &v1.PatchWorkflowReq{
			ConcurrencyMode: NewOptPatchWorkflowConcurrencyMode("serial"),
		}
		err := ValidatePatchWorkflowRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "parallel、lock、queue のいずれか")
	})
}

func TestValidateRevisionListRequest(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		request := &v1.ListRevisionsParams{
			SortBy: NewOptRevisionSortBy("id"),
			Order:  NewOptRevisionOrder("asc"),
		}
		require.NoError(t, validateRevisionListRequest(request))
	})

	t.Run("invalid sort by", func(t *testing.T) {
		request := &v1.ListRevisionsParams{SortBy: NewOptRevisionSortBy("revisionId")}
		err := validateRevisionListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--sort-by には createdAt、updatedAt、id のいずれか")
	})

	t.Run("invalid order", func(t *testing.T) {
		request := &v1.ListRevisionsParams{Order: NewOptRevisionOrder("descending")}
		err := validateRevisionListRequest(request)
		require.Error(t, err)
		require.Contains(t, err.Error(), "--order には asc または desc")
	})
}

func TestSetPatchWorkflowTags(t *testing.T) {
	t.Run("sets tags", func(t *testing.T) {
		command := &WorkflowUpdateInput{Tags: []string{"env:prod", "team:infra"}}
		request := &v1.PatchWorkflowReq{}
		require.NoError(t, SetPatchWorkflowTags(command, request))
		require.Equal(t, []v1.PatchWorkflowReqTagsItem{{Name: "env:prod"}, {Name: "team:infra"}}, request.Tags)
	})

	t.Run("no tags keeps request unchanged", func(t *testing.T) {
		command := &WorkflowUpdateInput{}
		request := &v1.PatchWorkflowReq{}
		require.NoError(t, SetPatchWorkflowTags(command, request))
		require.Nil(t, request.Tags)
	})
}

// writeTestFile は content を一時ファイルへ書き出し、そのパスを返します。
func writeTestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// atPath は @path 形式の --request の値を返します。
func atPath(path string) *string {
	value := "@" + path
	return &value
}

const testRunbook = "steps:\n  done:\n    return: hello\n"

// fakeRevisionAPI は Call が API に渡す値を記録します。
type fakeRevisionAPI struct {
	WorkflowRevisionAPI
	workflowID string
	request    v1.CreateRevisionReq
}

func (f *fakeRevisionAPI) Create(_ context.Context, workflowID string, request v1.CreateRevisionReq) (*v1.CreateRevisionCreatedRevision, error) {
	f.workflowID = workflowID
	f.request = request
	return &v1.CreateRevisionCreatedRevision{}, nil
}

// fakeExecutionAPI は Call が API に渡す値を記録します。
type fakeExecutionAPI struct {
	WorkflowExecutionAPI
	workflowID string
	request    v1.OptCreateExecutionReq
}

func (f *fakeExecutionAPI) Create(_ context.Context, workflowID string, request v1.OptCreateExecutionReq) (*v1.CreateExecutionCreatedExecution, error) {
	f.workflowID = workflowID
	f.request = request
	return &v1.CreateExecutionCreatedExecution{}, nil
}

func TestWorkflowCreateInputRequest(t *testing.T) {
	runbookPath := writeTestFile(t, testRunbook)

	t.Run("flags", func(t *testing.T) {
		input := WorkflowCreateInput{
			Name:            new("daily"),
			RunbookFile:     &runbookPath,
			Description:     new("desc"),
			Publish:         new(true),
			Logging:         new(true),
			Tags:            []string{"env:prod", "team:infra"},
			RevisionAlias:   new("v1"),
			ConcurrencyMode: new("queue"),
		}
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "daily", request.Name)
		require.Equal(t, testRunbook, request.Runbook)
		require.Equal(t, v1.NewOptString("desc"), request.Description)
		require.True(t, request.Publish)
		require.True(t, request.Logging)
		require.Equal(t, []v1.CreateWorkflowReqTagsItem{{Name: "env:prod"}, {Name: "team:infra"}}, request.Tags)
		require.Equal(t, v1.NewOptString("v1"), request.RevisionAlias)
		require.Equal(t, NewOptWorkflowConcurrencyMode("queue"), request.ConcurrencyMode)
	})

	t.Run("missing name", func(t *testing.T) {
		_, err := WorkflowCreateInput{RunbookFile: &runbookPath}.Request()
		require.ErrorContains(t, err, "--name が必要です")
	})

	t.Run("missing runbook file", func(t *testing.T) {
		_, err := WorkflowCreateInput{Name: new("wf")}.Request()
		require.ErrorContains(t, err, "--runbook-file が必要です")
	})

	t.Run("runbook file not found", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "not-found.yaml")
		_, err := WorkflowCreateInput{Name: new("wf"), RunbookFile: &missing}.Request()
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("invalid concurrency mode", func(t *testing.T) {
		_, err := WorkflowCreateInput{Name: new("wf"), RunbookFile: &runbookPath, ConcurrencyMode: new("serial")}.Request()
		require.ErrorContains(t, err, "parallel、lock、queue のいずれか")
	})

	t.Run("request file keeps ServicePrincipalId", func(t *testing.T) {
		path := writeTestFile(t, `{"Name":"sp-wf","Runbook":"steps: {}","Publish":false,"Logging":false,"ServicePrincipalId":"123456789012"}`)
		var input WorkflowCreateInput
		input.ProtectedRequestFlag.Request = atPath(path)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "sp-wf", request.Name)
		require.True(t, request.ServicePrincipalId.Set)
		require.Equal(t, "123456789012", request.ServicePrincipalId.Value.String)
	})

	t.Run("request file with flags", func(t *testing.T) {
		path := writeTestFile(t, `{"Name":"wf"}`)
		input := WorkflowCreateInput{Name: new("wf")}
		input.ProtectedRequestFlag.Request = atPath(path)
		_, err := input.Request()
		require.ErrorContains(t, err, "--request と個別フラグは併用できません")
	})

	t.Run("unknown field is rejected unless allowed", func(t *testing.T) {
		path := writeTestFile(t, `{"Name":"wf","Runbook":"steps: {}","Publish":false,"Logging":false,"Runbok":"typo"}`)
		var input WorkflowCreateInput
		input.ProtectedRequestFlag.Request = atPath(path)
		_, err := input.Request()
		require.Error(t, err)

		input.AllowUnknownFields = true
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "wf", request.Name)
	})
}

func TestWorkflowRevisionCreateInput(t *testing.T) {
	runbookPath := writeTestFile(t, testRunbook)

	t.Run("flags", func(t *testing.T) {
		input := WorkflowRevisionCreateInput{WorkflowID: "wf-1", RunbookFile: &runbookPath, RevisionAlias: new("v2")}
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, testRunbook, request.Runbook)
		require.Equal(t, v1.NewOptString("v2"), request.RevisionAlias)
	})

	t.Run("missing runbook file", func(t *testing.T) {
		_, err := WorkflowRevisionCreateInput{WorkflowID: "wf-1"}.Request()
		require.ErrorContains(t, err, "--runbook-file が必要です")
	})

	t.Run("call passes workflow id", func(t *testing.T) {
		input := WorkflowRevisionCreateInput{WorkflowID: "wf-1", RunbookFile: &runbookPath}
		request, err := input.Request()
		require.NoError(t, err)
		api := &fakeRevisionAPI{}
		_, err = input.Call(t.Context(), api, request)
		require.NoError(t, err)
		require.Equal(t, "wf-1", api.workflowID)
		require.Equal(t, testRunbook, api.request.Runbook)
	})
}

func TestWorkflowRevisionListInputRequest(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		input := WorkflowRevisionListInput{WorkflowID: "wf-1", Page: new(2), SortBy: new("createdAt"), Order: new("asc"), Published: new(true)}
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "wf-1", request.ID)
		require.Equal(t, v1.NewOptInt(2), request.Page)
		require.Equal(t, NewOptRevisionSortBy("createdAt"), request.SortBy)
		require.Equal(t, NewOptRevisionOrder("asc"), request.Order)
		require.Equal(t, v1.NewOptBool(true), request.Published)
	})

	t.Run("invalid sort by", func(t *testing.T) {
		_, err := WorkflowRevisionListInput{WorkflowID: "wf-1", SortBy: new("revisionId")}.Request()
		require.ErrorContains(t, err, "--sort-by には createdAt、updatedAt、id のいずれか")
	})
}

func TestWorkflowExecutionCreateInputRequest(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		input := WorkflowExecutionCreateInput{WorkflowID: "wf-1", RevisionID: new(1), Name: new("nightly")}
		request, err := input.Request()
		require.NoError(t, err)
		require.True(t, request.Set)
		require.Equal(t, v1.NewOptInt(1), request.Value.RevisionId)
		require.Equal(t, v1.NewOptString("nightly"), request.Value.Name)
	})

	t.Run("revision id and alias are exclusive", func(t *testing.T) {
		_, err := WorkflowExecutionCreateInput{WorkflowID: "wf-1", RevisionID: new(1), RevisionAlias: new("v1")}.Request()
		require.ErrorContains(t, err, "同時に指定できません")
	})

	t.Run("args inline", func(t *testing.T) {
		request, err := WorkflowExecutionCreateInput{WorkflowID: "wf-1", Args: new(`{"day":"mon"}`)}.Request()
		require.NoError(t, err)
		require.JSONEq(t, `{"day":"mon"}`, request.Value.Args.Value)
	})

	t.Run("args from file", func(t *testing.T) {
		path := writeTestFile(t, `{"day":"tue"}`)
		request, err := WorkflowExecutionCreateInput{WorkflowID: "wf-1", Args: atPath(path)}.Request()
		require.NoError(t, err)
		require.JSONEq(t, `{"day":"tue"}`, request.Value.Args.Value)
	})

	t.Run("args invalid json", func(t *testing.T) {
		_, err := WorkflowExecutionCreateInput{WorkflowID: "wf-1", Args: new(`{"day":`)}.Request()
		require.ErrorContains(t, err, "JSON として妥当な文字列")
	})

	t.Run("request file", func(t *testing.T) {
		path := writeTestFile(t, `{"RevisionId":2,"Name":"run"}`)
		var input WorkflowExecutionCreateInput
		input.ProtectedRequestFlag.Request = atPath(path)
		input.WorkflowID = "wf-1"
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, v1.NewOptInt(2), request.Value.RevisionId)
		require.Equal(t, v1.NewOptString("run"), request.Value.Name)
	})

	t.Run("call passes workflow id and request", func(t *testing.T) {
		input := WorkflowExecutionCreateInput{WorkflowID: "wf-1", RevisionAlias: new("stable")}
		request, err := input.Request()
		require.NoError(t, err)
		api := &fakeExecutionAPI{}
		_, err = input.Call(t.Context(), api, request)
		require.NoError(t, err)
		require.Equal(t, "wf-1", api.workflowID)
		require.Equal(t, v1.NewOptString("stable"), api.request.Value.RevisionAlias)
	})
}

func TestWorkflowExecutionListInputRequest(t *testing.T) {
	request, err := WorkflowExecutionListInput{WorkflowID: "wf-1", Order: new("desc")}.Request()
	require.NoError(t, err)
	require.Equal(t, "wf-1", request.ID)
	require.Equal(t, NewOptExecutionOrder("desc"), request.Order)

	_, err = WorkflowExecutionListInput{WorkflowID: "wf-1", Order: new("ascending")}.Request()
	require.ErrorContains(t, err, "--order には asc または desc")
}

func TestWorkflowExecutionListHistoryInputRequest(t *testing.T) {
	request, err := WorkflowExecutionListHistoryInput{WorkflowID: "wf-1", ExecutionID: "exec-1", SortOrder: new("asc")}.Request()
	require.NoError(t, err)
	require.Equal(t, "wf-1", request.ID)
	require.Equal(t, "exec-1", request.ExecutionId)
	require.Equal(t, NewOptExecutionHistorySortOrder("asc"), request.SortOrder)

	_, err = WorkflowExecutionListHistoryInput{WorkflowID: "wf-1", ExecutionID: "exec-1", SortOrder: new("ascending")}.Request()
	require.ErrorContains(t, err, "--sort-order には asc または desc")
}

// Runbook と実行時の引数には認証情報を書けるため、--request の JSON の直接指定を拒否します。
// エラーメッセージには入力の値を含めません。
func TestCreateInputsRejectInlineRequest(t *testing.T) {
	inline := core.ProtectedRequestFlag{Request: new(`{"Name":"wf","Runbook":"token: inline-secret","Args":"inline-secret"}`)}
	requests := map[string]func() error{
		"create-workflow": func() error {
			_, err := WorkflowCreateInput{ProtectedRequestFlag: inline}.Request()
			return err
		},
		"create-revision": func() error {
			_, err := WorkflowRevisionCreateInput{ProtectedRequestFlag: inline}.Request()
			return err
		},
		"create-execution": func() error {
			_, err := WorkflowExecutionCreateInput{ProtectedRequestFlag: inline}.Request()
			return err
		},
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			err := request()
			require.ErrorContains(t, err, "@path")
			require.NotContains(t, err.Error(), "inline-secret")
		})
	}
}
