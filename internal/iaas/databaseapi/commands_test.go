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

package databaseapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
	"github.com/stretchr/testify/require"
)

// fakeDatabaseAPI は作成と更新の呼び出しを記録するテスト用実装です。
// 他の操作は呼び出されない前提で、API interface を埋め込みます。
type fakeDatabaseAPI struct {
	API
	createZone    string
	createRequest *iaas.DatabaseCreateRequest
	updateZone    string
	updateID      types.ID
	updateRequest *iaas.DatabaseUpdateRequest
}

func (f *fakeDatabaseAPI) Create(_ context.Context, zone string, request *iaas.DatabaseCreateRequest) (*iaas.Database, error) {
	f.createZone = zone
	f.createRequest = request
	return &iaas.Database{ID: 123, Name: request.Name}, nil
}

func (f *fakeDatabaseAPI) Update(_ context.Context, zone string, id types.ID, request *iaas.DatabaseUpdateRequest) (*iaas.Database, error) {
	f.updateZone = zone
	f.updateID = id
	f.updateRequest = request
	return &iaas.Database{ID: id, Name: "db-01"}, nil
}

// writePasswordFile はパスワードを一時ファイルに書き込み、パスを返します。
func writePasswordFile(t *testing.T, password string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db-password.txt")
	require.NoError(t, os.WriteFile(path, []byte(password+"\n"), 0o600))
	return path
}

// writeRequestFile は API リクエスト JSON を一時ファイルに書き込み、パスを返します。
func writeRequestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db-request.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// replaceStdin は標準入力を content に差し替え、元に戻す関数を返します。
func replaceStdin(t *testing.T, content string) func() {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	_, err = w.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	oldStdin := os.Stdin
	os.Stdin = r
	return func() {
		os.Stdin = oldStdin
		require.NoError(t, r.Close())
	}
}

// baseCreateInput は必須項目を満たす作成の入力です。パスワードは一時ファイルから読み込みます。
func baseCreateInput(t *testing.T) CreateInput {
	t.Helper()
	return CreateInput{
		Zone:           "is1b",
		Name:           new("db-01"),
		PlanID:         new(int64(10)),
		SwitchID:       new(int64(112900500001)),
		IPAddresses:    []string{"192.168.0.11"},
		NetworkMaskLen: new(24),
		DatabaseType:   new("mariadb"),
		Username:       new("dbuser"),
		Password:       new("@" + writePasswordFile(t, "secret-password")),
	}
}

