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

// Package conventions は、リポジトリの構成に関する規約を検査する。
// 文章で指示する代わりに、規約から外れた変更をテストの失敗として検出する。
package conventions

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sacloud/skr/internal/cli"
	"github.com/stretchr/testify/require"
)

// repoRoot は、このパッケージから見たリポジトリのルートである。
const repoRoot = "../.."

var (
	kebabCasePattern    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	snakeCaseGoPattern  = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*\.go$`)
	adrReferencePattern = regexp.MustCompile(`ADR ?[0-9]{4}|docs/adr`)
)

// manualExceptions は、高レベルコマンドのうち `docs/manual/<コマンド名>.md` 以外の
// マニュアルを持つもの、またはマニュアルを持たないものである。
// 値はマニュアルのファイル名で、空文字列はマニュアルが不要であることを表す。
var manualExceptions = map[string]string{
	"http":    "http-request.md",
	"version": "",
}

// TestFileNamesAvoidConfig は、ファイルとディレクトリの名前に `config` が
// 含まれないことを確認する。該当する名前は `c0nfig` と綴る。
func TestFileNamesAvoidConfig(t *testing.T) {
	var violations []string
	for _, path := range repositoryFiles(t) {
		if strings.Contains(strings.ToLower(path), "config") {
			violations = append(violations, path)
		}
	}
	require.Empty(t, violations, "名前に config を含むファイルがあります。c0nfig と綴ってください")
}

// TestServiceModulesAreIndependentOfCLI は、service/ 配下の独立モジュールが
// kong と skr 本体のパッケージに依存しないことを確認する。
func TestServiceModulesAreIndependentOfCLI(t *testing.T) {
	var violations []string
	for file, imports := range goImports(t, "service") {
		for _, path := range imports {
			if path == "github.com/alecthomas/kong" ||
				strings.HasPrefix(path, "github.com/sacloud/skr/internal") ||
				strings.HasPrefix(path, "github.com/sacloud/skr/cmd") {
				violations = append(violations, file+": "+path)
			}
		}
	}
	slices.Sort(violations)
	require.Empty(t, violations, "service/ 配下のモジュールは CLI に依存させません")
}

// TestServiceModulesDoNotReferenceADR は、service/ 配下のファイルが
// skr の ADR を参照しないことを確認する。
func TestServiceModulesDoNotReferenceADR(t *testing.T) {
	var violations []string
	for _, path := range repositoryFiles(t) {
		if !strings.HasPrefix(path, "service/") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(repoRoot, path)) // #nosec G304 -- 読み込むのはリポジトリ内のファイルです。
		require.NoError(t, err)
		if adrReferencePattern.Match(content) {
			violations = append(violations, path)
		}
	}
	require.Empty(t, violations, "service/ 配下のファイルでは skr の ADR を参照しません")
}

// TestDomainPackagesDoNotImportCLI は、internal/ 配下のパッケージが
// internal/cli に依存しないことを確認する。CLI の登録と接続は internal/cli が担当する。
func TestDomainPackagesDoNotImportCLI(t *testing.T) {
	var violations []string
	for file, imports := range goImports(t, "internal") {
		if strings.HasPrefix(file, "internal/cli/") {
			continue
		}
		if slices.Contains(imports, "github.com/sacloud/skr/internal/cli") {
			violations = append(violations, file)
		}
	}
	slices.Sort(violations)
	require.Empty(t, violations, "internal/cli に依存できるのは internal/cli 自身と cmd/、test/ だけです")
}

// TestKongIsImportedOnlyByCLILayer は、kong を import するのが internal/core と internal/cli だけで
// あることを確認する。kong は CLI のインターフェースなので、コマンドの package はテストを含めて
// 依存しない。入力の型は構造体タグでフラグを宣言し、テストは Request と Call を直接呼び出す。
func TestKongIsImportedOnlyByCLILayer(t *testing.T) {
	var violations []string
	checked := 0
	fset := token.NewFileSet()
	// 特定のディレクトリに限らず、リポジトリのすべての Go ファイルを対象にする
	for _, path := range repositoryFiles(t) {
		if !strings.HasSuffix(path, ".go") {
			continue
		}
		checked++
		if strings.HasPrefix(path, "internal/core/") || strings.HasPrefix(path, "internal/cli/") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(repoRoot, path), nil, parser.ImportsOnly)
		require.NoError(t, err)
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			require.NoError(t, err)
			if importPath == "github.com/alecthomas/kong" {
				violations = append(violations, path)
			}
		}
	}
	require.NotZero(t, checked)
	slices.Sort(violations)
	require.Empty(t, violations, "kong を import できるのは internal/core と internal/cli だけです。テストは Request と Call を直接呼び出してください")
}

// TestCommandsDoNotDefineRun は、コマンドごとの Run を手書きしていないことを確認する。
// コマンドは入力の型と共通の実行処理 core.Command で構成し、kong から呼ばれる Run を持つのは
// core.Command だけにする。入力の型は Request と Call を実装し、kong を使わずにテストできる。
func TestCommandsDoNotDefineRun(t *testing.T) {
	var violations []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if rel == "internal/core/command.go" {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || fn.Name.Name != "Run" {
					continue
				}
				// kong は引数のない Run も呼び出すため、引数に関係なく検出する
				violations = append(violations, rel)
			}
			return nil
		})
		require.NoError(t, err)
	}
	slices.Sort(violations)
	require.Empty(t, violations, "コマンドごとの Run は書かず、入力の型と core.Command で構成します")
}

// TestCommandsDoNotReadOSStdin は、internal/core 以外が os.Stdin を直接参照していないことを確認する。
// 標準入力は core.Stdin から読み込む。core.Stdin は、最後まで読み込んだあとの読み込みを
// エラーにするため、複数の項目に - (標準入力) を指定した誤りを検出できる。
// 子プロセスへ標準入力をそのまま引き継ぐ箇所だけを例外にする。
func TestCommandsDoNotReadOSStdin(t *testing.T) {
	allowed := map[string]bool{
		"internal/secretmanager/exec_other.go": true,
	}
	var violations []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/core/") || allowed[rel] {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Stdin" {
					return true
				}
				if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "os" {
					violations = append(violations, rel)
				}
				return true
			})
			return nil
		})
		require.NoError(t, err)
	}
	slices.Sort(violations)
	require.Empty(t, violations, "標準入力は os.Stdin ではなく core.Stdin から読み込みます")
}

// TestE2ELayout は、E2E の配置と命名を確認する。ディレクトリ名は kebab-case、
// Go ファイル名は snake_case にする。シナリオの後片付けは defer で行い、
// t.Cleanup は使わない。t.Cleanup はテスト終了後に t.Context() がキャンセルされた
// 状態で呼ばれるため、CLI 呼び出しを伴う後片付けを実行できない。
func TestE2ELayout(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repoRoot, "test", "e2e"))
	require.NoError(t, err)

	var violations []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join("test", "e2e", entry.Name())
		if !kebabCasePattern.MatchString(entry.Name()) {
			violations = append(violations, dir+": ディレクトリ名は kebab-case にします")
		}
		files, err := os.ReadDir(filepath.Join(repoRoot, dir))
		require.NoError(t, err)
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || !strings.HasSuffix(name, ".go") {
				continue
			}
			path := filepath.Join(dir, name)
			if !snakeCaseGoPattern.MatchString(name) {
				violations = append(violations, path+": ファイル名は snake_case にします")
			}
			if !strings.HasPrefix(name, "scenario_") {
				continue
			}
			content, err := os.ReadFile(filepath.Join(repoRoot, path)) // #nosec G304 -- 読み込むのはリポジトリ内のテストコードです。
			require.NoError(t, err)
			if strings.Contains(string(content), "t.Cleanup(") {
				violations = append(violations, path+": シナリオの後片付けは defer で行います")
			}
		}
	}
	require.Empty(t, violations)
}

// TestHighLevelCommandsHaveManual は、高レベルコマンド (`-api` で終わらない
// トップレベルのコマンド) にユーザーズマニュアルがあることを確認する。
// Dockerfile のビルド用イメージと mise.toml の Go は、go.mod の go ディレクティブと同じバージョンにします。
// イメージは GOTOOLCHAIN=local で動くため、go.mod より古いとコンテナイメージのビルドが失敗します。
func TestGoVersionsMatchGoMod(t *testing.T) {
	version := firstMatch(t, "go.mod", `(?m)^go (\S+)$`)
	require.Equal(t, version, firstMatch(t, "Dockerfile", `(?m)^FROM golang:(\S+) AS builder$`), "Dockerfile の golang イメージ")
	require.Equal(t, version, firstMatch(t, "mise.toml", `(?m)^go = "([^"]+)"$`), "mise.toml の go")
}

