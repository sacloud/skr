# skr の開発用 Makefile です。
#
# test、fmt、lint、build などの基本ターゲットは、sacloud プロダクト共通の Makefile
# (https://github.com/sacloud/makefile、Apache License 2.0、
# Copyright 2022-2025 The sacloud/makefile Authors) を取り込んで skr 向けに変更したものです。

AUTHOR         := The sacloud/skr Authors
COPYRIGHT_YEAR := 2022-2026

GO  ?= go
BIN := skr
GO_ENTRY_FILE := ./cmd/skr
GO_FILES      := $(shell find . -name '*.go')
BUILD_LDFLAGS ?=
TESTARGS      ?=
DOCS_OUTPUT   ?= _site

# service/ 配下の独立モジュールです。ルートの go.mod から replace で参照します (ADR 0077)。
SUBMODULES := service/apprun-dedicated-service-go service/eventbus-service-go

TEXTLINT_ACTION_VERSION := v0.1.0

# 開発ツール (golangci-lint、govulncheck など) とそのバージョンは mise.toml で管理します (ADR 0099)。
# mise が使える環境では、mise で導入したツールを PATH の先頭に追加します。シェルで mise を
# 有効化していなくても、各ターゲットは mise.toml のツールを使います。PATH はレシピの実行時に
# 評価するため、同じ make の実行内で tools が導入したツールも後続のターゲットから使えます。
# mise がない環境では PATH を変更せず、PATH にあるツールをそのまま使います。
MISE := $(shell command -v mise 2>/dev/null)
ifneq ($(MISE),)
ORIGINAL_PATH := $(PATH)
export PATH = $(addsuffix :,$(shell PATH="$(ORIGINAL_PATH)" mise bin-paths 2>/dev/null | paste -sd: -))$(ORIGINAL_PATH)
endif

# 引数なしの make はビルドだけを行います。ソースの書き換え、外部ツールの実行、
# ネットワークや Docker への依存は、明示的に指定するターゲットに分けています。
.DEFAULT_GOAL := all

.PHONY: all
all: build

# 検査をまとめて実行します。lint-go は golangci-lint の --fix で修正可能な指摘を書き換えます。
.PHONY: check
check: go-licenses-check lint vulncheck test

# ソースを整形し、ライセンスヘッダーと import を整えます。ファイルを書き換えます。
.PHONY: format
format: fmt set-license goimports

.PHONY: tools
tools:
	@command -v mise >/dev/null 2>&1 || { echo "mise が見つかりません。開発ツールは mise.toml で管理しています。https://mise.jdx.dev/ から mise を導入するか、mise.toml に記載したツールを PATH に用意してください。" >&2; exit 1; }
	mise install

.PHONY: build
build: $(BIN)

$(BIN): $(GO_FILES) go.mod go.sum
	@echo "running 'go build'..."
	@GOOS=$${OS:-"`$(GO) env GOOS`"} GOARCH=$${ARCH:-"`$(GO) env GOARCH`"} CGO_ENABLED=0 $(GO) build -ldflags=$(BUILD_LDFLAGS) -o $(BIN) $(GO_ENTRY_FILE)

.PHONY: install
install:
	@echo "running 'go install'..."
	$(GO) install $(GO_ENTRY_FILE)

.PHONY: clean
clean:
	@echo "cleaning..."
	rm -f $(BIN)

.PHONY: test
test:
	@echo "running 'go test'..."
	$(GO) test ./... $(TESTARGS) -v -timeout=120m -parallel=8 -race
	@for submodule in $(SUBMODULES); do \
		echo "running 'go test' for $$submodule..."; \
		(cd $$submodule && $(GO) test ./... $(TESTARGS) -v -timeout=120m -parallel=8 -race) || exit 1; \
	done

.PHONY: fmt
fmt:
	@echo "running gofmt..."
	@find . -name '*.go' | grep -v vendor | xargs gofmt -s -w

.PHONY: goimports
goimports: fmt
	@echo "running gosimports..."
	@gosimports -l -w .

.PHONY: set-license
set-license:
	@addlicense -c "$(AUTHOR)" -y "$(COPYRIGHT_YEAR)" $$(find . -name "*.go" -print | grep -v "/vendor/" | grep -v "_generated\.go$$")

