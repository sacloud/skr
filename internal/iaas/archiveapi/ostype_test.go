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

package archiveapi

import (
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas/ostype"
	"github.com/stretchr/testify/require"
)

func TestParseArchiveOSType(t *testing.T) {
	for _, name := range ostype.OSTypeShortNames {
		require.NotEqual(t, ostype.Custom, parseArchiveOSType(name), "parseArchiveOSType(%q)", name)
	}
	// 大文字と小文字を区別せず、対応する OS 種別へ変換します。
	require.Equal(t, ostype.Ubuntu2404, parseArchiveOSType("ubuntu2404"))
	require.Equal(t, ostype.Ubuntu2404, parseArchiveOSType("Ubuntu2404"))
	for _, input := range []string{"", "unknown", "custom"} {
		require.Less(t, parseArchiveOSType(input), ostype.Custom, "parseArchiveOSType(%q) should be the invalid sentinel", input)
	}
}

// TestFindInputRequestWithFlags は、--os-type の名前を OS 種別へ変換し、
// 不明な名前を API 呼び出し前に拒否することを確認します。
func TestFindInputRequestWithFlags(t *testing.T) {
	request, err := FindInput{
		Zone: new("is1b"), OSType: new("ubuntu2404"), Tags: new([]string{"custom"}), Count: new(5), From: new(2),
	}.Request()
	require.NoError(t, err)
	require.Equal(t, &FindRequest{Zone: "is1b", OSType: ostype.Ubuntu2404, Tags: []string{"custom"}, Count: 5, From: 2}, request)

	// --os-type を省略すると OS 種別では絞り込みません。
	request, err = FindInput{Zone: new("is1b"), Tags: new([]string{"cloud-init", "public"})}.Request()
	require.NoError(t, err)
	require.Equal(t, &FindRequest{Zone: "is1b", OSType: ostype.Custom, Tags: []string{"cloud-init", "public"}}, request)

	_, err = FindInput{Zone: new("is1b"), OSType: new("unknown")}.Request()
	require.ErrorContains(t, err, "OSType が不正です")
}