func TestCreateInputRequestWithFlags(t *testing.T) {
	t.Run("basic mariadb", func(t *testing.T) {
		request, err := baseCreateInput(t).Request()
		require.NoError(t, err)
		require.Equal(t, "db-01", request.Name)
		require.EqualValues(t, 10, request.PlanID)
		require.EqualValues(t, 112900500001, request.SwitchID)
		require.Equal(t, []string{"192.168.0.11"}, request.IPAddresses)
		require.Equal(t, 24, request.NetworkMaskLen)
		// RDBMS の種別は API の Conf.DatabaseName に対応します (MariaDB の表記は API の値)
		require.NotNil(t, request.Conf)
		require.Equal(t, "MariaDB", request.Conf.DatabaseName)
		require.NotNil(t, request.CommonSetting)
		require.Equal(t, "dbuser", request.CommonSetting.DefaultUser)
		require.Equal(t, "secret-password", request.CommonSetting.UserPassword)
		require.Nil(t, request.ReplicationSetting)
		require.Nil(t, request.BackupSetting)
	})

	t.Run("postgres with backup, web ui and disk encryption", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Description = new("tutorial")
		input.Tags = []string{"production", "managed"}
		input.PlanID = new(int64(30))
		input.DefaultRoute = new("192.168.0.1")
		input.Port = new(55432)
		input.SourceNetwork = []string{"192.168.0.0/24"}
		input.DatabaseType = new("postgres")
		input.DatabaseVersion = new("17")
		input.EnableWebUI = new(true)
		input.EnableBackup = new(true)
		input.BackupWeekdays = []string{"mon", "tue"}
		input.BackupStartTimeHour = new(2)
		input.BackupStartTimeMinute = new(15)
		input.EnableMonitoringSuite = new(true)
		input.DiskEncryptionAlgorithm = new("aes256_xts")
		input.DiskEncryptionKMSKey = new(int64(123))
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, types.Tags{"production", "managed"}, request.Tags)
		require.Equal(t, "192.168.0.1", request.DefaultRoute)
		// ポートは API の CommonSetting.ServicePort に対応します
		require.Equal(t, 55432, request.CommonSetting.ServicePort)
		require.Equal(t, []string{"192.168.0.0/24"}, request.CommonSetting.SourceNetwork)
		// Web UI は API の CommonSetting.WebUI に対応します
		require.Equal(t, types.WebUI("true"), request.CommonSetting.WebUI)
		require.Equal(t, "postgres", request.Conf.DatabaseName)
		require.Equal(t, "17", request.Conf.DatabaseVersion)
		// バックアップ開始時刻は API の BackupSetting.Time (HH:MM) に対応します
		require.Equal(t, "02:15", request.BackupSetting.Time)
		require.Equal(t, []types.EDayOfTheWeek{"mon", "tue"}, request.BackupSetting.DayOfWeek)
		require.Equal(t, 8, request.BackupSetting.Rotate)
		require.True(t, request.MonitoringSuite.Enabled)
		require.Equal(t, types.DiskEncryptionAlgorithms.AES256XTS, request.Disk.EncryptionAlgorithm)
		require.EqualValues(t, 123, request.Disk.EncryptionKeyID)
	})

	t.Run("backup time defaults to 00:00 when both time flags are omitted", func(t *testing.T) {
		input := baseCreateInput(t)
		input.EnableBackup = new(true)
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, "00:00", request.BackupSetting.Time)
	})

	t.Run("replication with two ip addresses", func(t *testing.T) {
		input := baseCreateInput(t)
		input.IPAddresses = []string{"192.168.0.11", "192.168.0.12"}
		input.EnableReplication = new(true)
		input.ReplicaUserPassword = new("@" + writePasswordFile(t, "replica-secret"))
		request, err := input.Request()
		require.NoError(t, err)
		require.Equal(t, []string{"192.168.0.11", "192.168.0.12"}, request.IPAddresses)
		// レプリケーションユーザーは API の CommonSetting のレプリカユーザーに対応します
		require.Equal(t, "replica", request.CommonSetting.ReplicaUser)
		require.Equal(t, "replica-secret", request.CommonSetting.ReplicaPassword)
		require.Equal(t, types.DatabaseReplicationModels.MasterSlave, request.ReplicationSetting.Model)
	})

	t.Run("password from standard input", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("-")
		request, err := input.buildRequest(strings.NewReader("stdin-password\n"))
		require.NoError(t, err)
		require.Equal(t, "stdin-password", request.CommonSetting.UserPassword)
	})
}

