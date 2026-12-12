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
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sacloud/skr/internal/core"
	"github.com/sacloud/skr/internal/iaas/zones"
)

// CreateInput はデータベースアプライアンスの作成の入力です。
// 作成リクエストにユーザー名とパスワード (API の Settings.DBConf.Common の既定ユーザー) という秘密情報が含まれるため、
// --request は JSON の直接指定を受け付けず、保護したファイルまたは標準入力からのみ読み込みます。
// パスワードの値も引数に直接指定できず、保護したファイルまたは標準入力から読み込みます。
type CreateInput struct {
	core.ProtectedRequestFlag `set:"request_help=API リクエスト JSON を @path.json または - (標準入力) で指定します。個別フラグと併用できません。パスワードを含むため、JSON を直接書く方法は使えません。API の作成リクエストのフィールド: Name、Description、Tags、IconID、PlanID、SwitchID、IPAddresses、NetworkMaskLen、DefaultRoute、SourceID、Conf (DatabaseName、DatabaseVersion、DatabaseRevision、DefaultUser、UserPassword)、CommonSetting (WebUI、ServicePort、SourceNetwork、DefaultUser、UserPassword、ReplicaUser、ReplicaPassword)、BackupSetting (Time、DayOfWeek、Connect、Rotate)、Backupv2Setting (Time、DayOfWeek、Connect、Rotate)、ReplicationSetting (Model、IPAddress、Port、User、Password、ApplianceID)、InterfaceSettings、MonitoringSuite (Enabled)、Disk (EncryptionAlgorithm、EncryptionKeyID)。RDBMS の種別は Conf.DatabaseName、既定ユーザーとパスワードは CommonSetting.DefaultUser と CommonSetting.UserPassword に指定します。作成先のゾーンは --zone で指定します。起動の完了は待ちません。"`

	Zone        string   `name:"zone" help:"必須: 作成先ゾーン名。例: --zone tk1v"`
	Name        *string  `name:"name" help:"必須: データベースアプライアンスの名前。"`
	Description *string  `name:"description" help:"任意: 説明 (最大512文字)。"`
	Tags        []string `name:"tags" sep:"," help:"任意: タグの配列。カンマ区切りで指定します。API の Tags フィールドに対応します。"`
	IconID      *int64   `name:"icon-id" help:"任意: アイコンの ID (数値)。"`
	PlanID      *int64   `name:"plan-id" help:"必須: データベースプランの ID (数値)。10: 10GB (1core-2gb)、30: 30GB (2core-4gb)、90: 90GB (4core-8gb)、240: 240GB (8core-16gb)、500: 500GB、1000: 1TB。例: --plan-id 10"`
	SwitchID    *int64   `name:"switch-id" help:"必須: 接続先スイッチの ID (数値)。スイッチ単体が対象で、ルータ＋スイッチでは利用できません。iaas-api switch list で確認できます。"`

	IPAddresses    []string `name:"ip-address" help:"必須: データベースアプライアンスに割り当てる IPv4 アドレス。1個または2個 (レプリケーション時) 指定します。例: --ip-address 192.168.0.11"`
	NetworkMaskLen *int     `name:"network-mask-len" help:"必須: ネットワークのサブネットマスク長。1 から 32 の整数。例: 24"`
	DefaultRoute   *string  `name:"default-route" help:"任意: デフォルトルート (IPv4 アドレス)。"`
	Port           *int     `name:"port" help:"任意: 接続用ポート番号。省略すると RDBMS の既定ポートを使います。1 から 65535 の整数。"`
	SourceNetwork  []string `name:"source-network" help:"任意: 接続を許可する送信元ネットワーク (CIDR 形式の IPv4)。例: --source-network 192.168.0.0/24"`

	DatabaseType    *string `name:"database-type" help:"必須: RDBMS の種別。mariadb または postgres。"`
	DatabaseVersion *string `name:"database-version" help:"任意: RDBMS のバージョン。省略時は提供中の既定バージョンになります。"`
	Username        *string `name:"username" help:"必須: 既定ユーザーのユーザー名。"`
	Password        *string `name:"password" help:"必須: 既定ユーザーのパスワード。@path でファイルから、- で標準入力から読み込みます。インライン値は指定できません。"`

	EnableReplication   *bool   `name:"enable-replication" help:"任意: レプリケーションを有効にします。有効時は --replica-user-password が必要で、--ip-address を2個指定します。"`
	ReplicaUserPassword *string `name:"replica-user-password" help:"レプリケーション有効時に必須: レプリケーションユーザーのパスワード。@path でファイルから、- で標準入力から読み込みます。インライン値は指定できません。"`
	EnableWebUI         *bool   `name:"enable-web-ui" help:"任意: Web UI (Admin UI) を有効にします。"`

	EnableBackup          *bool    `name:"enable-backup" help:"任意: バックアップを有効にします。有効時は --backup-weekday の指定を推奨します。"`
	BackupWeekdays        []string `name:"backup-weekday" sep:"," help:"任意: バックアップ取得日 (sun, mon, tue, wed, thu, fri, sat)。カンマ区切りで指定します。例: --backup-weekday mon,tue"`
	BackupStartTimeHour   *int     `name:"backup-start-time-hour" help:"任意: バックアップ開始時刻の時 (0-23)。分は 15 分単位です。"`
	BackupStartTimeMinute *int     `name:"backup-start-time-minute" help:"任意: バックアップ開始時刻の分 (0, 15, 30, 45)。"`

	EnableBackupv2          *bool    `name:"enable-backup-v2" help:"任意: Backup v2 を有効にします。有効時は --backup-v2-weekday と --backup-v2-connect が必要です。"`
	Backupv2Weekdays        []string `name:"backup-v2-weekday" sep:"," help:"Backup v2 有効時に必須: バックアップ取得日 (sun, mon, tue, wed, thu, fri, sat)。カンマ区切りで指定します。"`
	Backupv2StartTimeHour   *int     `name:"backup-v2-start-time-hour" help:"任意: Backup v2 開始時刻の時 (0-23)。"`
	Backupv2StartTimeMinute *int     `name:"backup-v2-start-time-minute" help:"任意: Backup v2 開始時刻の分 (0, 15, 30, 45)。"`
	Backupv2Connect         *string  `name:"backup-v2-connect" help:"Backup v2 有効時に必須: バックアップの接続方式。"`

	EnableMonitoringSuite   *bool   `name:"enable-monitoring-suite" help:"任意: モニタリングスイート連携を有効にします (有償オプション)。"`
	DiskEncryptionAlgorithm *string `name:"disk-encryption-algorithm" help:"任意: ディスク暗号化のアルゴリズム。aes256_xts。KMS 鍵とともに指定します。"`
	DiskEncryptionKMSKey    *int64  `name:"disk-encryption-kms-key" help:"任意: 暗号化に使う KMS 鍵の ID (数値)。--disk-encryption-algorithm とともに指定します。"`
}

