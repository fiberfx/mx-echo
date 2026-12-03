.DEFAULT_GOAL := check
.PHONY: check init lint vet test race benchmark tidy help test_version

GO ?= go
GOLANGCI_LINT ?= golangci-lint
goversion ?= 1.27.4

# MODULES: every module folder, relative to the root ("." is the root), sorted. A module folder is a folder that holds a
# go.mod, found by find, so a new module is covered from its first commit and no list is kept by hand. `go ./...` stops at
# a nested go.mod, so each target below runs in every module folder. A path with a component .git, vendor, testdata, or one
# that starts with _ or ".", is not one (Go's ./... skips it; a go.mod there is a fixture). The same rule is in mx.yml
# (module jobs), rows/mx-echo.rows.sh (row module-jobs) and rows/gomod-stage.sh.
MODULES := $(shell find . \( -name .git -o -name vendor -o -name testdata -o -name '_*' -o -name '.?*' \) -prune -o -name go.mod -type f -print | sed -e 's|/go\.mod$$||' -e 's|^\./||' | LC_ALL=C sort)

# each TARGET COMMAND: run COMMAND (with $$m the module folder) in every module folder, naming it before it runs, and
# stop at the first failure naming it.
define each
@for m in $(MODULES); do \
	echo "==> $(1): module $$m"; \
	$(2) || { echo "make $(1): module $$m failed" >&2; exit 1; }; \
done
endef

check: lint vet race tidy ## Run the contributor checks in every module

init: ## Download module dependencies in every module and install the configured linter
	$(call each,init,$(GO) -C $$m mod download)
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

lint: ## Lint every module
	$(call each,lint,(cd $$m && $(GOLANGCI_LINT) run ./...))

vet: ## Vet every module
	$(call each,vet,$(GO) -C $$m vet ./...)

test: ## Run short tests in every module
	$(call each,test,$(GO) -C $$m test -short ./...)

race: ## Run the full suite with the race detector in every module
	$(call each,race,$(GO) -C $$m test -race ./...)

tidy: ## Check go.mod and go.sum are tidy in every module
	$(call each,tidy,$(GO) -C $$m mod tidy -diff)

benchmark: ## Run benchmarks and report allocations in every module
	$(call each,benchmark,$(GO) -C $$m test -run='^$$' -bench=. -benchmem ./...)

test_version: ## Run vet and the race suite in the selected Go container
	docker run --rm -v "$(CURDIR):/project" -w /project golang:$(goversion) make vet race

help: ## Display available targets
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_]+:.*?## / {printf "%-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
