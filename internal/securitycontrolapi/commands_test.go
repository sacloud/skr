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

package securitycontrolapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	v1 "github.com/sacloud/sacloud-sdk-go/api/security-control/apis/v1"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

const (
	testServicePrincipalID = "112700012345"
	testNotificationGroup  = "112700056789"
)

// testProtectedRequest は、--request の値 (@path や -) を指定した入力を返します。
func testProtectedRequest(request string) core.ProtectedRequestFlag {
	return core.ProtectedRequestFlag{Request: new(request)}
}

type stubEvaluationRuleAPI struct {
	updateID      string
	updateRequest *v1.EvaluationRuleInput
}

func (s *stubEvaluationRuleAPI) List(context.Context, v1.ListEvaluationRulesParams) (*v1.ListEvaluationRulesOK, error) {
	return nil, nil
}

func (s *stubEvaluationRuleAPI) Read(context.Context, string) (*v1.EvaluationRule, error) {
	return nil, nil
}

func (s *stubEvaluationRuleAPI) Update(_ context.Context, id string, request *v1.EvaluationRuleInput) (*v1.EvaluationRule, error) {
	s.updateID = id
	s.updateRequest = request
	return &v1.EvaluationRule{}, nil
}

type stubAutomatedActionAPI struct {
	createRequest *v1.AutomatedActionInput
	updateID      string
	updateRequest *v1.AutomatedActionInput
}

func (s *stubAutomatedActionAPI) List(context.Context, v1.ListAutomatedActionsParams) (*v1.ListAutomatedActionsOK, error) {
	return nil, nil
}

func (s *stubAutomatedActionAPI) Create(_ context.Context, request *v1.AutomatedActionInput) (*v1.AutomatedActionOutput, error) {
	s.createRequest = request
	return &v1.AutomatedActionOutput{}, nil
}

func (s *stubAutomatedActionAPI) Read(context.Context, string) (*v1.AutomatedActionOutput, error) {
	return nil, nil
}

func (s *stubAutomatedActionAPI) Update(_ context.Context, id string, request *v1.AutomatedActionInput) (*v1.AutomatedActionOutput, error) {
	s.updateID = id
	s.updateRequest = request
	return &v1.AutomatedActionOutput{}, nil
}

func (s *stubAutomatedActionAPI) Delete(context.Context, string) error { return nil }

// testEvaluationRuleRequestAndCall は入力から API リクエストを組み立て、スタブの Update を呼び出します。
func testEvaluationRuleRequestAndCall(t *testing.T, in EvaluationRuleUpdateInput, stub *stubEvaluationRuleAPI) error {
	t.Helper()
	request, err := in.Request()
	if err != nil {
		return err
	}
	_, err = in.Call(context.Background(), stub, request)
	return err
}

// testAutomatedActionCreateRequest は作成の入力から API リクエストを組み立てます。
func testAutomatedActionCreateRequest(in AutomatedActionCreateInput) (*v1.AutomatedActionInput, error) {
	return in.Request()
}

func TestEvaluationRuleUpdateBuildsRuleFromFlags(t *testing.T) {
	stub := &stubEvaluationRuleAPI{}
	in := EvaluationRuleUpdateInput{
		ID:                 "server-no-public-ip",
		ServicePrincipalID: new(testServicePrincipalID),
		IsEnabled:          new(true),
		Targets:            []string{"is1b", "tk1a"},
	}
	require.NoError(t, testEvaluationRuleRequestAndCall(t, in, stub))

	require.Equal(t, "server-no-public-ip", stub.updateID)
	require.NotNil(t, stub.updateRequest)
	require.True(t, stub.updateRequest.IsEnabled)
	require.Equal(t, "server-no-public-ip", string(stub.updateRequest.Rule.OneOf.Type))
	require.True(t, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Set)
	require.Equal(t, testServicePrincipalID, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Value.ServicePrincipalId.Value)
	require.Equal(t, []string{"is1b", "tk1a"}, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Value.Zones)
}