// Request は、--request の JSON または個別フラグから作成リクエストを組み立てます。
// 個別フラグを使う場合は、必須項目と制約を検証し、秘密情報を保護したファイルまたは標準入力から読み込みます。
func (in CreateInput) Request() (*iaas.DatabaseCreateRequest, error) {
	if err := zones.ValidateSingleZone(in.Zone); err != nil {
		return nil, err
	}
	flagsSet := in.flagsSet()
	request := &iaas.DatabaseCreateRequest{}
	decoded, err := in.DecodeRequest(request, flagsSet)
	if err != nil {
		return nil, err
	}
	if decoded {
		return request, nil
	}
	if !flagsSet {
		return nil, fmt.Errorf("--request または個別フラグが必要です")
	}
	return in.buildRequest(os.Stdin)
}

// Call はデータベースアプライアンスを作成します。起動の完了は待ちません。
func (in CreateInput) Call(ctx context.Context, api API, request *iaas.DatabaseCreateRequest) (any, error) {
	return api.Create(ctx, in.Zone, request)
}

// flagsSet は個別フラグが1つでも明示的に指定されたかを返します。
// フラグはポインタ型で、Kong は明示的に指定されたときだけ値を設定するため、
// false・0・空文字列の明示も検出できます。スライス型は値型のまま、
// Kong が指定時に空スライスを設定する挙動に合わせて nil チェックで検出します
// (--tags= のような空の指定も検出対象です)。
func (in CreateInput) flagsSet() bool {
	return in.Name != nil ||
		in.Description != nil ||
		in.Tags != nil ||
		in.IconID != nil ||
		in.PlanID != nil ||
		in.SwitchID != nil ||
		in.IPAddresses != nil ||
		in.NetworkMaskLen != nil ||
		in.DefaultRoute != nil ||
		in.Port != nil ||
		in.SourceNetwork != nil ||
		in.DatabaseType != nil ||
		in.DatabaseVersion != nil ||
		in.Username != nil ||
		in.Password != nil ||
		in.EnableReplication != nil ||
		in.ReplicaUserPassword != nil ||
		in.EnableWebUI != nil ||
		in.EnableBackup != nil ||
		in.BackupWeekdays != nil ||
		in.BackupStartTimeHour != nil ||
		in.BackupStartTimeMinute != nil ||
		in.EnableBackupv2 != nil ||
		in.Backupv2Weekdays != nil ||
		in.Backupv2StartTimeHour != nil ||
		in.Backupv2StartTimeMinute != nil ||
		in.Backupv2Connect != nil ||
		in.EnableMonitoringSuite != nil ||
		in.DiskEncryptionAlgorithm != nil ||
		in.DiskEncryptionKMSKey != nil
}

