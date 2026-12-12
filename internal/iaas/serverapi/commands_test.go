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

package serverapi

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

func TestParseDevices(t *testing.T) {
	for _, test := range []struct {
		input   string
		plan    int64
		size    int
		archive int64
	}{
		{"archive-id=123,plan-id=4,size-gb=20", 4, 20, 123},
		{"size-gb=100,plan-id=4", 4, 100, 0},
	} {
		value, err := parseDisk(test.input, "server")
		if err != nil {
			t.Fatal(err)
		}
		if int64(value.DiskPlanID) != test.plan || value.SizeGB != test.size ||
			int64(value.SourceArchiveID) != test.archive || value.Name != "server" || value.Connection != "virtio" {
			t.Fatalf("unexpected disk: %+v", value)
		}
	}
	for _, upstream := range []string{"shared", "disconnected", "123", "9223372036854775807"} {
		value, err := parseNIC("upstream=" + upstream)
		if err != nil || value.Upstream != upstream {
			t.Fatalf("NIC = %+v, error = %v", value, err)
		}
	}
}

func TestParseDevicesRejectInvalidInputsWithoutEcho(t *testing.T) {
	for _, input := range []string{
		"", "plan-id=4", "size-gb=20", "archive-id=123",
		"plan-id=0,size-gb=20", "plan-id=-4,size-gb=20",
		"plan-id=4,size-gb=0", "plan-id=4,size-gb=-1",
		"plan-id=4,size-gb=20,archive-id=0",
		"plan-id=4,size-gb=20,archive-id=-1",
		"plan-id=9223372036854775808,size-gb=20",
		"plan-id=4,size-gb=9223372036854775808",
		"plan-id=4,size-gb=20,archive-id=9223372036854775808",
		"plan-id=4,size-gb=20,plan-id=4", "plan-id=4,size-gb=20,",
		"plan-id=4,,size-gb=20", "plan-id=,size-gb=20", "plan-id=4,size-gb",
		"plan-id=4,size-gb=20=secret-value", "password=secret-value",
		"plan-id=4,size-gb=secret-value", "plan-id=+4,size-gb=20",
		"plan-id=4, size-gb=20", "plan-id=4,size-gb=20\n",
	} {
		if _, err := parseDisk(input, "server"); err == nil || strings.Contains(err.Error(), "secret-value") {
			t.Errorf("input %q: error = %v", input, err)
		}
	}
	for _, input := range []string{
		"", "upstream=", "upstream=0", "upstream=-1", "upstream=+123",
		"upstream=9223372036854775808", "upstream=123\n", "upstream=secret-value",
		"upstream=shared,upstream=disconnected", "upstream=shared,",
		"password=secret-value", "upstream=shared=secret-value",
	} {
		if _, err := parseNIC(input); err == nil || strings.Contains(err.Error(), "secret-value") {
			t.Errorf("input %q: error = %v", input, err)
		}
	}
}

// createInput は、必須の個別フラグを設定した作成の入力を返します。
func createInput(zone string) CreateInput {
	name, cpu, memoryGB := "server", 1, 1
	return CreateInput{Zone: &zone, Name: &name, CPU: &cpu, MemoryGB: &memoryGB}
}

func TestCreateInputRequestBuildsDevices(t *testing.T) {
	t.Run("ディスクと NIC を指定した順に設定する", func(t *testing.T) {
		input := createInput("is1b")
		input.Disks = []string{"archive-id=123,plan-id=4,size-gb=20", "plan-id=4,size-gb=100"}
		input.NICs = []string{"upstream=shared", "upstream=disconnected"}

		request, err := input.Request()

		require.NoError(t, err)
		require.Len(t, request.Disks, 2)
		require.EqualValues(t, 123, request.Disks[0].SourceArchiveID)
		require.Equal(t, 100, request.Disks[1].SizeGB)
		require.Equal(t, "server", request.Disks[0].Name)
		require.Equal(t, "server", request.Disks[1].Name)
		require.Len(t, request.NetworkInterfaces, 2)
		require.Equal(t, "shared", request.NetworkInterfaces[0].Upstream)
		require.Equal(t, "disconnected", request.NetworkInterfaces[1].Upstream)
	})

	t.Run("スイッチの ID を NIC の接続先に設定する", func(t *testing.T) {
		input := createInput("is1b")
		input.NICs = []string{"upstream=123", "upstream=456"}

		request, err := input.Request()

		require.NoError(t, err)
		require.Len(t, request.NetworkInterfaces, 2)
		require.Equal(t, "123", request.NetworkInterfaces[0].Upstream)
		require.Equal(t, "456", request.NetworkInterfaces[1].Upstream)
	})

	t.Run("空のディスクは作成後の起動と併用できる", func(t *testing.T) {
		input := createInput("is1b")
		boot := true
		input.BootAfterCreate = &boot
		input.Disks = []string{"plan-id=4,size-gb=20"}

		_, err := input.Request()

		require.NoError(t, err)
	})

	t.Run("ディスクも NIC も指定しない", func(t *testing.T) {
		request, err := createInput("is1b").Request()

		require.NoError(t, err)
		require.Empty(t, request.Disks)
		require.Empty(t, request.NetworkInterfaces)
	})
}