func TestEvaluationRuleUpdateOmitsServicePrincipalIDWhenNotGiven(t *testing.T) {
	stub := &stubEvaluationRuleAPI{}
	in := EvaluationRuleUpdateInput{
		ID:        "server-no-public-ip",
		IsEnabled: new(false),
	}
	require.NoError(t, testEvaluationRuleRequestAndCall(t, in, stub))

	require.NotNil(t, stub.updateRequest)
	require.False(t, stub.updateRequest.IsEnabled)
	// SDK の入力補完は servicePrincipalId を常に設定するため、未指定のまま
	// 「未指定」を API に伝えることを確認する
	require.True(t, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Set)
	require.False(t, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Value.ServicePrincipalId.Set)
}

func TestEvaluationRuleUpdateUsesSitesForObjectStorageRule(t *testing.T) {
	stub := &stubEvaluationRuleAPI{}
	in := EvaluationRuleUpdateInput{
		ID:        "objectstorage-bucket-encryption-enabled",
		IsEnabled: new(true),
		Targets:   []string{"isk01"},
	}
	require.NoError(t, testEvaluationRuleRequestAndCall(t, in, stub))

	require.NotNil(t, stub.updateRequest)
	require.Equal(t, "objectstorage-bucket-encryption-enabled", string(stub.updateRequest.Rule.OneOf.Type))
	require.Equal(t, []string{"isk01"}, stub.updateRequest.Rule.OneOf.ObjectStorageBucketEncryptionEnabled.Parameter.Value.Sites)
}

func TestEvaluationRuleUpdateReadsRequestFromFile(t *testing.T) {
	requestFile := filepath.Join(t.TempDir(), "rule.json")
	require.NoError(t, os.WriteFile(requestFile, []byte(`{"rule":{"evaluationRuleId":"server-no-public-ip","parameter":{"servicePrincipalId":"`+testServicePrincipalID+`","zones":["is1b"]}},"isEnabled":true}`), 0o600))

	stub := &stubEvaluationRuleAPI{}
	in := EvaluationRuleUpdateInput{
		ID:               "server-no-public-ip",
		PlainRequestFlag: core.PlainRequestFlag{Request: new("@" + requestFile)},
	}
	require.NoError(t, testEvaluationRuleRequestAndCall(t, in, stub))

	require.NotNil(t, stub.updateRequest)
	require.True(t, stub.updateRequest.IsEnabled)
	require.Equal(t, []string{"is1b"}, stub.updateRequest.Rule.OneOf.ServerNoPublicIP.Parameter.Value.Zones)
}

func TestEvaluationRuleUpdateRejectsUnknownRuleID(t *testing.T) {
	in := EvaluationRuleUpdateInput{
		ID:        "unknown-rule",
		IsEnabled: new(true),
	}
	_, err := in.Request()
	require.ErrorContains(t, err, "unknown-rule")
}

func TestEvaluationRuleUpdateRejectsFlagsForParameterlessRule(t *testing.T) {
	_, err := EvaluationRuleUpdateInput{
		ID:                 "addon-threat-detections",
		ServicePrincipalID: new(testServicePrincipalID),
		IsEnabled:          new(true),
	}.Request()
	require.ErrorContains(t, err, "--service-principal-id")

	_, err = EvaluationRuleUpdateInput{
		ID:        "addon-vulnerability-detections",
		IsEnabled: new(true),
		Targets:   []string{"is1b"},
	}.Request()
	require.ErrorContains(t, err, "--targets")

	// --targets= のように空配列の明示指定も指定とみなす
	_, err = EvaluationRuleUpdateInput{
		ID:        "addon-vulnerability-detections",
		IsEnabled: new(true),
		Targets:   []string{},
	}.Request()
	require.ErrorContains(t, err, "--targets")
}