// firstMatch は、ファイルの内容から正規表現の最初のキャプチャを取り出します。
func firstMatch(t *testing.T, path, pattern string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repoRoot, path)) // #nosec G304 -- 読み込むのはリポジトリ内のファイルです。
	require.NoError(t, err)
	match := regexp.MustCompile(pattern).FindSubmatch(content)
	require.NotNil(t, match, "%s に %s が見つかりません", path, pattern)
	return string(match[1])
}

func TestHighLevelCommandsHaveManual(t *testing.T) {
	leaves, err := cli.LeafCommandPaths()
	require.NoError(t, err)

	var commands []string
	for _, leaf := range leaves {
		top, _, _ := strings.Cut(leaf, " ")
		if !strings.HasSuffix(top, "-api") && !slices.Contains(commands, top) {
			commands = append(commands, top)
		}
	}
	require.NotEmpty(t, commands)

	var missing []string
	for _, command := range commands {
		manual, ok := manualExceptions[command]
		if !ok {
			manual = strings.ReplaceAll(command, "config", "c0nfig") + ".md"
		}
		if manual == "" {
			continue
		}
		path := filepath.Join("docs", "manual", manual)
		if _, err := os.Stat(filepath.Join(repoRoot, path)); err != nil {
			missing = append(missing, command+": "+path)
		}
	}
	require.Empty(t, missing, "高レベルコマンドのユーザーズマニュアルがありません")

	for command := range manualExceptions {
		require.Contains(t, commands, command, "manualExceptions に実在しないコマンドがあります")
	}
}

// repositoryFiles は、Git が追跡しているファイルと、未追跡で無視対象でないファイルを、
// リポジトリのルートからの相対パスで返す。削除済みで未コミットのファイルは含めない。
func repositoryFiles(t *testing.T) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	require.NoError(t, err, "git ls-files を実行できません")

	var files []string
	for path := range strings.SplitSeq(strings.TrimRight(string(output), "\x00"), "\x00") {
		if _, err := os.Lstat(filepath.Join(repoRoot, path)); err == nil {
			files = append(files, path)
		}
	}
	require.NotEmpty(t, files)
	return files
}

// goImports は、dir 配下の Go ファイルごとに import するパッケージのパスを返す。
// キーはリポジトリのルートからの相対パスである。
func goImports(t *testing.T, dir string) map[string][]string {
	t.Helper()
	imports := make(map[string][]string)
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports[filepath.ToSlash(rel)] = append(imports[filepath.ToSlash(rel)], importPath)
		}
		return nil
	})
	require.NoError(t, err)
	require.NotEmpty(t, imports)
	return imports
}