func TestCreateInputRequestRejectsInvalidInput(t *testing.T) {
	boot := true
	empty := "{}"
	for _, test := range []struct {
		name   string
		modify func(*CreateInput)
		want   string
	}{
		{"アーカイブから作るディスクと作成後の起動", func(in *CreateInput) {
			in.Disks = []string{"archive-id=123,plan-id=4,size-gb=20"}
			in.BootAfterCreate = &boot
		}, "--boot-after-create"},
		{"ディスクの項目の不足", func(in *CreateInput) { in.Disks = []string{"archive-id=123"} }, "--disk の 1 個目"},
		{"ディスクのサイズの不足", func(in *CreateInput) { in.Disks = []string{"plan-id=4"} }, "size-gb"},
		{"正でないディスクプラン", func(in *CreateInput) { in.Disks = []string{"plan-id=0,size-gb=20"} }, "--disk の 1 個目"},
		{"2 個目のディスクが空", func(in *CreateInput) { in.Disks = []string{"plan-id=4,size-gb=20", ""} }, "--disk の 2 個目"},
		{"不正な NIC", func(in *CreateInput) { in.NICs = []string{"upstream=wrong"} }, "--nic の 1 個目"},
		{"2 個目の NIC に shared", func(in *CreateInput) { in.NICs = []string{"upstream=disconnected", "upstream=shared"} }, "先頭"},
		{"shared の繰り返し", func(in *CreateInput) { in.NICs = []string{"upstream=shared", "upstream=shared"} }, "--nic の 2 個目"},
		{"--request とディスク", func(in *CreateInput) {
			*in = CreateInput{Disks: []string{""}}
			in.PlainRequestFlag.Request = &empty
		}, "併用できません"},
		{"--request と NIC", func(in *CreateInput) {
			*in = CreateInput{NICs: []string{""}}
			in.PlainRequestFlag.Request = &empty
		}, "併用できません"},
		{"名前の不足", func(in *CreateInput) {
			in.Name = nil
			in.Disks = []string{"plan-id=4,size-gb=20"}
		}, "--name が必要です"},
		{"入力なし", func(in *CreateInput) { *in = CreateInput{} }, "--zone が必要です"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := createInput("is1b")
			test.modify(&input)

			_, err := input.Request()

			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestCreateInputRequestValidatesZone(t *testing.T) {
	t.Run("個別フラグ", func(t *testing.T) {
		_, err := createInput("all").Request()

		require.ErrorContains(t, err, `Zone に "all"`)
	})

	t.Run("JSON", func(t *testing.T) {
		request := `{"Zone":"all","Name":"json","CPU":2,"MemoryGB":4}`
		input := CreateInput{}
		input.PlainRequestFlag.Request = &request

		_, err := input.Request()

		require.ErrorContains(t, err, `Zone に "all"`)
	})
}

type bootTestAPI struct {
	API
	request *BootRequest
}

func (a *bootTestAPI) BootWithContext(_ context.Context, request *BootRequest) error {
	a.request = request
	return nil
}

func TestBootCommandOptionalUserData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user-data.yaml")
	data := "#cloud-config\nhostname: example\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		args      []string
		want      string
		wantError bool
	}{
		{name: "omitted"},
		{name: "file", args: []string{"--user-data", "@" + path}, want: data},
		{name: "explicit empty", args: []string{"--user-data", ""}, wantError: true},
		{name: "inline", args: []string{"--user-data", "secret-value"}, wantError: true},
		{name: "missing file", args: []string{"--user-data", "@" + path + ".missing"}, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := BootCommand{}
			parser, err := kong.New(&command)
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := parser.Parse(append([]string{"--zone", "is1b", "--id", "123"}, test.args...))
			if err != nil {
				t.Fatal(err)
			}
			api := &bootTestAPI{}
			command.factory = func() (API, error) { return api, nil }
			command.runtime = core.Runtime{}
			err = command.Run(ctx)
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, wantError = %v", err, test.wantError)
			}
			if test.wantError {
				if api.request != nil || strings.Contains(err.Error(), "secret-value") {
					t.Fatalf("invalid input reached API or was echoed: %v", err)
				}
				return
			}
			if api.request == nil || api.request.Zone != "is1b" || api.request.ID != 123 || api.request.UserData != test.want {
				t.Fatalf("unexpected Boot request: %+v", api.request)
			}
		})
	}
}

func TestReadUserData(t *testing.T) {
	userData := "#cloud-config\nssh_authorized_keys:\n  - ssh-ed25519 AAAA-example\n"
	path := filepath.Join(t.TempDir(), "user-data.yaml")
	if err := os.WriteFile(path, []byte(userData), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		input   string
		stdin   io.Reader
		want    string
		wantErr string
	}{
		{name: "file", input: "@" + path, want: userData},
		{name: "standard input", input: "-", stdin: strings.NewReader(userData), want: userData},
		{name: "inline rejected", input: userData, wantErr: "--user-data は @path.yaml または -"},
		{name: "empty input", input: "-", stdin: strings.NewReader(" \n"), wantErr: "user-data is empty"},
		{name: "missing file", input: "@missing", wantErr: "read user-data file"},
		{name: "empty file path", input: "@", wantErr: "--user-data は @path.yaml または -"},
		{name: "stdin read failure", input: "-", stdin: errorReader{}, wantErr: "read user-data from standard input"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := readUserData(test.input, test.stdin)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("readUserData() error = %v, want containing %q", err, test.wantErr)
				}
				if strings.Contains(err.Error(), "AAAA-example") {
					t.Fatalf("readUserData() error leaked user-data: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("readUserData() error = %v", err)
			}
			if got != test.want {
				t.Errorf("readUserData() = %q, want %q", got, test.want)
			}
		})
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}