// buildRequest は個別フラグから API の作成リクエストを組み立て、必須項目と制約を検証します。
// --password や --replica-user-password に - が指定された場合は stdin から読み込みます。
func (in CreateInput) buildRequest(stdin io.Reader) (*iaas.DatabaseCreateRequest, error) {
	if in.Name == nil {
		return nil, fmt.Errorf("--name が必要です")
	}
	if in.PlanID == nil {
		return nil, fmt.Errorf("--plan-id が必要です")
	}
	if in.SwitchID == nil {
		return nil, fmt.Errorf("--switch-id が必要です")
	}
	if len(in.IPAddresses) == 0 {
		return nil, fmt.Errorf("--ip-address が必要です")
	}
	if len(in.IPAddresses) > 2 {
		return nil, fmt.Errorf("--ip-address は2個まで指定できます")
	}
	for i, ip := range in.IPAddresses {
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.To4() == nil {
			return nil, fmt.Errorf("--ip-address の %d 個目は IPv4 アドレスで指定してください: %s", i+1, ip)
		}
	}
	if in.NetworkMaskLen == nil {
		return nil, fmt.Errorf("--network-mask-len が必要です")
	}
	if *in.NetworkMaskLen < 1 || *in.NetworkMaskLen > 32 {
		return nil, fmt.Errorf("--network-mask-len は 1 から 32 の範囲で指定してください")
	}
	if in.DatabaseType == nil {
		return nil, fmt.Errorf("--database-type が必要です")
	}
	if typ := types.RDBMSTypeFromString(*in.DatabaseType); typ != types.RDBMSTypesMariaDB && typ != types.RDBMSTypesPostgreSQL {
		return nil, fmt.Errorf("--database-type は mariadb または postgres で指定してください")
	}
	if in.Username == nil {
		return nil, fmt.Errorf("--username が必要です")
	}
	if in.Password == nil {
		return nil, fmt.Errorf("--password が必要です")
	}
	password, err := readSecret(*in.Password, stdin, "--password")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(password) == "" {
		return nil, fmt.Errorf("--password が空です")
	}
	if port := derefValue(in.Port); port < 0 || port > 65535 {
		return nil, fmt.Errorf("--port は 1 から 65535 の範囲で指定してください")
	}
	backupWeekdays, err := parseWeekdays(in.BackupWeekdays, "--backup-weekday")
	if err != nil {
		return nil, err
	}
	if hour := derefValue(in.BackupStartTimeHour); hour < 0 || hour > 23 {
		return nil, fmt.Errorf("--backup-start-time-hour は 0 から 23 の範囲で指定してください")
	}
	if minute := derefValue(in.BackupStartTimeMinute); minute != 0 && minute != 15 && minute != 30 && minute != 45 {
		return nil, fmt.Errorf("--backup-start-time-minute は 0, 15, 30, 45 のいずれかで指定してください")
	}
	replicaPassword := ""
	if derefValue(in.EnableReplication) {
		if in.ReplicaUserPassword == nil {
			return nil, fmt.Errorf("--enable-replication を指定した場合は --replica-user-password が必要です")
		}
		replicaPassword, err = readSecret(*in.ReplicaUserPassword, stdin, "--replica-user-password")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(replicaPassword) == "" {
			return nil, fmt.Errorf("--replica-user-password が空です")
		}
	} else if in.ReplicaUserPassword != nil {
		return nil, fmt.Errorf("--replica-user-password は --enable-replication とともに指定してください")
	}
	backupv2Weekdays, err := parseWeekdays(in.Backupv2Weekdays, "--backup-v2-weekday")
	if err != nil {
		return nil, err
	}
	if hour := derefValue(in.Backupv2StartTimeHour); hour < 0 || hour > 23 {
		return nil, fmt.Errorf("--backup-v2-start-time-hour は 0 から 23 の範囲で指定してください")
	}
	if minute := derefValue(in.Backupv2StartTimeMinute); minute != 0 && minute != 15 && minute != 30 && minute != 45 {
		return nil, fmt.Errorf("--backup-v2-start-time-minute は 0, 15, 30, 45 のいずれかで指定してください")
	}
	if derefValue(in.EnableBackupv2) {
		if len(backupv2Weekdays) == 0 {
			return nil, fmt.Errorf("--enable-backup-v2 を指定した場合は --backup-v2-weekday が必要です")
		}
		if in.Backupv2Connect == nil {
			return nil, fmt.Errorf("--enable-backup-v2 を指定した場合は --backup-v2-connect が必要です")
		}
	}
	// ディスク暗号化はアルゴリズムと KMS 鍵の両方が必要です
	if (in.DiskEncryptionAlgorithm != nil) != (in.DiskEncryptionKMSKey != nil) {
		return nil, fmt.Errorf("--disk-encryption-algorithm と --disk-encryption-kms-key は両方指定してください")
	}
	// API のディスク暗号化アルゴリズムは aes256_xts です。対応する値だけを受け付けます
	var encryptionAlgorithm types.EDiskEncryptionAlgorithm
	if in.DiskEncryptionAlgorithm != nil {
		algorithm, ok := types.DiskEncryptionAlgorithmMap[*in.DiskEncryptionAlgorithm]
		if !ok || algorithm != types.DiskEncryptionAlgorithms.AES256XTS {
			return nil, fmt.Errorf("--disk-encryption-algorithm は aes256_xts で指定してください")
		}
		encryptionAlgorithm = algorithm
	}

	// 以下は API のリクエストフィールドへの対応です。RDBMS の種別は Conf.DatabaseName、
	// ユーザー名とパスワードは CommonSetting の既定ユーザー (DefaultUser/UserPassword) に対応します。
	commonSetting := &iaas.DatabaseSettingCommon{
		WebUI:         types.ToWebUI(derefValue(in.EnableWebUI)),
		ServicePort:   derefValue(in.Port),
		SourceNetwork: in.SourceNetwork,
		DefaultUser:   *in.Username,
		UserPassword:  password,
	}
	if derefValue(in.EnableReplication) {
		commonSetting.ReplicaUser = "replica"
		commonSetting.ReplicaPassword = replicaPassword
	}
	request := &iaas.DatabaseCreateRequest{
		Name:           *in.Name,
		Description:    derefValue(in.Description),
		Tags:           types.Tags(in.Tags),
		IconID:         types.ID(derefValue(in.IconID)),
		PlanID:         types.ID(*in.PlanID),
		SwitchID:       types.ID(*in.SwitchID),
		IPAddresses:    in.IPAddresses,
		NetworkMaskLen: *in.NetworkMaskLen,
		DefaultRoute:   derefValue(in.DefaultRoute),
		Conf: &iaas.DatabaseRemarkDBConfCommon{
			DatabaseName:    types.RDBMSTypeFromString(*in.DatabaseType).String(),
			DatabaseVersion: derefValue(in.DatabaseVersion),
		},
		CommonSetting:   commonSetting,
		MonitoringSuite: &iaas.MonitoringSuite{Enabled: derefValue(in.EnableMonitoringSuite)},
	}
	if derefValue(in.EnableBackup) {
		request.BackupSetting = &iaas.DatabaseSettingBackup{
			Time:      fmt.Sprintf("%02d:%02d", derefValue(in.BackupStartTimeHour), derefValue(in.BackupStartTimeMinute)),
			DayOfWeek: backupWeekdays,
			Rotate:    8,
		}
	}
	if derefValue(in.EnableBackupv2) {
		request.Backupv2Setting = &iaas.DatabaseSettingBackupv2{
			Time:      fmt.Sprintf("%02d:%02d", derefValue(in.Backupv2StartTimeHour), derefValue(in.Backupv2StartTimeMinute)),
			DayOfWeek: backupv2Weekdays,
			Connect:   *in.Backupv2Connect,
			Rotate:    8,
		}
	}
	if derefValue(in.EnableReplication) {
		request.ReplicationSetting = &iaas.DatabaseReplicationSetting{
			Model: types.DatabaseReplicationModels.MasterSlave,
		}
	}
	if in.DiskEncryptionAlgorithm != nil && in.DiskEncryptionKMSKey != nil {
		request.Disk = &iaas.DatabaseDisk{
			EncryptionAlgorithm: encryptionAlgorithm,
			EncryptionKeyID:     types.ID(*in.DiskEncryptionKMSKey),
		}
	}
	return request, nil
}

// validWeekdays はバックアップ取得日として有効な曜日です。
// types.DayOfTheWeekFromString は不正な値を月曜に置き換えるため、
// CLI では明示的に検証してから変換します。
var validWeekdays = map[string]bool{
	"sun": true, "mon": true, "tue": true, "wed": true,
	"thu": true, "fri": true, "sat": true,
}

// parseWeekdays は曜日の指定を検証して API の値に変換します。
func parseWeekdays(input []string, flag string) ([]types.EDayOfTheWeek, error) {
	if len(input) == 0 {
		return nil, nil
	}
	days := make([]types.EDayOfTheWeek, 0, len(input))
	for i, day := range input {
		if !validWeekdays[day] {
			return nil, fmt.Errorf("%s の %d 個目は sun, mon, tue, wed, thu, fri, sat のいずれかで指定してください: %s", flag, i+1, day)
		}
		days = append(days, types.DayOfTheWeekFromString(day))
	}
	return days, nil
}