func TestEvaluationRuleUpdateRejectsRequestAndFlags(t *testing.T) {
	_, err := EvaluationRuleUpdateInput{
		ID:               "server-no-public-ip",
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"isEnabled":true}`)},
		IsEnabled:        new(true),
	}.Request()
	require.ErrorContains(t, err, "--request と個別フラグは併用できません")

	// --targets= の空配列指定も個別フラグとみなし、--request との併用を拒否する
	_, err = EvaluationRuleUpdateInput{
		ID:               "server-no-public-ip",
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"isEnabled":true}`)},
		Targets:          []string{},
	}.Request()
	require.ErrorContains(t, err, "--request と個別フラグは併用できません")
}

func TestEvaluationRuleUpdateRequiresFlagsOrRequest(t *testing.T) {
	_, err := EvaluationRuleUpdateInput{ID: "server-no-public-ip"}.Request()
	require.ErrorContains(t, err, "--request または個別フラグが必要です")

	_, err = EvaluationRuleUpdateInput{
		ID:                 "server-no-public-ip",
		ServicePrincipalID: new(testServicePrincipalID),
	}.Request()
	require.ErrorContains(t, err, "--is-enabled が必要です")
}

func TestEvaluationRuleUpdateRejectsTargetsForRuleWithoutZones(t *testing.T) {
	_, err := EvaluationRuleUpdateInput{
		ID:        "elb-logging-enabled",
		IsEnabled: new(true),
		Targets:   []string{"is1b"},
	}.Request()
	require.ErrorContains(t, err, "--targets")
}

func TestAutomatedActionCreateBuildsSimpleNotificationAction(t *testing.T) {
	stub := &stubAutomatedActionAPI{}
	in := AutomatedActionCreateInput{
		Name:                new("evaluation-rejected"),
		ExecutionCondition:  new(`event.evaluationResult.status == "REJECTED"`),
		IsEnabled:           new(true),
		ServicePrincipalID:  new(testServicePrincipalID),
		NotificationGroupID: new(testNotificationGroup),
	}
	request, err := testAutomatedActionCreateRequest(in)
	require.NoError(t, err)
	_, err = in.Call(context.Background(), stub, request)
	require.NoError(t, err)

	require.NotNil(t, stub.createRequest)
	require.Equal(t, "evaluation-rejected", stub.createRequest.Name)
	require.True(t, stub.createRequest.IsEnabled)
	require.Equal(t, "simpleNotification", string(stub.createRequest.Action.OneOf.Type))
	require.Equal(t, testServicePrincipalID, stub.createRequest.Action.OneOf.ActionDefinitionSimpleNotification.ActionParameter.ServicePrincipalId)
	require.Equal(t, testNotificationGroup, stub.createRequest.Action.OneOf.ActionDefinitionSimpleNotification.ActionParameter.NotificationGroupId)

	body, err := json.Marshal(stub.createRequest)
	require.NoError(t, err)
	require.Contains(t, string(body), `"actionType":"simpleNotification"`)
	require.Contains(t, string(body), `"notificationGroupId":"`+testNotificationGroup+`"`)
}

func TestAutomatedActionCreateBuildsWorkflowsAction(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.json")
	require.NoError(t, os.WriteFile(argsFile, []byte(`{"server_id": 12345}`), 0o600))

	in := AutomatedActionCreateInput{
		Name:               new("workflow-action"),
		Description:        new("ワークフローを実行する"),
		ExecutionCondition: new(`event.evaluationResult.status == "REJECTED"`),
		IsEnabled:          new(false),
		ServicePrincipalID: new(testServicePrincipalID),
		WorkflowID:         new("workflow-1"),
		RevisionID:         new(3),
		WorkflowName:       new("run-name"),
		Args:               new("@" + argsFile),
	}
	request, err := testAutomatedActionCreateRequest(in)
	require.NoError(t, err)

	require.Equal(t, "workflows", string(request.Action.OneOf.Type))
	parameter := request.Action.OneOf.ActionDefinitionWorkflows.ActionParameter
	require.Equal(t, "workflow-1", parameter.WorkflowId)
	require.True(t, parameter.RevisionId.Set)
	require.Equal(t, 3, parameter.RevisionId.Value)
	require.Equal(t, "run-name", parameter.Name.Value)
	require.True(t, parameter.Args.Set)
	require.Equal(t, `{"server_id": 12345}`, parameter.Args.Value)
	require.False(t, parameter.RevisionAlias.Set)
}

