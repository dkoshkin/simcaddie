# Copyright 2026 Dimitri Koshkin. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# The GOPRIVATE environment variable controls which modules the go command considers
# to be private (not available publicly) and should therefore not use the proxy or checksum database
export GOPRIVATE ?=

# Always ensure that GOOS and GOARCH are unset in the evironment, otherwise this can cause issues
# with goreleaser building for the wrong platform.
override undefine GOOS
override undefine GOARCH

.PHONY: test
test: ## Runs go tests
test: go-generate ; $(info $(M) running tests$(if $(GOTEST_RUN), matching "$(GOTEST_RUN)"))
	gotestsum \
		--jsonfile test.json \
		--junitfile junit-report.xml \
		--junitfile-testsuite-name=relative \
		--junitfile-testcase-classname=short \
		-- \
		-covermode=atomic \
		-coverprofile=coverage.out \
		-short \
		-race \
		-v \
		$(if $(GOTEST_RUN),-run "$(GOTEST_RUN)") \
		./...
	go tool cover \
		-html=coverage.out \
		-o coverage.html

.PHONY: bench
bench: ## Runs go benchmarks
bench: ; $(info $(M) running benchmarks)
	go test -bench=. -run=^$$ -race -cover -v ./...

E2E_DRYRUN ?= false
E2E_VERBOSE ?= $(filter $(E2E_DRYRUN),true) # If dry-run, enable verbosity
E2E_PARALLEL_NODES ?= $(if $(filter $(E2E_DRYRUN),true),1,$(shell nproc --ignore=1)) # Ginkgo cannot dry-run in parallel
E2E_FLAKE_ATTEMPTS ?= 1
ARTIFACTS ?= ${REPO_ROOT}/_artifacts

.PHONY: e2e-test
e2e-test: ## Runs e2e tests
ifneq ($(wildcard test/e2e/*),)
e2e-test:
	$(info $(M) $(if $(filter $(E2E_DRYRUN), true),dry-,)running e2e tests$(if $(E2E_LABEL), labelled "$(E2E_LABEL)")$(if $(E2E_FOCUS), matching "$(E2E_FOCUS)"))
	  ginkgo run \
	    --r \
	    --show-node-events \
	    --trace \
	    --randomize-all \
	    --randomize-suites \
	    --fail-on-pending \
	    --keep-going \
	    $(if $(filter $(E2E_VERBOSE),true),--vv) \
	    --covermode=atomic \
	    --coverprofile coverage-e2e.out \
	    $(if $(filter $(E2E_DRYRUN), true),--dry-run) \
	    --procs=$(E2E_PARALLEL_NODES) \
	    --compilers=$(E2E_PARALLEL_NODES) \
	    --flake-attempts=$(E2E_FLAKE_ATTEMPTS) \
	    $(if $(E2E_FOCUS),--focus="$(E2E_FOCUS)") \
	    $(if $(E2E_SKIP),--skip="$(E2E_SKIP)") \
	    $(if $(E2E_LABEL),--label-filter="$(E2E_LABEL)") \
	    $(E2E_GINKGO_FLAGS) \
	    --junit-report=junit-e2e.xml \
	    --json-report=report-e2e.json \
	    --tags e2e \
	    test/e2e/...
	go tool cover \
	  -html=coverage-e2e.out \
	  -o coverage-e2e.html
else
e2e-test: ; $(info $(M) no e2e tests found in test/e2e)
endif

GOLANGCI_CONFIG_FILE ?= $(wildcard $(REPO_ROOT)/.golangci.y*ml)

.PHONY: fmt
fmt: ## Runs golangci-lint fmt and go fix
fmt: ; $(info $(M) formatting)
	golangci-lint fmt --config=$(GOLANGCI_CONFIG_FILE)
	$(MAKE) go-fix

.PHONY: lint
lint: ## Runs golangci-lint
lint: fmt ; $(info $(M) linting)
	golangci-lint run --fix --config=$(GOLANGCI_CONFIG_FILE)

.PHONY: mod-tidy
mod-tidy: ## Runs go mod tidy
mod-tidy: ; $(info $(M) running go mod tidy)
	go mod tidy -v
	go mod verify

.PHONY: go-clean
go-clean: ## Cleans go build, test and modules caches
go-clean: ; $(info $(M) running go clean)
	go clean -r -i -cache -testcache -modcache

.PHONY: go-fix
go-fix: ## Runs go fix
go-fix: ; $(info $(M) go fixing)
	go fix ./...

.PHONY: go-generate
go-generate: ## Runs go generate
go-generate: ; $(info $(M) running go generate)
	go generate -x ./...
	$(MAKE) fmt

.PHONY: govulncheck
govulncheck: ## Runs govulncheck
govulncheck: ; $(info $(M) running govulncheck)
	govulncheck ./...

.PHONY: go-mod-edit-version
go-mod-edit-version: ## Edits go.mod to use the go and toolchain versions
go-mod-edit-version: ; $(info $(M) setting go version)
ifndef GO_LANGUAGE_VERSION
	$(error GO_LANGUAGE_VERSION is not set: please set GO_LANGUAGE_VERSION to the desired go directive, e.g. 1.26.0)
endif
ifndef GO_TOOLCHAIN_VERSION
	$(error GO_TOOLCHAIN_VERSION is not set: please set GO_TOOLCHAIN_VERSION to the desired version, e.g. go1.26.7)
endif
	go mod edit -go=$(GO_LANGUAGE_VERSION) -toolchain=$(GO_TOOLCHAIN_VERSION)

.PHONY: go-update-version
go-update-version: ## Updates Go to the latest patch of GO_MINOR (default: currently pinned minor) or exact GO_VERSION in flake.nix, devbox.json and go.mod, then refreshes devbox.lock
go-update-version: ; $(info $(M) updating Go version$(if $(GO_VERSION), to $(GO_VERSION),$(if $(GO_MINOR), to latest $(GO_MINOR))))
	$(REPO_ROOT)/hack/go/update-go-version.sh $(if $(GO_MINOR),--minor $(GO_MINOR)) $(if $(GO_VERSION),--version $(GO_VERSION))
	devbox install