.PHONY: go-licenses-check
go-licenses-check:
	@echo "running go-licenses..."
	@go-licenses check ./...

.PHONY: lint
lint: lint-go lint-text lint-action

.PHONY: lint-go
lint-go:
	@echo "running golanci-lint..."
	@golangci-lint run --fix ./...
	@for submodule in $(SUBMODULES); do \
		echo "running golangci-lint for $$submodule..."; \
		(cd $$submodule && golangci-lint run --fix ./...) || exit 1; \
	done

.PHONY: lint-text
lint-text: lint-adr
	@echo "running textlint..."
	@docker run -t --rm -v $$PWD:/work -w /work ghcr.io/sacloud/textlint-action:$(TEXTLINT_ACTION_VERSION) .

.PHONY: lint-action
lint-action:
	@echo "running rhysd/actionlint..."
	@actionlint

.PHONY: vulncheck
vulncheck:
	@echo "running govulncheck..."
	@govulncheck ./...
	@for submodule in $(SUBMODULES); do \
		echo "running govulncheck for $$submodule..."; \
		(cd $$submodule && govulncheck ./...) || exit 1; \
	done

.PHONY: lint-adr
lint-adr:
	@awk 'FNR == 1 { \
		file = FILENAME; \
		sub(/^.*\//, "", file); \
		number = substr(file, 1, 4); \
		files[number] = files[number] " " file; \
		counts[number]++; \
	} END { \
		for (number in counts) { \
			if (counts[number] > 1) { \
				printf "duplicate ADR number %s:%s\n", number, files[number] > "/dev/stderr"; \
				failed = 1; \
			} \
		} \
		exit failed; \
	}' docs/adr/[0-9][0-9][0-9][0-9]-*.md


.PHONY: e2e-coverage
e2e-coverage:
	@echo "reporting E2E command coverage..."
	@$(GO) test ./test/e2e/command-coverage/ -v -run 'TestBaselineCoversAllLeafCommands|TestReportEvidenceCoverage'

.PHONY: generate-api
generate-api:
	@test -n "$(API_CONFIG)" || (echo "API_CONFIG is required" >&2; exit 2)
	@test -n "$(API_OUTPUT)" || (echo "API_OUTPUT is required" >&2; exit 2)
	$(GO) run ./cmd/apigen-api -config "$(API_CONFIG)" -out "$(API_OUTPUT)"

.PHONY: generate-iaas-api
generate-iaas-api:
	@test -n "$(API_CONFIG)" || (echo "API_CONFIG is required" >&2; exit 2)
	@test -n "$(API_OUTPUT)" || (echo "API_OUTPUT is required" >&2; exit 2)
	$(GO) run ./cmd/apigen-iaas -config "$(API_CONFIG)" -out "$(API_OUTPUT)"

.PHONY: generate-wiring
generate-wiring:
	$(GO) run ./cmd/apigen-wiring -mode iaas -out internal/cli/iaas_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter iaas-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode iaas -out internal/cli/nfs_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter nfs%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/eventbus_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter eventbus%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/iam_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter iam-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/kms_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter kms-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/simplemq_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter simplemq-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/simple_notification_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter simple-notification%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/apprun_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter apprun-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/secretmanager_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter secretmanager-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/service_endpoint_gateway_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter service-endpoint-gateway%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/security_control_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter security-control-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/workflows_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter workflows-%,$(notdir $(wildcard api/commands/*.json))))
	$(GO) run ./cmd/apigen-wiring -mode ogen -out internal/cli/monitoring_suite_wiring_generated.go \
		$(patsubst %,api/commands/%,$(filter monitoring-suite-%,$(notdir $(wildcard api/commands/*.json))))

.PHONY: docs-site
docs-site:
	@set -eu; \
		tmp_dir=$$(mktemp -d); \
		trap 'rm -f "$$tmp_dir/skr"; rmdir "$$tmp_dir"' EXIT; \
		$(GO) build -o "$$tmp_dir/skr" ./cmd/skr; \
		$(GO) run ./cmd/docsite -cli "$$tmp_dir/skr" -manual docs/manual -out "$(DOCS_OUTPUT)"
