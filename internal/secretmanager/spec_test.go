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

package secretmanager

import (
	"testing"

	"github.com/stretchr/testify/require"
)

//go:fix inline
func TestParseSecretSpec(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want SecretSpec
	}{
		{name: "name only", text: "name=db-password", want: SecretSpec{Name: "db-password"}},
		{name: "version", text: "name=db,version=3", want: SecretSpec{Name: "db", Version: new(3)}},
		{name: "json and prefix", text: "name=db,json=true,prefix=DB_", want: SecretSpec{Name: "db", JSON: true, Prefix: "DB_"}},
		{name: "json false", text: "name=db,json=false", want: SecretSpec{Name: "db"}},
		{name: "all keys in any order", text: "prefix=APP_,json=true,version=1,name=cfg", want: SecretSpec{Name: "cfg", Version: new(1), JSON: true, Prefix: "APP_"}},
		{name: "equal sign in name", text: "name=a=b", want: SecretSpec{Name: "a=b"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseSecretSpec(test.text)
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func TestParseSecretSpecErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want string
	}{
		{name: "missing name", text: "version=1", want: "必須キーがありません: name"},
		{name: "bare name", text: "db-password", want: "key=value"},
		{name: "empty", text: "", want: "key=value"},
		{name: "unknown key", text: "name=db,env=DB", want: "未対応のキーです"},
		{name: "duplicate key", text: "name=db,name=db2", want: "重複"},
		{name: "version not a number", text: "name=db,version=latest", want: "version は 1 以上の整数"},
		{name: "version zero", text: "name=db,version=0", want: "version は 1 以上の整数"},
		{name: "version negative", text: "name=db,version=-1", want: "version は 1 以上の整数"},
		{name: "json invalid", text: "name=db,json=yes", want: "json は true または false"},
		{name: "colon syntax is not supported", text: "db:1:json", want: "key=value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseSecretSpec(test.text)
			require.ErrorContains(t, err, test.want)
			require.ErrorContains(t, err, "--secret")
		})
	}
}

func TestParseSecretSpecErrorHidesInput(t *testing.T) {
	_, err := ParseSecretSpec("name=db,token=do-not-print")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "do-not-print")
}

func TestParseSecretSpecs(t *testing.T) {
	specs, err := ParseSecretSpecs([]string{"name=b", "name=a,version=2"})
	require.NoError(t, err)
	require.Equal(t, []SecretSpec{{Name: "b"}, {Name: "a", Version: new(2)}}, specs)

	_, err = ParseSecretSpecs(nil)
	require.ErrorContains(t, err, "--secret を 1 つ以上")

	_, err = ParseSecretSpecs([]string{"name=a", "oops"})
	require.Error(t, err)
}