func TestAutomatedActionCreateRejectsBothTargets(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:                new("name"),
		ExecutionCondition:  new("condition"),
		IsEnabled:           new(true),
		ServicePrincipalID:  new(testServicePrincipalID),
		NotificationGroupID: new(testNotificationGroup),
		WorkflowID:          new("workflow-1"),
	})
	require.ErrorContains(t, err, "--notification-group-id と --workflow-id は併用できません")
}

func TestAutomatedActionCreateRequiresTarget(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:               new("name"),
		ExecutionCondition: new("condition"),
		IsEnabled:          new(true),
		ServicePrincipalID: new(testServicePrincipalID),
	})
	require.ErrorContains(t, err, "--notification-group-id または --workflow-id が必要です")
}

func TestAutomatedActionCreateRejectsWorkflowsFlagWithNotificationGroup(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:                new("name"),
		ExecutionCondition:  new("condition"),
		IsEnabled:           new(true),
		ServicePrincipalID:  new(testServicePrincipalID),
		NotificationGroupID: new(testNotificationGroup),
		RevisionID:          new(3),
	})
	require.ErrorContains(t, err, "--revision-id は --workflow-id と併用してください")
}

func TestAutomatedActionCreateRequiresFlags(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{})
	require.ErrorContains(t, err, "個別フラグまたは --request が必要です")

	_, err = testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:                new("name"),
		IsEnabled:           new(true),
		ServicePrincipalID:  new(testServicePrincipalID),
		NotificationGroupID: new(testNotificationGroup),
	})
	require.ErrorContains(t, err, "--execution-condition が必要です")
}

func TestAutomatedActionCreateRejectsRequestAndFlags(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		ProtectedRequestFlag: testProtectedRequest("@" + filepath.Join(t.TempDir(), "request.json")),
		Name:                 new("name"),
	})
	require.ErrorContains(t, err, "--request と個別フラグは併用できません")
}

func TestAutomatedActionCreateRejectsInlineArgs(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:               new("workflow-action"),
		ExecutionCondition: new("condition"),
		IsEnabled:          new(false),
		ServicePrincipalID: new(testServicePrincipalID),
		WorkflowID:         new("workflow-1"),
		Args:               new(`{"server_id": 12345}`),
	})
	require.ErrorContains(t, err, "--args には @path または - (標準入力) を指定してください")
	require.ErrorContains(t, err, "秘密情報を含められるため、値を直接指定することはできません")
	require.NotContains(t, err.Error(), "server_id")
}

func TestAutomatedActionCreateReadsArgsFromFile(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.json")
	require.NoError(t, os.WriteFile(argsFile, []byte(`{"server_id": 12345}`), 0o600))

	request, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:               new("workflow-action"),
		ExecutionCondition: new("condition"),
		IsEnabled:          new(false),
		ServicePrincipalID: new(testServicePrincipalID),
		WorkflowID:         new("workflow-1"),
		Args:               new("@" + argsFile),
	})
	require.NoError(t, err)

	parameter := request.Action.OneOf.ActionDefinitionWorkflows.ActionParameter
	require.True(t, parameter.Args.Set)
	require.Equal(t, `{"server_id": 12345}`, parameter.Args.Value)
}

