# Copyright 2026 Dimitri Koshkin. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

.PHONY: release-please
release-please:
# filter Returns all whitespace-separated words in text that do match any of the pattern words.
ifeq ($(filter main release/v%,$(GIT_CURRENT_BRANCH)),)
	$(error "release-please should only be run on the main or release branch")
else
	release-please release-pr --repo-url "$$(gh repo view --json nameWithOwner --jq .nameWithOwner)" --target-branch $(GIT_CURRENT_BRANCH) --token "$$(gh auth token)"
endif

DEV_DIR := $(REPO_ROOT)/.dev
DEV_FAKE_GAME ?= 127.0.0.1:9770
DEV_ADDR ?= 127.0.0.1:8772

# Builds both first, because stopping go run or go test can leave the program it started running.
.PHONY: run-dev
run-dev: ## Runs the app with a fake Pureplay and opens its page. Ctrl+C stops both
run-dev: ; $(info $(M) running the app with a fake Pureplay on $(DEV_FAKE_GAME))
	mkdir -p $(DEV_DIR)
	go test -c -o $(DEV_DIR)/fakegame ./internal/pureplay/pureplaytest
	go build -o $(DEV_DIR)/simcaddie ./cmd/simcaddie
	FAKE_GAME=$(DEV_FAKE_GAME) $(DEV_DIR)/fakegame -test.run '^TestServeFakeGame$$' & game=$$!; \
	trap 'kill $$game 2>/dev/null || true' EXIT; \
	$(DEV_DIR)/simcaddie -addr $(DEV_ADDR) -pureplay $(DEV_FAKE_GAME) -data $(DEV_DIR)/data $(DEV_FLAGS)
