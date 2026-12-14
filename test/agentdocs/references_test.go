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

// Package agentdocs は、エージェント向けの指示 (AGENTS.md と Skill) が
// リポジトリの現状を指していることを検査する。
package agentdocs

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// repoRoot は、このパッケージから見たリポジトリのルートである。
const repoRoot = "../.."

var (
	fencePattern      = regexp.MustCompile("(?s)```.*?```")
	linkPattern       = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	codeSpanPattern   = regexp.MustCompile("`([^`\n]+)`")
	makeTargetPattern = regexp.MustCompile(`\bmake ([a-z][a-z0-9-]*)`)
	makeRulePattern   = regexp.MustCompile(`(?m)^([A-Za-z0-9_.-]+):`)
	adrNumberPattern  = regexp.MustCompile(`ADR \d{4}`)
)

// adrTemplate は、ADR を作成する手順として参照してよい唯一の docs/adr/ 配下のファイルである。
const adrTemplate = "docs/adr/template.md"

// TestAgentDocReferencesExist は、AGENTS.md と Skill に書かれた参照先が
// 実在することを確認する。ファイルや make のターゲットを削除・改名したのに
// 指示だけが残る、という古い規約をここで検出する。
func TestAgentDocReferencesExist(t *testing.T) {
	docs := agentDocs(t)
	targets := makeTargets(t)

	var missing []string
	for _, doc := range docs {
		content, err := os.ReadFile(filepath.Join(repoRoot, doc)) // #nosec G304 -- 読み込むのはリポジトリ内の固定の文書です。
		require.NoError(t, err)
		text := string(content)

		for _, link := range relativeLinks(text) {
			if !exists(filepath.Join(repoRoot, filepath.Dir(doc), link)) {
				missing = append(missing, doc+": リンク先がありません: "+link)
			}
		}
		for _, path := range repoPaths(text) {
			if !exists(filepath.Join(repoRoot, path)) {
				missing = append(missing, doc+": パスがありません: "+path)
			}
		}
		for _, target := range referencedMakeTargets(text) {
			if !slices.Contains(targets, target) {
				missing = append(missing, doc+": make のターゲットがありません: "+target)
			}
		}
	}
	require.Empty(t, missing, "指示が実在しないものを参照しています。指示を更新または削除してください")
}

// TestAgentDocsDoNotReferenceADRs は、AGENTS.md と Skill が個別の ADR を参照していないことを
// 確認する。規約は ADR を読まなくても従える内容で書く。参照があると、作業のたびに ADR を
// 読みに行くことになるため、根拠は規約の本文に書き、経緯だけを ADR に残す。
func TestAgentDocsDoNotReferenceADRs(t *testing.T) {
	var found []string
	for _, doc := range agentDocs(t) {
		content, err := os.ReadFile(filepath.Join(repoRoot, doc)) // #nosec G304 -- 読み込むのはリポジトリ内の固定の文書です。
		require.NoError(t, err)
		found = append(found, adrReferences(doc, string(content))...)
	}
	require.Empty(t, found, "AGENTS.md と Skill では個別の ADR を参照しません。必要な内容を規約の本文に書き、参照を削除してください")
}

func TestADRReferences(t *testing.T) {
	text := strings.Join([]string{
		"判断は `docs/adr/` に記録し、[テンプレート](docs/adr/template.md) を使います。",
		"詳細は [ADR 0001](docs/adr/0001-example.md) を参照してください。",
		"この規約は ADR 0002 に従います。",
		"入力は `docs/adr/0007-api-request-input.md` に従います。テンプレートは `docs/adr/template.md` です。",
	}, "\n")
	require.Equal(t, []string{
		"AGENTS.md: ADR へのリンクがあります: docs/adr/0001-example.md",
		"AGENTS.md: ADR のパスがあります: docs/adr/0007-api-request-input.md",
		"AGENTS.md: ADR の番号があります: ADR 0001",
		"AGENTS.md: ADR の番号があります: ADR 0002",
	}, adrReferences("AGENTS.md", text))
}

func TestRelativeLinks(t *testing.T) {
	text := "[ADR](docs/adr/0001.md#context) と [外部](https://example.com/a) と [節](#section) と [メール](mailto:a@example.com)"
	require.Equal(t, []string{"docs/adr/0001.md"}, relativeLinks(text))
}

func TestRepoPaths(t *testing.T) {
	text := strings.Join([]string{
		"`internal/cli/c0nfig.go` と `test/e2e/` は検査します。",
		"`internal/iaas/<resource>api/` と `tools/*` はプレースホルダーなので検査しません。",
		"`github.com/sacloud/sakumock/<service>` と `e2e-output/` はリポジトリのパスではありません。",
		"`make test` と `--request @request.json` も対象外です。",
		"```console",
		"cat internal/cli/missing.go",
		"```",
	}, "\n")
	require.Equal(t, []string{"internal/cli/c0nfig.go", "test/e2e/"}, repoPaths(text))
}

