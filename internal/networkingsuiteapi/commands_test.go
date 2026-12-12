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

package networkingsuiteapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/alecthomas/kong"
	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

const (
	testGroupSRN  = "srnv1:sakura-is1:sakura.networking-suite.subnet-group:1234567890"
	testSubnetSRN = "srnv1:sakura-is1b:sakura.networking-suite.subnet:2345678901"
)

// testRuntime は出力を outputs へ記録する共通処理を返します。
func testRuntime(outputs *[]any) core.Runtime {
	return core.Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput: func(_ *kong.Context, value any) error {
			*outputs = append(*outputs, value)
			return nil
		},
	}
}

// sdkClientFactory は setTestClient で設定したエンドポイントの SDK クライアントを返します。
func sdkClientFactory() (*v1.Client, error) {
	return NewClient(false)
}

func TestInterfaceConnectionCreateRequiresFlagsWithoutRequestHint(t *testing.T) {
	_, err := InterfaceConnectionCreateInput{}.Request()
	require.ErrorContains(t, err, "--interface-srn")
	require.ErrorContains(t, err, "--subnet-srn")
	require.NotContains(t, err.Error(), "--request")
}

func TestNetworkingSuiteCommandsUseSDKRequests(t *testing.T) {
	const (
		connectionSRN = "srnv1:sakura-is1b:sakura.networking-suite.interface-connection:3456789012"
		addressSRN    = "srnv1:sakura-is1b:sakura.networking-suite.address:4567890123"
		interfaceSRN  = "srnv1:sakura-is1b:sakura.iaas.interface:5678901234"
	)
	subnet := map[string]any{
		"SRN": testSubnetSRN, "Name": "subnet", "Description": "subnet description",
		"IPv4AddressRangeCIDR": "10.0.0.0/24", "Zone": map[string]string{"Code": "is1b"},
		"SubnetGroup": map[string]string{"SRN": testGroupSRN},
	}
	connection := map[string]any{
		"SRN": connectionSRN, "EphemeralIPv4Address": "10.0.0.10",
	}
	address := map[string]any{
		"SRN": addressSRN, "AddressType": "EPHEMERAL_ADDRESS", "IPVersion": "IPv4",
		"IPAddress": "10.0.0.10", "Subnet": map[string]string{"SRN": testSubnetSRN},
	}
	var got []string
	var gotCreateSubnet, gotUpdateSubnet, gotCreateConnection map[string]any
	var gotAddressQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		got = append(got, request.Method+" "+request.URL.Path)
		switch request.Method + " " + request.URL.Path {
		case "GET /api/cloud/1.1/networking-suite/subnets":
			_, _ = fmt.Fprintf(writer, `{"Total":1,"From":0,"Count":1,"Subnets":[%s]}`, mustJSON(subnet))
		case "POST /api/cloud/1.1/networking-suite/subnets":
			_ = json.NewDecoder(request.Body).Decode(&gotCreateSubnet)
			writer.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(writer).Encode(map[string]any{"Subnet": subnet})
		case "GET /api/cloud/1.1/networking-suite/subnets/2345678901":
			_ = json.NewEncoder(writer).Encode(map[string]any{"Subnet": subnet})
		case "PUT /api/cloud/1.1/networking-suite/subnets/2345678901":
			_ = json.NewDecoder(request.Body).Decode(&gotUpdateSubnet)
			_ = json.NewEncoder(writer).Encode(map[string]any{"Subnet": subnet})
		case "DELETE /api/cloud/1.1/networking-suite/subnets/2345678901",
			"DELETE /api/cloud/1.1/networking-suite/interface-connections/3456789012":
			writer.WriteHeader(http.StatusNoContent)
		case "POST /api/cloud/1.1/networking-suite/interface-connections":
			_ = json.NewDecoder(request.Body).Decode(&gotCreateConnection)
			writer.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(writer).Encode(map[string]any{"InterfaceConnection": connection})
		case "GET /api/cloud/1.1/networking-suite/addresses":
			gotAddressQuery = request.URL.Query()
			_, _ = fmt.Fprintf(writer, `{"Total":1,"From":0,"Count":1,"Addresses":[%s]}`, mustJSON(address))
		case "GET /api/cloud/1.1/networking-suite/addresses/4567890123":
			_ = json.NewEncoder(writer).Encode(map[string]any{"Address": address})
		default:
			http.Error(writer, "unexpected path", http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	setTestClient(t, server)

	var outputs []any
	commands := NewCommands(testRuntime(&outputs), sdkClientFactory)
	ctx := &kong.Context{}

	commands.Subnet.List.Input = SubnetListInput{SubnetGroupSRN: testGroupSRN}
	require.NoError(t, commands.Subnet.List.Run(ctx))

	commands.Subnet.Create.Input = SubnetCreateInput{
		Name: new("subnet"), Description: new("subnet description"),
		IPv4AddressRange: new("10.0.0.0/24"), Zone: new("is1b"), SubnetGroupSRN: new(testGroupSRN),
	}
	require.NoError(t, commands.Subnet.Create.Run(ctx))
	require.Equal(t, map[string]any{
		"Name": "subnet", "Description": "subnet description", "IPv4AddressRangeCIDR": "10.0.0.0/24",
		"Zone": map[string]any{"Code": "is1b"}, "SubnetGroup": map[string]any{"SRN": testGroupSRN},
	}, gotCreateSubnet)

	// --request 経路でも同じ wire body になる
	commands.Subnet.Create.Input = SubnetCreateInput{
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-subnet","Description":"json subnet","IPv4AddressRangeCIDR":"10.0.0.0/24","Zone":{"Code":"is1b"},"SubnetGroup":{"SRN":"` + testGroupSRN + `"}}`)},
	}
	require.NoError(t, commands.Subnet.Create.Run(ctx))
	require.Equal(t, map[string]any{
		"Name": "json-subnet", "Description": "json subnet", "IPv4AddressRangeCIDR": "10.0.0.0/24",
		"Zone": map[string]any{"Code": "is1b"}, "SubnetGroup": map[string]any{"SRN": testGroupSRN},
	}, gotCreateSubnet)

	commands.Subnet.Read.Input = SubnetReadInput{SRN: testSubnetSRN}
	require.NoError(t, commands.Subnet.Read.Run(ctx))

	commands.Subnet.Update.Input = SubnetUpdateInput{
		SRN:              testSubnetSRN,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-renamed","Description":"json renamed"}`)},
	}
	require.NoError(t, commands.Subnet.Update.Run(ctx))
	require.Equal(t, map[string]any{"Name": "json-renamed", "Description": "json renamed"}, gotUpdateSubnet)

	commands.Subnet.Update.Input = SubnetUpdateInput{
		SRN: testSubnetSRN, Name: new("subnet"), Description: new("updated"),
	}
	require.NoError(t, commands.Subnet.Update.Run(ctx))
	require.Equal(t, map[string]any{"Name": "subnet", "Description": "updated"}, gotUpdateSubnet)

	commands.Subnet.Delete.Input = SubnetDeleteInput{SRN: testSubnetSRN}
	require.NoError(t, commands.Subnet.Delete.Run(ctx))

	ipAddress := "10.0.0.10"
	commands.InterfaceConnection.Create.Input = InterfaceConnectionCreateInput{
		InterfaceSRN: new(interfaceSRN), SubnetSRN: new(testSubnetSRN), EphemeralIPv4Address: &ipAddress,
	}
	require.NoError(t, commands.InterfaceConnection.Create.Run(ctx))
	require.Equal(t, map[string]any{
		"Interface": map[string]any{"SRN": interfaceSRN}, "Subnet": map[string]any{"SRN": testSubnetSRN},
		"EphemeralIPv4Address": ipAddress,
	}, gotCreateConnection)

	commands.InterfaceConnection.Delete.Input = InterfaceConnectionDeleteInput{SRN: connectionSRN}
	require.NoError(t, commands.InterfaceConnection.Delete.Run(ctx))

	commands.Address.List.Input = AddressListInput{SubnetSRN: testSubnetSRN, InterfaceConnectionSRN: new(connectionSRN)}
	require.NoError(t, commands.Address.List.Run(ctx))
	require.Equal(t, testSubnetSRN, gotAddressQuery.Get("subnetSRN"))
	require.Equal(t, connectionSRN, gotAddressQuery.Get("interfaceConnectionSRN"))

	commands.Address.Read.Input = AddressReadInput{SRN: addressSRN}
	require.NoError(t, commands.Address.Read.Run(ctx))

	require.Equal(t, []string{
		"GET /api/cloud/1.1/networking-suite/subnets",
		"POST /api/cloud/1.1/networking-suite/subnets",
		"POST /api/cloud/1.1/networking-suite/subnets",
		"GET /api/cloud/1.1/networking-suite/subnets/2345678901",
		"PUT /api/cloud/1.1/networking-suite/subnets/2345678901",
		"PUT /api/cloud/1.1/networking-suite/subnets/2345678901",
		"DELETE /api/cloud/1.1/networking-suite/subnets/2345678901",
		"POST /api/cloud/1.1/networking-suite/interface-connections",
		"DELETE /api/cloud/1.1/networking-suite/interface-connections/3456789012",
		"GET /api/cloud/1.1/networking-suite/addresses",
		"GET /api/cloud/1.1/networking-suite/addresses/4567890123",
	}, got)
	require.Len(t, outputs, 9)
}

func TestSubnetGroupCommandsUseSDKRequests(t *testing.T) {
	var gotMethods []string
	var gotCreate, gotUpdate map[string]any
	item := map[string]any{
		"SRN": testGroupSRN, "Name": "test-group", "Description": "test description",
		"IPv4AddressRangeCIDR": "10.0.0.0/20", "Region": map[string]string{"Code": "is1"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		gotMethods = append(gotMethods, request.Method+" "+request.URL.Path)
		switch request.Method + " " + request.URL.Path {
		case "GET /api/cloud/1.1/networking-suite/subnet-groups":
			_ = json.NewEncoder(writer).Encode(map[string]any{
				"Total": 1, "From": 0, "Count": 1, "SubnetGroups": []map[string]any{item},
			})
		case "POST /api/cloud/1.1/networking-suite/subnet-groups":
			_ = json.NewDecoder(request.Body).Decode(&gotCreate)
			writer.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(writer).Encode(map[string]any{"SubnetGroup": item})
		case "GET /api/cloud/1.1/networking-suite/subnet-groups/1234567890":
			_ = json.NewEncoder(writer).Encode(map[string]any{"SubnetGroup": item})
		case "PUT /api/cloud/1.1/networking-suite/subnet-groups/1234567890":
			_ = json.NewDecoder(request.Body).Decode(&gotUpdate)
			_ = json.NewEncoder(writer).Encode(map[string]any{"SubnetGroup": item})
		case "DELETE /api/cloud/1.1/networking-suite/subnet-groups/1234567890":
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.Error(writer, "unexpected path", http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	setTestClient(t, server)

	var outputs []any
	commands := NewCommands(testRuntime(&outputs), sdkClientFactory)
	ctx := &kong.Context{}

	require.NoError(t, commands.SubnetGroup.List.Run(ctx))

	// --request 経路でも同じ wire body になる
	commands.SubnetGroup.Create.Input = SubnetGroupCreateInput{
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-group","Description":"json description","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"}}`)},
	}
	require.NoError(t, commands.SubnetGroup.Create.Run(ctx))
	require.Equal(t, map[string]any{
		"Name": "json-group", "Description": "json description",
		"IPv4AddressRangeCIDR": "10.0.0.0/20", "Region": map[string]any{"Code": "is1"},
	}, gotCreate)

	commands.SubnetGroup.Create.Input = SubnetGroupCreateInput{
		Name: new("test-group"), Description: new("test description"),
		IPv4AddressRange: new("10.0.0.0/20"), Region: new("is1"),
	}
	require.NoError(t, commands.SubnetGroup.Create.Run(ctx))
	require.Equal(t, map[string]any{
		"Name": "test-group", "Description": "test description",
		"IPv4AddressRangeCIDR": "10.0.0.0/20", "Region": map[string]any{"Code": "is1"},
	}, gotCreate)

	// SRN がない読み取りは API を呼ぶ前にエラーにする
	commands.SubnetGroup.Read.Input = SubnetGroupReadInput{}
	require.Error(t, commands.SubnetGroup.Read.Run(ctx))

	commands.SubnetGroup.Read.Input = SubnetGroupReadInput{SRN: testGroupSRN}
	require.NoError(t, commands.SubnetGroup.Read.Run(ctx))

	commands.SubnetGroup.Update.Input = SubnetGroupUpdateInput{
		SRN: testGroupSRN, Name: new("changed-group"), Description: new("changed description"),
	}
	require.NoError(t, commands.SubnetGroup.Update.Run(ctx))
	require.Equal(t, map[string]any{"Name": "changed-group", "Description": "changed description"}, gotUpdate)

	commands.SubnetGroup.Update.Input = SubnetGroupUpdateInput{
		SRN:              testGroupSRN,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-changed","Description":"json changed"}`)},
	}
	require.NoError(t, commands.SubnetGroup.Update.Run(ctx))
	require.Equal(t, map[string]any{"Name": "json-changed", "Description": "json changed"}, gotUpdate)

	commands.SubnetGroup.Delete.Input = SubnetGroupDeleteInput{SRN: testGroupSRN}
	require.NoError(t, commands.SubnetGroup.Delete.Run(ctx))

	require.Equal(t, []string{
		"GET /api/cloud/1.1/networking-suite/subnet-groups",
		"POST /api/cloud/1.1/networking-suite/subnet-groups",
		"POST /api/cloud/1.1/networking-suite/subnet-groups",
		"GET /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"PUT /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"PUT /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"DELETE /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
	}, gotMethods)
	require.Len(t, outputs, 6)
}

func TestCreateRequestInputValidation(t *testing.T) {
	const validJSON = `{"Name":"n","Description":"d","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"}}`
	for _, test := range []struct {
		name    string
		input   SubnetGroupCreateInput
		wantErr string
	}{
		{name: "missing flags", input: SubnetGroupCreateInput{}, wantErr: "--name"},
		{
			name:    "request and flag",
			input:   SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(`{}`)}, Name: new("name")},
			wantErr: "--request と個別フラグ",
		},
		{
			name:    "invalid json",
			input:   SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":`)}},
			wantErr: "decode request JSON",
		},
		{
			name: "wrong field type",
			input: SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{
				Request: new(`{"Name":12,"Description":"d","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"}}`),
			}},
			wantErr: "decode request JSON",
		},
		{
			name:    "trailing json",
			input:   SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(validJSON + ` {}`)}},
			wantErr: "余分なデータ",
		},
		{
			name:    "unknown field",
			input:   SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"n","Description":"d","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"},"Unknown":"x"}`)}},
			wantErr: "Unknown",
		},
		{
			name:    "missing request file",
			input:   SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new("@" + t.TempDir() + "/missing.json")}},
			wantErr: "read request file",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.input.Request()
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestRequestInputSuccessAndUnknownFieldOptIn(t *testing.T) {
	const withUnknown = `{"Name":"n","Description":"d","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"},"Unknown":"x"}`

	_, err := SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{Request: new(withUnknown)}}.Request()
	require.ErrorContains(t, err, "--allow-unknown-fields")

	request, err := SubnetGroupCreateInput{PlainRequestFlag: core.PlainRequestFlag{
		Request: new(withUnknown), AllowUnknownFields: true,
	}}.Request()
	require.NoError(t, err)
	require.Equal(t, "n", request.Name)

	flags, err := SubnetGroupCreateInput{
		Name: new("n"), Description: new("d"), IPv4AddressRange: new("10.0.0.0/20"), Region: new("is1"),
	}.Request()
	require.NoError(t, err)
	require.Equal(t, v1.Region{Code: "is1"}, flags.Region)
}

func TestSubnetCreateRejectsInvalidSubnetGroupSRN(t *testing.T) {
	_, err := SubnetCreateInput{
		Name: new("n"), Description: new("d"), IPv4AddressRange: new("10.0.1.0/24"),
		Zone: new("is1b"), SubnetGroupSRN: new(testSubnetSRN),
	}.Request()
	require.ErrorContains(t, err, "--subnet-group-srn")
}

func TestUpdateRequestValidation(t *testing.T) {
	_, err := SubnetGroupUpdateInput{SRN: "bad-srn", Name: new("n"), Description: new("d")}.Request()
	require.ErrorContains(t, err, "SRN の形式")

	_, err = SubnetGroupUpdateInput{SRN: testGroupSRN, Name: new("n")}.Request()
	require.ErrorContains(t, err, "--description")

	_, err = SubnetUpdateInput{
		SRN: testSubnetSRN, Name: new("n"),
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{}`)},
	}.Request()
	require.ErrorContains(t, err, "--request と個別フラグ")
}

