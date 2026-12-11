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
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/require"
)

// commandModelGolden は CLI 全体のコマンドモデルを記録したファイルです。
const commandModelGolden = "internal/cli/testdata/command-model.txt"

// updateCommandModelEnv を設定してテストを実行すると、commandModelGolden を現在のモデルで書き換えます。
const updateCommandModelEnv = "SKR_UPDATE_COMMAND_MODEL"

// TestCommandModelGolden は、利用者から見えるコマンド、引数、フラグ、ヘルプの全体を
// 記録済みのファイルと照合します。内部構造のリファクタで利用者向けの定義が変わっていないことを
// 確認するためのテストです。コマンドやヘルプを意図して変更した場合は、失敗時のメッセージに
// 従ってファイルを更新し、差分をレビューしてください。
//
// このテストと記録ファイルは、feature/core-layer のリファクタ期間だけの足場です。
// feature/core-layer を main へマージする変更 (#355) で、テストと記録ファイルを削除します。
// ヘルプの文言だけが変わり、意味が変わっていない差分は、元の文言に合わせ直さず、記録を更新して進めます。
func TestCommandModelGolden(t *testing.T) {
	got := renderCommandModel(t)
	path := repositoryPath(commandModelGolden)
	if os.Getenv(updateCommandModelEnv) != "" {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644)) // #nosec G306 -- 秘密情報を含まないテストデータです。
		return
	}
	want, err := os.ReadFile(path) // #nosec G304 -- リポジトリ内の固定パスです。
	require.NoError(t, err)
	if string(want) == got {
		return
	}
	require.Fail(t, "コマンドモデルが記録と一致しません",
		"コマンド、引数、フラグ、ヘルプを意図して変更した場合は、次のコマンドで %s を更新し、差分を確認してください。\n\n"+
			"    %s=1 go test ./internal/cli/ -run TestCommandModelGolden\n\n"+
			"ヘルプの文言だけが変わり、意味が変わっていない場合も、元の文言に合わせ直さず記録を更新してください。\n"+
			"意図しない変更の場合は、利用者向けの定義が変わった原因を修正してください。\n最初の差分: %s",
		commandModelGolden, updateCommandModelEnv, firstLineDifference(string(want), got))
}

// renderCommandModel は kong のコマンドモデルを、1 行 1 項目のテキストに変換します。
// 端末幅に依存するヘルプの整形結果ではなく、モデルの定義そのものを記録します。
func renderCommandModel(t *testing.T) string {
	t.Helper()

	parser, err := kong.New(newCLI(), kong.Name("skr"), kong.Vars{"version": "test"})
	require.NoError(t, err)

	var b strings.Builder
	var walk func(node *kong.Node)
	walk = func(node *kong.Node) {
		if node.Hidden {
			fmt.Fprintf(&b, "command %q hidden\n", node.Path())
		} else {
			fmt.Fprintf(&b, "command %q\n", node.Path())
		}
		writeModelText(&b, "help", node.Help)
		writeModelText(&b, "detail", node.Detail)
		if len(node.Aliases) > 0 {
			fmt.Fprintf(&b, "  aliases %q\n", node.Aliases)
		}
		for _, positional := range node.Positional {
			fmt.Fprintf(&b, "  arg %s%s\n", positional.Name, modelValueAttributes(positional))
			writeModelText(&b, "  help", positional.Help)
		}
		for _, flag := range node.Flags {
			fmt.Fprintf(&b, "  flag --%s%s%s\n", flag.Name, modelFlagAttributes(flag), modelValueAttributes(flag.Value))
			writeModelText(&b, "  help", flag.Help)
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(parser.Model.Node)
	return b.String()
}

func writeModelText(b *strings.Builder, label, text string) {
	if text == "" {
		return
	}
	fmt.Fprintf(b, "  %s %q\n", label, text)
}

func modelFlagAttributes(flag *kong.Flag) string {
	var b strings.Builder
	if flag.Short != 0 {
		fmt.Fprintf(&b, " short=%c", flag.Short)
	}
	if len(flag.Aliases) > 0 {
		fmt.Fprintf(&b, " aliases=%q", flag.Aliases)
	}
	if flag.Hidden {
		b.WriteString(" hidden")
	}
	if flag.Negated {
		b.WriteString(" negatable")
	}
	if len(flag.Envs) > 0 {
		fmt.Fprintf(&b, " envs=%q", flag.Envs)
	}
	if flag.PlaceHolder != "" {
		fmt.Fprintf(&b, " placeholder=%q", flag.PlaceHolder)
	}
	if flag.Xor != nil {
		fmt.Fprintf(&b, " xor=%q", flag.Xor)
	}
	if flag.And != nil {
		fmt.Fprintf(&b, " and=%q", flag.And)
	}
	return b.String()
}

func modelValueAttributes(value *kong.Value) string {
	var b strings.Builder
	fmt.Fprintf(&b, " type=%s", value.Target.Type())
	if value.Required {
		b.WriteString(" required")
	}
	if value.HasDefault {
		fmt.Fprintf(&b, " default=%q", value.Default)
	}
	if value.Enum != "" {
		fmt.Fprintf(&b, " enum=%q", value.Enum)
	}
	if value.Tag != nil && value.Tag.Sep == -1 {
		b.WriteString(" sep=none")
	} else if value.Tag != nil && value.Tag.Sep != 0 && value.Tag.Sep != ',' {
		fmt.Fprintf(&b, " sep=%q", value.Tag.Sep)
	}
	return b.String()
}

// firstLineDifference は 2 つのテキストで最初に異なる行を、行番号付きで返します。
func firstLineDifference(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	for i := 0; i < len(wantLines) || i < len(gotLines); i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g {
			return fmt.Sprintf("%d 行目\n  記録: %s\n  現在: %s", i+1, w, g)
		}
	}
	return "差分なし"
}