func TestReferencedMakeTargets(t *testing.T) {
	text := "`make test` と `make lint-go` を実行します。\n```console\nmake generate-api API_CONFIG=a.json\nmake test\n```\n`make` だけの記述は対象外です。"
	require.Equal(t, []string{"generate-api", "lint-go", "test"}, referencedMakeTargets(text))
}

// agentDocs は、検査する文書のパスをリポジトリのルートからの相対パスで返す。
func agentDocs(t *testing.T) []string {
	t.Helper()
	skills, err := filepath.Glob(filepath.Join(repoRoot, ".agents", "skills", "*", "SKILL.md"))
	require.NoError(t, err)
	require.NotEmpty(t, skills)

	docs := []string{"AGENTS.md"}
	for _, skill := range skills {
		rel, err := filepath.Rel(repoRoot, skill)
		require.NoError(t, err)
		docs = append(docs, rel)
	}
	return docs
}

// makeTargets は、Makefile と、そこから取り込む *.mk に定義されたターゲットを返す。
func makeTargets(t *testing.T) []string {
	t.Helper()
	files := []string{filepath.Join(repoRoot, "Makefile")}
	included, err := filepath.Glob(filepath.Join(repoRoot, "includes", "*", "*.mk"))
	require.NoError(t, err)
	files = append(files, included...)

	var targets []string
	for _, file := range files {
		content, err := os.ReadFile(file) // #nosec G304 -- 読み込むのはリポジトリ内の Makefile です。
		require.NoError(t, err)
		for _, match := range makeRulePattern.FindAllStringSubmatch(string(content), -1) {
			targets = append(targets, match[1])
		}
	}
	require.NotEmpty(t, targets)
	return targets
}

// relativeLinks は、Markdown のリンクのうちリポジトリ内のファイルを指すものを、
// アンカーを除いて返す。
func relativeLinks(text string) []string {
	var links []string
	for _, match := range linkPattern.FindAllStringSubmatch(text, -1) {
		link, _, _ := strings.Cut(match[1], "#")
		if link == "" || strings.Contains(link, ":") {
			continue
		}
		links = append(links, link)
	}
	return uniqueSorted(links)
}

// repoPaths は、本文のコードスパンのうちリポジトリ内のパスとして読めるものを返す。
// プレースホルダーや glob を含むもの、先頭の要素がリポジトリの直下にないものは、
// パスかどうかを判定できないため対象にしない。コードブロックの中も対象にしない。
func repoPaths(text string) []string {
	var paths []string
	for _, match := range codeSpanPattern.FindAllStringSubmatch(fencePattern.ReplaceAllString(text, ""), -1) {
		span := match[1]
		if !strings.Contains(span, "/") || strings.ContainsAny(span, " <>*$={}()@:") || strings.Contains(span, "...") {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimPrefix(span, "./"), "/")
		if first == "" || !tracked(first) {
			continue
		}
		paths = append(paths, span)
	}
	return uniqueSorted(paths)
}

// referencedMakeTargets は、本文とコードブロックに書かれた make のターゲットを返す。
func referencedMakeTargets(text string) []string {
	var targets []string
	for _, match := range makeTargetPattern.FindAllStringSubmatch(text, -1) {
		targets = append(targets, match[1])
	}
	return uniqueSorted(targets)
}

// tracked は、リポジトリの直下にある Git 管理対象のディレクトリ名かを返す。
// e2e-output のような実行時に作られるディレクトリを、パスの検査から外すために使う。
// ディレクトリごと削除された場合も参照を検出できるよう、実在の確認ではなく固定の一覧にしている。
func tracked(name string) bool {
	return slices.Contains([]string{".agents", ".github", "api", "cmd", "docs", "includes", "internal", "service", "test"}, name)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func uniqueSorted(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

// adrReferences は、文書 doc の本文 text に含まれる個別の ADR への参照を返す。
// ADR を作成する手順が使うテンプレートへのリンクは対象外とする。
func adrReferences(doc, text string) []string {
	var found []string
	for _, link := range relativeLinks(text) {
		target := filepath.ToSlash(filepath.Join(filepath.Dir(doc), link))
		if strings.HasPrefix(target, "docs/adr/") && target != adrTemplate {
			found = append(found, doc+": ADR へのリンクがあります: "+target)
		}
	}
	// コードスパンで書かれた個別の ADR のパスも対象とする。ディレクトリ (docs/adr/) は対象外
	for _, path := range repoPaths(text) {
		target := strings.TrimPrefix(path, "./")
		if strings.HasPrefix(target, "docs/adr/") && target != "docs/adr/" && target != adrTemplate {
			found = append(found, doc+": ADR のパスがあります: "+target)
		}
	}
	for _, number := range adrNumberPattern.FindAllString(text, -1) {
		found = append(found, doc+": ADR の番号があります: "+number)
	}
	return found
}
