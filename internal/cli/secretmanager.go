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
	"github.com/sacloud/skr/internal/secretmanager"
	"github.com/sacloud/skr/internal/secretmanagerapi"
)

// initSecretManager は手書きの高レベル secretmanager コマンド群を配線します (ADR 0098)。
func (c *cli) initSecretManager() {
	c.SecretManager = secretmanager.NewCommands(
		apiRuntime(),
		func() (secretmanager.Unveiler, error) {
			return secretmanagerapi.NewSecretAPI(c.Trace)
		},
	)
}
