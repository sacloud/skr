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

package docsite

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/text"
)

func TestExpandCommandPaths(t *testing.T) {
	got := expandCommandPaths([]string{
		"config current",
		"eventbus-api trigger create",
		"iaas-api switch create",
		"iaas-api switch find",
	})
	require.Equal(t, []string{
		"config",
		"config current",
		"eventbus-api",
		"eventbus-api trigger",
		"eventbus-api trigger create",
		"iaas-api",
		"iaas-api switch",
		"iaas-api switch create",
		"iaas-api switch find",
	}, got)
}

func TestRenderCommandBodyIncludesExpandCollapseControls(t *testing.T) {
	got, err := renderCommandBody(commandPageData{
		Groups: []commandGroup{{
			Name: "config",
			Items: []commandHelp{
				{Path: "config", ID: "config", Help: "Configuration commands"},
				{Path: "config current", ID: "config-current", Help: "Print current profile"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("renderCommandBody() error = %v", err)
	}

	for _, want := range []string{
		`<button class="control-button" id="expand-all" type="button" aria-controls="command-groups">すべて展開</button>`,
		`<button class="control-button" id="collapse-all" type="button" aria-controls="command-groups">すべて折りたたむ</button>`,
		`const items = Array.from(document.querySelectorAll(".command-item"));`,
		`for (const item of items) item.open = open;`,
		`expandAll.addEventListener("click", () => setCommandsOpen(true));`,
		`collapseAll.addEventListener("click", () => setCommandsOpen(false));`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("renderCommandBody() = %q, want it to contain %q", got, want)
		}
	}
}

func TestManualWebPath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "README.md", want: "index.html"},
		{input: "tutorials/README.md", want: "tutorials/index.html"},
		{input: "tutorials/simplemq-api.md", want: "tutorials/simplemq-api.html"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := manualWebPath(tt.input); got != tt.want {
				t.Errorf("manualWebPath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRenderMarkdownRewritesLocalMarkdownLinks(t *testing.T) {
	source := []byte("[home](README.md) [tutorial](tutorials/switch.md#step-1) [external](https://example.com/docs.md)")
	got, err := renderMarkdown(source)
	if err != nil {
		t.Fatalf("renderMarkdown() error = %v", err)
	}
	for _, want := range []string{
		`href="index.html"`,
		`href="tutorials/switch.html#step-1"`,
		`href="https://example.com/docs.md"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("renderMarkdown() = %q, want it to contain %q", got, want)
		}
	}
}

func TestRenderMarkdownSuppressesUnsafeContent(t *testing.T) {
	source := []byte("<script>alert(1)</script>\n\n[x](javascript:alert%281%29)")
	got, err := renderMarkdown(source)
	if err != nil {
		t.Fatalf("renderMarkdown() error = %v", err)
	}
	for _, unsafe := range []string{"<script>", `href="javascript:`} {
		if strings.Contains(got, unsafe) {
			t.Errorf("renderMarkdown() = %q, want it to exclude %q", got, unsafe)
		}
	}
}

func TestRewriteMarkdownLinksRejectsInvalidURL(t *testing.T) {
	document := goldmark.DefaultParser().Parse(text.NewReader([]byte("[link](%zz.md)")))
	if err := rewriteMarkdownLinks(document); err == nil {
		t.Fatal("rewriteMarkdownLinks() error = nil, want error")
	}
}

func TestRelativeURL(t *testing.T) {
	tests := []struct {
		from string
		to   string
		want string
	}{
		{from: "index.html", to: "commands/index.html", want: "commands/index.html"},
		{from: "tutorials/iaas/switch.html", to: "index.html", want: "../../index.html"},
		{from: "commands/index.html", to: "commands/index.html", want: "index.html"},
	}
	for _, tt := range tests {
		t.Run(tt.from+"-"+tt.to, func(t *testing.T) {
			if got := relativeURL(tt.from, tt.to); got != tt.want {
				t.Errorf("relativeURL(%q, %q) = %q, want %q", tt.from, tt.to, got, tt.want)
			}
		})
	}
}
