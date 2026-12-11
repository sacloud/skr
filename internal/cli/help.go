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
	"slices"
	"strings"

	"github.com/alecthomas/kong"
)

// ヘルプは、表示中のコマンドの 1 つ下の階層だけを一覧にします。
// 一覧の各行にはヘルプの最初の 1 文だけを出し、残りはそのコマンド自身のヘルプで表示します。
// 最上位の一覧は、コマンド名の規約から決まるグループに分けて表示します。

// 最上位のコマンドのグループです。表示順に並べます。
var (
	helpGroupBasic    = &kong.Group{Key: "basic", Title: "基本:"}
	helpGroupService  = &kong.Group{Key: "service", Title: "サービス:"}
	helpGroupLowLevel = &kong.Group{Key: "low-level", Title: "低レベル API (API を直接呼び出します):"}
	helpGroupOrder    = []*kong.Group{helpGroupBasic, helpGroupService, helpGroupLowLevel}
)

// lowLevelSuffix は、API を直接呼び出す低レベルコマンドの名前の接尾辞です。
const lowLevelSuffix = "-api"

// helpGroupFor は、最上位のコマンド名からグループを決めます。
// 新しいサービスのコマンドは名前の規約だけで分類され、ここへの登録は不要です。
func helpGroupFor(name string) *kong.Group {
	switch {
	case name == "config" || name == "version":
		return helpGroupBasic
	case name == "http" || strings.HasSuffix(name, lowLevelSuffix):
		return helpGroupLowLevel
	default:
		return helpGroupService
	}
}

// helpOptions は、kong のヘルプ表示の設定を返します。
func helpOptions() kong.Option {
	return kong.ConfigureHelp(kong.HelpOptions{
		Compact:             true,
		NoExpandSubcommands: true,
	})
}

// helpPrinter は、最上位のヘルプでだけコマンドをグループに分けて表示します。
// グループは子孫へ引き継がれるため、最上位以外の表示では外します。
func helpPrinter() kong.Option {
	return kong.Help(func(options kong.HelpOptions, ctx *kong.Context) error {
		root := ctx.Selected() == nil
		for _, child := range ctx.Model.Children {
			child.Group = nil
			if root {
				child.Group = helpGroupFor(child.Name)
			}
		}
		return kong.DefaultHelpPrinter(options, ctx)
	})
}

// prepareHelp は、コマンドモデルをヘルプ表示向けに整えます。
// 最上位のコマンドをグループ順・名前順に並べ、各コマンドのヘルプを要約と詳細に分けます。
func prepareHelp(model *kong.Application) {
	slices.SortStableFunc(model.Children, func(a, b *kong.Node) int {
		if rank := helpGroupRank(a.Name) - helpGroupRank(b.Name); rank != 0 {
			return rank
		}
		return strings.Compare(a.Name, b.Name)
	})
	splitCommandHelp(model.Node)
}

func helpGroupRank(name string) int {
	return slices.Index(helpGroupOrder, helpGroupFor(name))
}

// splitCommandHelp は、コマンドのヘルプを最初の 1 文 (要約) と残り (詳細) に分けます。
// 要約は一覧に表示され、詳細はそのコマンド自身のヘルプで要約に続けて表示されます。
func splitCommandHelp(node *kong.Node) {
	for _, child := range node.Children {
		summary, detail := splitFirstSentence(child.Help)
		child.Help = summary
		if detail != "" {
			if child.Detail != "" {
				detail += "\n\n" + child.Detail
			}
			child.Detail = detail
		}
		splitCommandHelp(child)
	}
}

// splitFirstSentence は、文章を最初の句点までと残りに分けます。
// 句点がない場合と、句点が末尾だけにある場合は分けません。
func splitFirstSentence(text string) (summary, detail string) {
	const period = "。"
	index := strings.Index(text, period)
	if index < 0 {
		return text, ""
	}
	end := index + len(period)
	return text[:end], strings.TrimSpace(text[end:])
}