func TestAutomatedActionArgsReadsFromStdin(t *testing.T) {
	flags := &automatedActionFlags{
		Name:               new("workflow-action"),
		ExecutionCondition: new("condition"),
		IsEnabled:          new(false),
		ServicePrincipalID: new(testServicePrincipalID),
		WorkflowID:         new("workflow-1"),
		Args:               new("-"),
	}
	request, err := automatedActionRequest(func(any, bool) (bool, error) {
		return false, nil
	}, flags, strings.NewReader(`{"server_id": 67890}`))
	require.NoError(t, err)

	parameter := request.Action.OneOf.ActionDefinitionWorkflows.ActionParameter
	require.Equal(t, `{"server_id": 67890}`, parameter.Args.Value)
}

func TestAutomatedActionCreateRejectsMissingArgsFile(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		Name:               new("workflow-action"),
		ExecutionCondition: new("condition"),
		IsEnabled:          new(false),
		ServicePrincipalID: new(testServicePrincipalID),
		WorkflowID:         new("workflow-1"),
		Args:               new("@" + filepath.Join(t.TempDir(), "missing.json")),
	})
	require.ErrorContains(t, err, "--args のファイル")
	require.ErrorContains(t, err, "の読み込みに失敗しました")
}

func TestAutomatedActionCreateRejectsInlineRequest(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		ProtectedRequestFlag: testProtectedRequest(`{"name":"name"}`),
	})
	require.ErrorContains(t, err, "秘密情報を含む可能性があるため、--request は @path (ファイル) または - (標準入力) で指定してください")
	require.NotContains(t, err.Error(), `"name"`)
}

func TestAutomatedActionCreateReadsRequestFromFile(t *testing.T) {
	requestFile := filepath.Join(t.TempDir(), "request.json")
	requestJSON := `{"name":"my-action","action":{"actionType":"simpleNotification","actionParameter":{"servicePrincipalId":"` + testServicePrincipalID + `","notificationGroupId":"` + testNotificationGroup + `"}},"executionCondition":"condition","isEnabled":false}`
	require.NoError(t, os.WriteFile(requestFile, []byte(requestJSON), 0o600))

	request, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		ProtectedRequestFlag: testProtectedRequest("@" + requestFile),
	})
	require.NoError(t, err)

	require.Equal(t, "my-action", request.Name)
	require.False(t, request.IsEnabled)
	require.Equal(t, "simpleNotification", string(request.Action.OneOf.Type))
}

func TestAutomatedActionCreateRejectsMissingRequestFile(t *testing.T) {
	_, err := testAutomatedActionCreateRequest(AutomatedActionCreateInput{
		ProtectedRequestFlag: testProtectedRequest("@" + filepath.Join(t.TempDir(), "missing.json")),
	})
	require.ErrorContains(t, err, "read request file")
}

func TestAutomatedActionUpdateCallsSDKWithID(t *testing.T) {
	stub := &stubAutomatedActionAPI{}
	in := AutomatedActionUpdateInput{
		ID:                  "action-1",
		Name:                new("updated"),
		ExecutionCondition:  new("condition"),
		IsEnabled:           new(true),
		ServicePrincipalID:  new(testServicePrincipalID),
		NotificationGroupID: new(testNotificationGroup),
	}
	request, err := in.Request()
	require.NoError(t, err)
	_, err = in.Call(context.Background(), stub, request)
	require.NoError(t, err)

	require.Equal(t, "action-1", stub.updateID)
	require.Equal(t, "updated", stub.updateRequest.Name)
}

func TestCommandsReferenceAllGroups(t *testing.T) {
	parser, err := kong.New(&Commands{}, kong.Name("skr"))
	require.NoError(t, err)
	var names []string
	for _, node := range parser.Model.Node.Leaves(false) {
		names = append(names, strings.TrimSpace(node.Path()))
	}
	joined := strings.Join(names, "\n")
	for _, path := range []string{
		"create-activation", "read-activation", "update-activation",
		"list-evaluation-rules", "read-evaluation-rule", "update-evaluation-rule",
		"list-automated-actions", "read-automated-action", "create-automated-action",
		"update-automated-action", "delete-automated-action",
	} {
		require.Contains(t, joined, path)
	}
}