func TestCreateInputRequestValidation(t *testing.T) {
	for _, test := range []struct {
		name   string
		modify func(*CreateInput)
		want   string
	}{
		{"missing name", func(in *CreateInput) { in.Name = nil }, "--name が必要です"},
		{"missing plan id", func(in *CreateInput) { in.PlanID = nil }, "--plan-id が必要です"},
		{"missing switch id", func(in *CreateInput) { in.SwitchID = nil }, "--switch-id が必要です"},
		{"missing ip address", func(in *CreateInput) { in.IPAddresses = nil }, "--ip-address が必要です"},
		{"too many ip addresses", func(in *CreateInput) {
			in.IPAddresses = []string{"192.168.0.11", "192.168.0.12", "192.168.0.13"}
		}, "2個まで"},
		{"invalid ipv4", func(in *CreateInput) { in.IPAddresses = []string{"2001:db8::1"} }, "IPv4 アドレス"},
		{"missing mask len", func(in *CreateInput) { in.NetworkMaskLen = nil }, "--network-mask-len が必要です"},
		{"mask len out of range", func(in *CreateInput) { in.NetworkMaskLen = new(33) }, "1 から 32"},
		{"invalid database type", func(in *CreateInput) { in.DatabaseType = new("oracle") }, "mariadb または postgres"},
		{"missing username", func(in *CreateInput) { in.Username = nil }, "--username が必要です"},
		{"missing password", func(in *CreateInput) { in.Password = nil }, "--password が必要です"},
		{"port out of range", func(in *CreateInput) { in.Port = new(65536) }, "1 から 65535"},
		{"replication without replica password", func(in *CreateInput) { in.EnableReplication = new(true) }, "--replica-user-password が必要です"},
		{"replica password without replication", func(in *CreateInput) {
			in.ReplicaUserPassword = new("@" + writePasswordFile(t, "replica"))
		}, "--enable-replication とともに"},
		{"invalid weekday", func(in *CreateInput) {
			in.EnableBackup = new(true)
			in.BackupWeekdays = []string{"someday"}
		}, "someday"},
		{"backup v2 without weekday", func(in *CreateInput) {
			in.EnableBackupv2 = new(true)
			in.Backupv2Connect = new("objectstorage")
		}, "--backup-v2-weekday が必要です"},
		{"backup v2 without connect", func(in *CreateInput) {
			in.EnableBackupv2 = new(true)
			in.Backupv2Weekdays = []string{"mon"}
		}, "--backup-v2-connect が必要です"},
		{"encryption without kms key", func(in *CreateInput) { in.DiskEncryptionAlgorithm = new("aes256_xts") }, "両方指定"},
		{"kms key without algorithm", func(in *CreateInput) { in.DiskEncryptionKMSKey = new(int64(123)) }, "両方指定"},
		{"invalid encryption algorithm", func(in *CreateInput) {
			in.DiskEncryptionAlgorithm = new("AES256-XTS")
			in.DiskEncryptionKMSKey = new(int64(123))
		}, "aes256_xts で指定"},
		{"zone all is rejected", func(in *CreateInput) { in.Zone = "all" }, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := baseCreateInput(t)
			test.modify(&input)
			_, err := input.Request()
			require.Error(t, err)
			if test.want != "" {
				require.ErrorContains(t, err, test.want)
			}
		})
	}
}

func TestCreateInputRequestRequestInput(t *testing.T) {
	requestJSON := `{"Name":"db-json","PlanID":10,"SwitchID":112900500001,` +
		`"IPAddresses":["192.168.0.11"],"NetworkMaskLen":24,` +
		`"CommonSetting":{"DefaultUser":"dbuser","UserPassword":"json-password"}}`

	t.Run("accepts request file", func(t *testing.T) {
		path := writeRequestFile(t, requestJSON)
		request, err := CreateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest("@" + path)}.Request()
		require.NoError(t, err)
		require.Equal(t, "db-json", request.Name)
		require.Equal(t, "json-password", request.CommonSetting.UserPassword)
	})

	t.Run("accepts request from standard input", func(t *testing.T) {
		restore := replaceStdin(t, requestJSON)
		defer restore()
		request, err := CreateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest("-")}.Request()
		require.NoError(t, err)
		require.Equal(t, "db-json", request.Name)
	})

	t.Run("rejects inline json because it may contain secrets", func(t *testing.T) {
		_, err := CreateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest(requestJSON)}.Request()
		require.ErrorContains(t, err, "@path")
	})

	t.Run("request and flags are mutually exclusive", func(t *testing.T) {
		input := baseCreateInput(t)
		input.ProtectedRequestFlag = protectedRequest("@" + writeRequestFile(t, requestJSON))
		_, err := input.Request()
		require.ErrorContains(t, err, "--request と個別フラグは併用できません")
	})

	t.Run("request and explicit false flag are mutually exclusive", func(t *testing.T) {
		input := CreateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest("@" + writeRequestFile(t, requestJSON)), EnableWebUI: new(false)}
		_, err := input.Request()
		require.ErrorContains(t, err, "--request と個別フラグは併用できません")
	})

	t.Run("request and empty slice flag are mutually exclusive", func(t *testing.T) {
		input := CreateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest("@" + writeRequestFile(t, requestJSON)), Tags: []string{}}
		_, err := input.Request()
		require.ErrorContains(t, err, "--request と個別フラグは併用できません")
	})

	t.Run("no flags and no request", func(t *testing.T) {
		_, err := CreateInput{Zone: "is1b"}.Request()
		require.ErrorContains(t, err, "--request または個別フラグが必要です")
	})
}

