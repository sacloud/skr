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
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/ostype"
	"github.com/sacloud/skr/internal/apigen"
	"github.com/sacloud/skr/internal/iaas/archiveapi"
	"github.com/sacloud/skr/internal/iaas/diskapi"
	"github.com/sacloud/skr/internal/iaas/diskplanapi"
	"github.com/sacloud/skr/internal/iaas/packetfilterapi"
	"github.com/sacloud/skr/internal/iaas/serverapi"
	"github.com/sacloud/skr/internal/iaas/serverplanapi"
	"github.com/sacloud/skr/internal/iaas/switchapi"
	"github.com/stretchr/testify/require"
)

func TestIaaSRequestBodyValidationIsDelegated(t *testing.T) {
	resources := []struct {
		name    string
		config  string
		command string
	}{
		{name: "archive", config: "iaas-archive", command: "archive"},
		{name: "disk", config: "iaas-disk", command: "disk"},
		{name: "diskplan", config: "iaas-product-disk", command: "product disk"},
		{name: "packetfilter", config: "iaas-packetfilter", command: "packetfilter"},
		{name: "server", config: "iaas-server", command: "server"},
		{name: "serverplan", config: "iaas-product-server", command: "product server"},
		{name: "switch", config: "iaas-switch", command: "switch"},
	}
	for _, resource := range resources {
		data, err := os.ReadFile(repositoryPath("api/commands/" + resource.config + ".json"))
		require.NoError(t, err)
		config, err := apigen.DecodeConfig(data, apigen.ModeIaaS)
		require.NoError(t, err)
		for _, operation := range config.Operations {
			if resource.name == "archive" && operation.Name == "Find" {
				require.Equal(t, "ValidateFindRequest", operation.RequestValidator, "Archive Find must retain unknown OSType validation")
			} else if operation.RequestValidator != "" {
				t.Fatalf("%s %s still configures a body validator", resource.name, operation.Name)
			}
			if operation.Handwritten || operation.HandwrittenInput {
				continue
			}
			t.Run(resource.name+"/"+operation.Name, func(t *testing.T) {
				commandLine := newCLI()
				failure := errors.New("API factory reached")
				setArchiveAPIFactory(commandLine, func() (archiveapi.API, error) { return nil, failure })
				setDiskAPIFactory(commandLine, func() (diskapi.API, error) { return nil, failure })
				setDiskPlanAPIFactory(commandLine, func() (diskplanapi.API, error) { return nil, failure })
				setPacketFilterAPIFactory(commandLine, func() (packetfilterapi.API, error) { return nil, failure })
				setServerAPIFactory(commandLine, func() (serverapi.API, error) { return nil, failure })
				setServerPlanAPIFactory(commandLine, func() (serverplanapi.API, error) { return nil, failure })
				setSwitchAPIFactory(commandLine, func() (switchapi.API, error) { return nil, failure })
				var stdout, stderr bytes.Buffer
				args := append([]string{"iaas-api"}, strings.Fields(resource.command)...)
				args = append(args, strings.ToLower(operation.Name), "--request", `{"Zone":"test-zone"}`)
				code := runCLI(args, &stdout, &stderr, commandLine)
				if code != 1 || stdout.Len() != 0 || stderr.String() != failure.Error()+"\n" {
					t.Fatalf("request body was rejected before API setup: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
				}
			})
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

// unexpectedAPICaller は、SDK が API を呼び出したことを記録する呼び出し元です。
// 検証エラーが API 呼び出し前に返ることを確認するために使い、呼び出されたらエラーを返します。
type unexpectedAPICaller struct {
	calls []string
}

func (caller *unexpectedAPICaller) Do(_ context.Context, method, uri string, _ any) ([]byte, error) {
	caller.calls = append(caller.calls, method+" "+uri)
	return nil, fmt.Errorf("unexpected SDK request: %s %s", method, uri)
}

func TestIaaSSDKValidationErrorsAreReturned(t *testing.T) {
	for _, resource := range []string{"disk", "product disk", "packetfilter", "server", "product server", "switch"} {
		for _, input := range []string{"JSON", "flags"} {
			t.Run(resource+"/"+input, func(t *testing.T) {
				commandLine := newCLI()
				caller := &unexpectedAPICaller{}
				setDiskAPIFactory(commandLine, func() (diskapi.API, error) { return diskapi.NewAPI(caller), nil })
				setDiskPlanAPIFactory(commandLine, func() (diskplanapi.API, error) { return diskplanapi.NewSDKAPI(caller), nil })
				setPacketFilterAPIFactory(commandLine, func() (packetfilterapi.API, error) { return packetfilterapi.NewAPI(caller), nil })
				setServerAPIFactory(commandLine, func() (serverapi.API, error) { return serverapi.NewAPI(caller), nil })
				setServerPlanAPIFactory(commandLine, func() (serverplanapi.API, error) { return serverplanapi.NewSDKAPI(caller), nil })
				setSwitchAPIFactory(commandLine, func() (switchapi.API, error) { return switchapi.NewAPI(caller), nil })
				args := append([]string{"iaas-api"}, strings.Fields(resource)...)
				args = append(args, "read")
				if input == "JSON" {
					args = append(args, "--request", `{"Zone":"test-zone"}`)
				} else {
					args = append(args, "--zone", "test-zone", "--id", "0")
				}
				var stdout, stderr bytes.Buffer
				code := runCLI(args, &stdout, &stderr, commandLine)
				if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "ID") ||
					!strings.Contains(stderr.String(), "required") || len(caller.calls) != 0 {
					t.Fatalf("code=%d stdout=%q stderr=%q HTTP calls=%+v; want SDK validation error", code, stdout.String(), stderr.String(), caller.calls)
				}
			})
		}
	}
}

func TestIaaSEmptyUpdatesReachSDK(t *testing.T) {
	for _, resource := range []string{"server", "disk", "packetfilter"} {
		for _, input := range []string{"JSON", "flags"} {
			t.Run(resource+"/"+input, func(t *testing.T) {
				commandLine := newCLI()
				serverAPI := &serverAPITestDouble{}
				diskAPI := &diskAPITestDouble{}
				filterAPI := &packetFilterUpdateRecorder{}
				setServerAPIFactory(commandLine, func() (serverapi.API, error) { return serverAPI, nil })
				setDiskAPIFactory(commandLine, func() (diskapi.API, error) { return diskAPI, nil })
				setPacketFilterAPIFactory(commandLine, func() (packetfilterapi.API, error) { return filterAPI, nil })
				args := []string{"iaas-api", resource, "update"}
				if input == "JSON" {
					args = append(args, "--request", `{"Zone":"test-zone","ID":123}`)
				} else {
					args = append(args, "--zone", "test-zone", "--id", "123")
				}
				var stdout, stderr bytes.Buffer
				code := runCLI(args, &stdout, &stderr, commandLine)
				require.Equal(t, 0, code, "code=%d stderr=%q; want request forwarded", code, stderr.String())
				require.EqualValues(t, 0, stderr.Len(), "unexpected value")
				switch resource {
				case "server":
					req := serverAPI.updateRequest
					require.NotNil(t, req, "unexpected request: %+v", req)
					require.EqualValues(t, 123, req.ID, "unexpected value")
					require.Equal(t, "test-zone", req.Zone, "unexpected value")
					require.Nil(t, req.Name, "should be nil")
					require.Nil(t, req.Tags, "should be nil")
					require.Nil(t, req.CPU, "should be nil")
				case "disk":
					req2 := diskAPI.updateRequest
					require.NotNil(t, req2, "unexpected request: %+v", req2)
					require.EqualValues(t, 123, req2.ID, "unexpected value")
					require.Equal(t, "test-zone", req2.Zone, "unexpected value")
					require.Nil(t, req2.Name, "should be nil")
					require.Nil(t, req2.Tags, "should be nil")
					require.Nil(t, req2.Connection, "should be nil")
				case "packetfilter":
					req3 := filterAPI.request
					require.NotNil(t, req3, "unexpected request: %+v", req3)
					require.EqualValues(t, 123, req3.ID, "unexpected value")
					require.Equal(t, "test-zone", req3.Zone, "unexpected value")
					require.Nil(t, req3.Name, "should be nil")
					require.Nil(t, req3.Expression, "should be nil")
				}
			})
		}
	}
}

func TestArchiveOSTypeCanBeCombinedWithNamesAndTags(t *testing.T) {
	for _, input := range []string{"JSON", "flags"} {
		t.Run(input, func(t *testing.T) {
			api := &archiveAPITestDouble{}
			commandLine := newCLI()
			setArchiveAPIFactory(commandLine, func() (archiveapi.API, error) { return api, nil })
			args := []string{"iaas-api", "archive", "find"}
			if input == "JSON" {
				args = append(args, "--request", fmt.Sprintf(`{"Zone":"test-zone","OSType":%d,"Names":["image"],"Tags":["custom"]}`, ostype.Ubuntu2404))
			} else {
				args = append(args, "--zone", "test-zone", "--os-type", "ubuntu2404", "--tags", "custom")
			}
			var stdout, stderr bytes.Buffer
			code := runCLI(args, &stdout, &stderr, commandLine)
			require.Equal(t, 0, code, "code=%d stderr=%q; want combined search forwarded", code, stderr.String())
			require.EqualValues(t, 0, stderr.Len(), "unexpected value")
			require.Len(t, api.findRequests, 1, "requests: %+v", api.findRequests)
			req := api.findRequests[0]
			require.Equal(t, ostype.Ubuntu2404, req.OSType, "unexpected request: %+v", req)
			require.Len(t, req.Tags, 1, "unexpected length")
			require.Equal(t, "custom", req.Tags[0], "unexpected value")
			if input == "JSON" && (len(req.Names) != 1 || req.Names[0] != "image") {
				t.Fatalf("names were not preserved: %+v", req)
			}
		})
	}
}

func TestPacketFilterMissingHashIsForwardedAndAPIErrorsAreReturned(t *testing.T) {
	for _, input := range []string{"JSON", "flags"} {
		t.Run(input, func(t *testing.T) {
			api := &packetFilterUpdateRecorder{err: errors.New("API rejected expression update")}
			commandLine := newCLI()
			setPacketFilterAPIFactory(commandLine, func() (packetfilterapi.API, error) { return api, nil })
			args := []string{"iaas-api", "packetfilter", "update"}
			if input == "JSON" {
				args = append(args, "--request", `{"Zone":"test-zone","ID":123,"Expression":[]}`)
			} else {
				args = append(args, "--zone", "test-zone", "--id", "123", "--expressions", `[]`)
			}
			var stdout, stderr bytes.Buffer
			code := runCLI(args, &stdout, &stderr, commandLine)
			if code != 1 || stdout.Len() != 0 || stderr.String() != api.err.Error()+"\n" {
				t.Fatalf("code=%d stdout=%q stderr=%q; want API error", code, stdout.String(), stderr.String())
			}
			require.NotNil(t, api.request)
			require.Empty(t, api.request.Expression)
			require.Empty(t, api.request.OriginalExpressionHash)
		})
	}
}

type packetFilterUpdateRecorder struct {
	packetfilterapi.API
	request *packetfilterapi.UpdateRequest
	err     error
}

func (api *packetFilterUpdateRecorder) UpdateWithContext(_ context.Context, request *packetfilterapi.UpdateRequest) (*iaas.PacketFilter, error) {
	api.request = request
	if api.err != nil {
		return nil, api.err
	}
	return &iaas.PacketFilter{ID: request.ID}, nil
}
