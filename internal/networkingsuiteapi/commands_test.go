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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

const (
	testGroupSRN  = "srnv1:sakura-is1:sakura.networking-suite.subnet-group:1234567890"
	testSubnetSRN = "srnv1:sakura-is1b:sakura.networking-suite.subnet:2345678901"
)

// mustCall は、入力からリクエストを組み立てて API を呼び出し、結果を返します。
func mustCall[Req any, Op core.Operation[*v1.Client, Req]](t *testing.T, client *v1.Client, input Op) any {
	t.Helper()
	request, err := input.Request()
	require.NoError(t, err)
	result, err := input.Call(t.Context(), client, request)
	require.NoError(t, err)
	return result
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

	client, err := NewClient(false)
	require.NoError(t, err)

	mustCall(t, client, SubnetListInput{SubnetGroupSRN: testGroupSRN})

	mustCall(t, client, SubnetCreateInput{
		Name: new("subnet"), Description: new("subnet description"),
		IPv4AddressRange: new("10.0.0.0/24"), Zone: new("is1b"), SubnetGroupSRN: new(testGroupSRN),
	})
	require.Equal(t, map[string]any{
		"Name": "subnet", "Description": "subnet description", "IPv4AddressRangeCIDR": "10.0.0.0/24",
		"Zone": map[string]any{"Code": "is1b"}, "SubnetGroup": map[string]any{"SRN": testGroupSRN},
	}, gotCreateSubnet)

	// --request 経路でも同じ wire body になる
	mustCall(t, client, SubnetCreateInput{
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-subnet","Description":"json subnet","IPv4AddressRangeCIDR":"10.0.0.0/24","Zone":{"Code":"is1b"},"SubnetGroup":{"SRN":"` + testGroupSRN + `"}}`)},
	})
	require.Equal(t, map[string]any{
		"Name": "json-subnet", "Description": "json subnet", "IPv4AddressRangeCIDR": "10.0.0.0/24",
		"Zone": map[string]any{"Code": "is1b"}, "SubnetGroup": map[string]any{"SRN": testGroupSRN},
	}, gotCreateSubnet)

	mustCall(t, client, SubnetReadInput{SRN: testSubnetSRN})

	mustCall(t, client, SubnetUpdateInput{
		SRN:              testSubnetSRN,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-renamed","Description":"json renamed"}`)},
	})
	require.Equal(t, map[string]any{"Name": "json-renamed", "Description": "json renamed"}, gotUpdateSubnet)

	mustCall(t, client, SubnetUpdateInput{
		SRN: testSubnetSRN, Name: new("subnet"), Description: new("updated"),
	})
	require.Equal(t, map[string]any{"Name": "subnet", "Description": "updated"}, gotUpdateSubnet)

	mustCall(t, client, SubnetDeleteInput{SRN: testSubnetSRN})

	ipAddress := "10.0.0.10"
	mustCall(t, client, InterfaceConnectionCreateInput{
		InterfaceSRN: new(interfaceSRN), SubnetSRN: new(testSubnetSRN), EphemeralIPv4Address: &ipAddress,
	})
	require.Equal(t, map[string]any{
		"Interface": map[string]any{"SRN": interfaceSRN}, "Subnet": map[string]any{"SRN": testSubnetSRN},
		"EphemeralIPv4Address": ipAddress,
	}, gotCreateConnection)

	mustCall(t, client, InterfaceConnectionDeleteInput{SRN: connectionSRN})

	mustCall(t, client, AddressListInput{SubnetSRN: testSubnetSRN, InterfaceConnectionSRN: new(connectionSRN)})
	require.Equal(t, testSubnetSRN, gotAddressQuery.Get("subnetSRN"))
	require.Equal(t, connectionSRN, gotAddressQuery.Get("interfaceConnectionSRN"))

	mustCall(t, client, AddressReadInput{SRN: addressSRN})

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

	client, err := NewClient(false)
	require.NoError(t, err)

	mustCall(t, client, SubnetGroupListInput{})

	// --request 経路でも同じ wire body になる
	mustCall(t, client, SubnetGroupCreateInput{
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-group","Description":"json description","IPv4AddressRangeCIDR":"10.0.0.0/20","Region":{"Code":"is1"}}`)},
	})
	require.Equal(t, map[string]any{
		"Name": "json-group", "Description": "json description",
		"IPv4AddressRangeCIDR": "10.0.0.0/20", "Region": map[string]any{"Code": "is1"},
	}, gotCreate)

	mustCall(t, client, SubnetGroupCreateInput{
		Name: new("test-group"), Description: new("test description"),
		IPv4AddressRange: new("10.0.0.0/20"), Region: new("is1"),
	})
	require.Equal(t, map[string]any{
		"Name": "test-group", "Description": "test description",
		"IPv4AddressRangeCIDR": "10.0.0.0/20", "Region": map[string]any{"Code": "is1"},
	}, gotCreate)

	// SRN がない読み取りは API を呼ぶ前にエラーにする
	_, err = SubnetGroupReadInput{}.Request()
	require.Error(t, err)

	mustCall(t, client, SubnetGroupReadInput{SRN: testGroupSRN})

	mustCall(t, client, SubnetGroupUpdateInput{
		SRN: testGroupSRN, Name: new("changed-group"), Description: new("changed description"),
	})
	require.Equal(t, map[string]any{"Name": "changed-group", "Description": "changed description"}, gotUpdate)

	mustCall(t, client, SubnetGroupUpdateInput{
		SRN:              testGroupSRN,
		PlainRequestFlag: core.PlainRequestFlag{Request: new(`{"Name":"json-changed","Description":"json changed"}`)},
	})
	require.Equal(t, map[string]any{"Name": "json-changed", "Description": "json changed"}, gotUpdate)

	mustCall(t, client, SubnetGroupDeleteInput{SRN: testGroupSRN})

	require.Equal(t, []string{
		"GET /api/cloud/1.1/networking-suite/subnet-groups",
		"POST /api/cloud/1.1/networking-suite/subnet-groups",
		"POST /api/cloud/1.1/networking-suite/subnet-groups",
		"GET /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"PUT /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"PUT /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
		"DELETE /api/cloud/1.1/networking-suite/subnet-groups/1234567890",
	}, gotMethods)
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

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}