func TestCreateInputRequestSecretInput(t *testing.T) {
	t.Run("rejects standard input for both passwords", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("-")
		input.EnableReplication = new(true)
		input.ReplicaUserPassword = new("-")
		_, err := input.buildRequest(strings.NewReader("stdin-password\n"))
		require.ErrorContains(t, err, "--replica-user-password: 標準入力は --password がすでに読み込んでいます")
		require.NotContains(t, err.Error(), "stdin-password")
	})

	t.Run("rejects inline password", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("inline-secret")
		_, err := input.buildRequest(strings.NewReader(""))
		require.ErrorContains(t, err, "--password には @path または - (標準入力) を指定してください")
		require.NotContains(t, err.Error(), "inline-secret")
	})

	t.Run("rejects missing password file", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("@/nonexistent/password.txt")
		_, err := input.buildRequest(strings.NewReader(""))
		require.ErrorContains(t, err, "--password: ファイルを読み込めません")
	})

	t.Run("rejects empty password file", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("@" + writePasswordFile(t, ""))
		_, err := input.buildRequest(strings.NewReader(""))
		require.ErrorContains(t, err, "--password が空です")
	})

	t.Run("trims trailing newline from password file", func(t *testing.T) {
		input := baseCreateInput(t)
		input.Password = new("@" + writePasswordFile(t, "secret"))
		request, err := input.buildRequest(strings.NewReader(""))
		require.NoError(t, err)
		require.Equal(t, "secret", request.CommonSetting.UserPassword)
	})

	t.Run("rejects missing replica password file", func(t *testing.T) {
		input := baseCreateInput(t)
		input.EnableReplication = new(true)
		input.ReplicaUserPassword = new("@/nonexistent/replica.txt")
		input.Password = new("-")
		_, err := input.buildRequest(strings.NewReader("secret\n"))
		require.ErrorContains(t, err, "--replica-user-password: ファイルを読み込めません")
	})
}

func TestCreateInputCallPassesZoneAndRequest(t *testing.T) {
	fake := &fakeDatabaseAPI{}
	request, err := baseCreateInput(t).Request()
	require.NoError(t, err)
	result, err := baseCreateInput(t).Call(context.Background(), fake, request)
	require.NoError(t, err)
	// ゾーンは api 層の操作の引数として渡される
	require.Equal(t, "is1b", fake.createZone)
	require.Equal(t, request, fake.createRequest)
	require.Equal(t, "db-01", result.(*iaas.Database).Name)
}

func TestSetMonitorDatabasePeriod(t *testing.T) {
	t.Run("未指定の場合は秒精度の既定期間を設定する", func(t *testing.T) {
		request := &MonitorDatabaseRequest{Zone: "is1b", ID: 123}
		require.NoError(t, SetMonitorDatabasePeriod(request))
		require.False(t, request.End.IsZero(), "End should be filled")
		require.False(t, request.Start.IsZero(), "Start should be filled")
	})

	t.Run("未指定時の既定値は直近 1 時間で秒精度に丸められる", func(t *testing.T) {
		request := &MonitorDatabaseRequest{Zone: "is1b", ID: 123}
		require.NoError(t, SetMonitorDatabasePeriod(request))
		require.Zero(t, request.End.Nanosecond(), "End should be truncated to seconds")
		require.Equal(t, -1*time.Hour, request.Start.Sub(request.End))
	})

	t.Run("End のみ指定時は Start を既定値で補完する", func(t *testing.T) {
		end := time.Now().Truncate(time.Second)
		request := &MonitorDatabaseRequest{Zone: "is1b", ID: 123, End: end}
		require.NoError(t, SetMonitorDatabasePeriod(request))
		require.Equal(t, end, request.End, "End should be kept")
		require.Equal(t, end.Add(-1*time.Hour), request.Start, "Start should be filled")
	})

	t.Run("Start のみ指定時は End を現在時刻で補完する", func(t *testing.T) {
		start := time.Now().Add(-1 * time.Hour).Truncate(time.Second)
		request := &MonitorDatabaseRequest{Zone: "is1b", ID: 123, Start: start}
		require.NoError(t, SetMonitorDatabasePeriod(request))
		require.Equal(t, start, request.Start, "Start should be kept")
		require.False(t, request.End.IsZero(), "End should be filled")
		require.Zero(t, request.End.Nanosecond(), "End should be truncated to seconds")
	})

	t.Run("両方指定時は指定値を変更しない", func(t *testing.T) {
		start := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
		end := time.Now().Add(-1 * time.Hour).Truncate(time.Second)
		request := &MonitorDatabaseRequest{Zone: "is1b", ID: 123, Start: start, End: end}
		require.NoError(t, SetMonitorDatabasePeriod(request))
		require.Equal(t, start, request.Start)
		require.Equal(t, end, request.End)
	})
}