func TestParseSRNRequiresExpectedResource(t *testing.T) {
	_, err := parseSRN(testSubnetSRN, subnetGroupResource)
	require.ErrorContains(t, err, "リソース種別")
	_, err = parseSRN("bad-srn", subnetGroupResource)
	require.Error(t, err)
}

func TestCommandErrorsAreReturned(t *testing.T) {
	sentinel := errors.New("client failure")
	var outputs []any
	commands := NewCommands(testRuntime(&outputs), func() (*v1.Client, error) { return nil, sentinel })
	err := commands.SubnetGroup.List.Run(&kong.Context{})
	require.ErrorIs(t, err, sentinel)
	require.Empty(t, outputs)
}

func setTestClient(t *testing.T, server *httptest.Server) {
	t.Helper()
	t.Setenv("SAKURA_PROFILE_DIR", t.TempDir())
	t.Setenv("SAKURA_ACCESS_TOKEN", "dummy-token")
	t.Setenv("SAKURA_ACCESS_TOKEN_SECRET", "dummy-secret")
	t.Setenv("SAKURA_ENDPOINTS_NETWORKING_SUITE", server.URL+"/api/cloud/1.1/")
}

func TestSDKClientBuildsWithEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	setTestClient(t, server)
	client, err := NewClient(false)
	require.NoError(t, err)
	require.NotNil(t, client)
}

func TestRuntimeReturnsOutputError(t *testing.T) {
	sentinel := errors.New("write failed")
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/cloud/1.1/networking-suite/subnet-groups" {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(writer, `{"Total":0,"From":0,"Count":0,"SubnetGroups":[]}`)
	}))
	t.Cleanup(server.Close)
	setTestClient(t, server)
	runtime := core.Runtime{
		ValidateOutput: func(*kong.Context) error { return nil },
		WriteOutput:    func(*kong.Context, any) error { return sentinel },
	}
	commands := NewCommands(runtime, sdkClientFactory)
	err := commands.SubnetGroup.List.Run(&kong.Context{})
	require.ErrorIs(t, err, sentinel)
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}
