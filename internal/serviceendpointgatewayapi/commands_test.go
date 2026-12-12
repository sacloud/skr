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

package serviceendpointgatewayapi

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	v1 "github.com/sacloud/sacloud-sdk-go/api/service-endpoint-gateway/apis/v1"
)

// fakeApplianceAPI は ApplianceAPI の動作を置き換えるテスト用実装です。
type fakeApplianceAPI struct {
	createRequest v1.ModelsApplianceCreateServiceEndpointGatewayRequest
	createErr     error
}

func (f *fakeApplianceAPI) List(context.Context) (*v1.ModelsApplianceListServiceEndpointGatewaysResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) Read(context.Context, string) (*v1.ModelsApplianceReadServiceEndpointGatewayResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) Create(_ context.Context, request v1.ModelsApplianceCreateServiceEndpointGatewayRequest) (*v1.ModelsApplianceCreateServiceEndpointGatewayResponseBody, error) {
	f.createRequest = request
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &v1.ModelsApplianceCreateServiceEndpointGatewayResponseBody{}, nil
}

func (f *fakeApplianceAPI) Update(context.Context, string, v1.ModelsApplianceUpdateServiceEndpointGatewayRequest) (*v1.ModelsApplianceReadServiceEndpointGatewayResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) Apply(context.Context, string) error {
	return errors.New("not implemented")
}

func (f *fakeApplianceAPI) Delete(context.Context, string) error {
	return errors.New("not implemented")
}

func (f *fakeApplianceAPI) ReadInterface(context.Context, string, string) (*v1.ModelsApplianceReadServiceEndpointGatewayInterfaceResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) ReadPowerStatus(context.Context, string) (*v1.ModelsPowerReadServiceEndpointGatewayPowerStatusResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) PowerOn(context.Context, string) (*v1.ModelsPowerUpdateServiceEndpointGatewayPowerStatusResponseBody, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeApplianceAPI) Shutdown(context.Context, string) error {
	return errors.New("not implemented")
}

func (f *fakeApplianceAPI) Reset(context.Context, string) error {
	return errors.New("not implemented")
}

// requestInput は --request の JSON を指定した入力を返します。
func requestInput(value string) ApplianceCreateInput {
	var input ApplianceCreateInput
	input.PlainRequestFlag.Request = &value
	return input
}

func TestApplianceCreateInputRequest(t *testing.T) {
	t.Run("builds request from flags", func(t *testing.T) {
		input := ApplianceCreateInput{
			SwitchID:       new("112900500001"),
			NetworkMaskLen: new(24),
			ServerIPs:      []string{"192.168.2.100", "192.168.2.101"},
		}
		request, err := input.Request()
		require.NoError(t, err)
		remark := request.Appliance.Remark
		require.Equal(t, "112900500001", remark.Switch.ID)
		require.EqualValues(t, 24, remark.Network.NetworkMaskLen)
		require.Equal(t, []v1.ModelsRemarkServerRemark{{IPAddress: "192.168.2.100"}, {IPAddress: "192.168.2.101"}}, remark.Servers)
	})

	t.Run("sends empty servers without server ip", func(t *testing.T) {
		input := ApplianceCreateInput{SwitchID: new("112900500001"), NetworkMaskLen: new(24)}
		request, err := input.Request()
		require.NoError(t, err)
		// Servers は API のリクエストで必須のため、未指定でも空配列を送る
		require.Equal(t, []v1.ModelsRemarkServerRemark{}, request.Appliance.Remark.Servers)
	})

	t.Run("rejects network mask len out of range", func(t *testing.T) {
		for _, mask := range []int{-1, math.MaxInt32 + 1} {
			_, err := ApplianceCreateInput{SwitchID: new("112900500001"), NetworkMaskLen: &mask}.Request()
			require.ErrorContains(t, err, "--network-mask-len は 0 から")
		}
	})

	t.Run("builds request from request json", func(t *testing.T) {
		requestJSON := `{"Appliance":{"Remark":{"Switch":{"ID":"112900500001"},"Network":{"NetworkMaskLen":28},"Servers":[{"IPAddress":"192.168.2.100"}]}}}`
		request, err := requestInput(requestJSON).Request()
		require.NoError(t, err)
		remark := request.Appliance.Remark
		require.Equal(t, "112900500001", remark.Switch.ID)
		require.EqualValues(t, 28, remark.Network.NetworkMaskLen)
		require.Equal(t, []v1.ModelsRemarkServerRemark{{IPAddress: "192.168.2.100"}}, remark.Servers)
	})

	t.Run("builds request from request file", func(t *testing.T) {
		input := ApplianceCreateInput{}
		input.PlainRequestFlag.Request = new("@testdata/create-request.json")
		request, err := input.Request()
		require.NoError(t, err)
		remark := request.Appliance.Remark
		require.Equal(t, "112900500001", remark.Switch.ID)
		require.EqualValues(t, 24, remark.Network.NetworkMaskLen)
		require.Equal(t, []v1.ModelsRemarkServerRemark{{IPAddress: "192.168.2.100"}}, remark.Servers)
	})

	t.Run("rejects fields the API sets automatically", func(t *testing.T) {
		// Class と Plan は SDK が設定するため、利用者の指定は未知のフィールドとして拒否します
		_, err := requestInput(`{"Appliance":{"Class":"x","Remark":{"Switch":{"ID":"112900500001"}}}}`).Request()
		require.ErrorContains(t, err, "Class")
	})

	t.Run("request and flags are mutually exclusive", func(t *testing.T) {
		input := requestInput("{}")
		input.SwitchID = new("112900500001")
		_, err := input.Request()
		require.ErrorContains(t, err, "--request と個別フラグは併用できません")
	})

	t.Run("missing switch id", func(t *testing.T) {
		_, err := ApplianceCreateInput{NetworkMaskLen: new(24)}.Request()
		require.ErrorContains(t, err, "--switch-id が必要です")
	})

	t.Run("missing network mask len", func(t *testing.T) {
		_, err := ApplianceCreateInput{SwitchID: new("112900500001")}.Request()
		require.ErrorContains(t, err, "--network-mask-len が必要です")
	})

	t.Run("no input", func(t *testing.T) {
		_, err := ApplianceCreateInput{}.Request()
		require.ErrorContains(t, err, "--request または個別フラグが必要です")
	})

	t.Run("missing request file", func(t *testing.T) {
		_, err := requestInput("@missing-request.json").Request()
		require.Error(t, err)
	})

	t.Run("invalid request json", func(t *testing.T) {
		_, err := requestInput("{invalid").Request()
		require.ErrorContains(t, err, "decode request JSON")
	})
}

func TestApplianceCreateInputCall(t *testing.T) {
	t.Run("passes request to api", func(t *testing.T) {
		fake := &fakeApplianceAPI{}
		request := &v1.ModelsApplianceCreateServiceEndpointGatewayRequest{}
		request.Appliance.Remark.Switch.ID = "112900500001"
		_, err := ApplianceCreateInput{}.Call(t.Context(), fake, request)
		require.NoError(t, err)
		require.Equal(t, *request, fake.createRequest)
	})

	t.Run("api error", func(t *testing.T) {
		fake := &fakeApplianceAPI{createErr: errors.New("api error")}
		_, err := ApplianceCreateInput{}.Call(t.Context(), fake, &v1.ModelsApplianceCreateServiceEndpointGatewayRequest{})
		require.ErrorContains(t, err, "api error")
	})
}