func TestUpdateInputRequest(t *testing.T) {
	t.Run("accepts request file", func(t *testing.T) {
		path := writeRequestFile(t, `{"Name":"db-01-renamed","Description":"updated","CommonSetting":{"DefaultUser":"dbuser"}}`)
		request, err := UpdateInput{Zone: "is1b", ID: 123, ProtectedRequestFlag: protectedRequest("@" + path)}.Request()
		require.NoError(t, err)
		require.Equal(t, "db-01-renamed", request.Name)
		require.Equal(t, "updated", request.Description)
		require.Equal(t, "dbuser", request.CommonSetting.DefaultUser)
	})

	t.Run("omitted fields stay empty", func(t *testing.T) {
		path := writeRequestFile(t, `{"Description":"updated"}`)
		request, err := UpdateInput{Zone: "is1b", ID: 123, ProtectedRequestFlag: protectedRequest("@" + path)}.Request()
		require.NoError(t, err)
		require.Empty(t, request.Name)
		require.Nil(t, request.CommonSetting)
		require.Nil(t, request.BackupSetting)
	})

	t.Run("accepts request from standard input", func(t *testing.T) {
		restore := replaceStdin(t, `{"Description":"updated"}`)
		defer restore()
		request, err := UpdateInput{Zone: "is1b", ID: 123, ProtectedRequestFlag: protectedRequest("-")}.Request()
		require.NoError(t, err)
		require.Equal(t, "updated", request.Description)
	})

	t.Run("request is required", func(t *testing.T) {
		_, err := UpdateInput{Zone: "is1b", ID: 123}.Request()
		require.ErrorContains(t, err, "--request が必要です")
	})

	t.Run("id is required", func(t *testing.T) {
		path := writeRequestFile(t, `{"Description":"updated"}`)
		_, err := UpdateInput{Zone: "is1b", ProtectedRequestFlag: protectedRequest("@" + path)}.Request()
		require.ErrorContains(t, err, "--id が必要です")
	})

	t.Run("rejects inline json", func(t *testing.T) {
		_, err := UpdateInput{Zone: "is1b", ID: 123, ProtectedRequestFlag: protectedRequest(`{"Description":"updated"}`)}.Request()
		require.ErrorContains(t, err, "@path")
	})

	t.Run("rejects zone all", func(t *testing.T) {
		path := writeRequestFile(t, `{"Description":"updated"}`)
		_, err := UpdateInput{Zone: "all", ID: 123, ProtectedRequestFlag: protectedRequest("@" + path)}.Request()
		require.Error(t, err)
	})
}

func TestUpdateInputCallPassesZoneAndID(t *testing.T) {
	fake := &fakeDatabaseAPI{}
	input := UpdateInput{Zone: "is1b", ID: 123}
	_, err := input.Call(context.Background(), fake, &iaas.DatabaseUpdateRequest{Description: "updated"})
	require.NoError(t, err)
	require.Equal(t, "is1b", fake.updateZone)
	require.EqualValues(t, 123, fake.updateID)
	require.Equal(t, "updated", fake.updateRequest.Description)
}

// protectedRequest は --request の値を持つ入力の宣言を返します。
func protectedRequest(value string) core.ProtectedRequestFlag {
	return core.ProtectedRequestFlag{Request: &value}
}
