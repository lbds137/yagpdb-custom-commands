# Shamash - Development Tools

.PHONY: help lint lint-shell lint-verbose build-emulator build-yagmin clean test test-verbose test-race update-snapshots prune-snapshots test-go watch ci test-templates changed-since-deploy mark-deployed deploy-manifest test-deploy config-sync vendor-drift minify minify-check test-minified analyze

LINTER := python3 tools/linter/yagpdb_lint.py
YAGTEST_FLAGS := -schema db_schema.yaml

# Default target
help: ## Show this help message
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-22s %s\n", $$1, $$2}'

build-emulator: ## Build the template emulator/test runner
	@echo "🔨 Building emulator..."
	@cd tools/emulator && go build -o ../../bin/yagtest ./cmd/yagtest
	@echo "✅ Emulator built successfully"

build-yagmin: ## Build the yagmin CLI (minify/prove tooling)
	@cd tools/emulator && go build -o ../../bin/yagmin ./cmd/yagmin

lint: lint-shell ## Run linter on all .gohtml commands, and shellcheck
	@echo "🔍 Running linter..."
	@$(LINTER) --dir .

# GitHub's runner ships shellcheck, so there a missing one fails; elsewhere it is a visible skip.
# Probed by running it: a mise shim with no version set exists but fails.
lint-shell: ## Run shellcheck on every tracked .sh file (warnings and errors)
	@if shellcheck --version >/dev/null 2>&1; then \
		echo "🔍 Running shellcheck..."; \
		git ls-files -z '*.sh' | xargs -0 -r shellcheck -S warning; \
	elif [ -n "$$GITHUB_ACTIONS" ]; then \
		echo "❌ shellcheck is missing on the CI runner"; exit 1; \
	else \
		echo "⚠️  shellcheck SKIPPED: not installed (run: mise x shellcheck -- make lint-shell)"; \
	fi

lint-verbose: ## Run linter with verbose output
	@echo "🔍 Running linter (verbose)..."
	@$(LINTER) --dir . -v

clean: ## Clean build artifacts
	@echo "🧹 Cleaning build artifacts..."
	@rm -rf bin/
	@echo "✅ Clean complete"

test: build-emulator ## Run all template tests
	@echo "🧪 Running template tests..."
	@./bin/yagtest test $(YAGTEST_FLAGS) tools/emulator/testdata/

test-verbose: build-emulator ## Run template tests with verbose output
	@echo "🧪 Running template tests (verbose)..."
	@./bin/yagtest test -verbose $(YAGTEST_FLAGS) tools/emulator/testdata/

test-race: ## YAML suite on a -race build of yagtest (needs cgo + glibc headers; CI job)
	@cd tools/emulator && go build -race -o ../../bin/yagtest-race ./cmd/yagtest
	@CI=true ./bin/yagtest-race test $(YAGTEST_FLAGS) tools/emulator/testdata/

test-go: ## Run the emulator's Go unit tests and vet
	@echo "🧪 Running Go tests..."
	@# -count=1: Go's test cache has served a stale pass for a test that reads
	@# ../../commands (outside the module) after a command changed
	@cd tools/emulator && go vet ./... && go test -count=1 ./...

update-snapshots: build-emulator ## Rewrite snapshots after an intended output change
	@./bin/yagtest test -update-snapshots $(YAGTEST_FLAGS) tools/emulator/testdata/

prune-snapshots: build-emulator ## Remove only the snapshots of renamed or deleted tests
	@./bin/yagtest test -prune-snapshots $(YAGTEST_FLAGS) tools/emulator/testdata/

watch: build-emulator ## Rerun template tests whenever a command or test changes
	@./bin/yagtest watch $(YAGTEST_FLAGS) -watch tools/emulator/testdata,commands,docs/cookbook tools/emulator/testdata/

# As on GitHub (which sets CI): a missing or stale snapshot fails instead of being written
# or only warned about
ci: export CI := true
ci: ## Everything CI runs (prerequisites in parallel; measured 42s -> 23s warm, Fable 11-10)
	@$(MAKE) -j4 --output-sync=target --no-print-directory test-go test test-templates lint test-deploy minify-check test-minified
	@echo "🔍 Checking Go formatting..."
	@test -z "$$(gofmt -l tools/emulator)" || (gofmt -l tools/emulator && echo "❌ Run: gofmt -w tools/emulator" && exit 1)
	@echo "✅ All checks passed"

test-templates: build-emulator ## Smoke test: run every command once with no arguments
	@./scripts/test-all-templates.sh

# Free-tier minified copies: a command over 10,000 runes (the free-server cap) gets a
# minified form in dist/free/ under the same path. The threshold is a rule, so the set
# grows when a command grows; nothing is ever deleted (a stale copy that no longer
# belongs there fails minify-check and is removed by hand).
minify: build-yagmin ## Write minified copies of every command over the free-tier cap into dist/free/
	@cd tools/emulator && ../../bin/yagmin batch -src ../../commands -dst ../../dist/free -over 10000

minify-check: build-yagmin ## Fail when dist/free/ doesn't match what make minify would write
	@cd tools/emulator && ../../bin/yagmin check -src ../../commands -dst ../../dist/free -over 10000

test-minified: build-yagmin ## Equivalence proof: the whole YAML suite passes on minified copies
	@cd tools/emulator && ../../bin/yagmin prove \
		-commands ../../commands -testdata testdata -schema ../../db_schema.yaml

analyze: build-emulator ## Report template functions the emulator doesn't model (yagtest check; fails on one, and on a parse error or unreadable file, not on static warnings; not in ci)
	@./bin/yagtest check commands/*/*.gohtml

# Create bin directory if it doesn't exist
bin:
	@mkdir -p bin

# Ensure bin directory exists before building
build-emulator: | bin
build-yagmin: | bin

# Development shortcuts
dev-lint: lint-verbose ## Alias for lint-verbose

# Reporting targets
lint-report: ## Generate and save lint report with timestamp
	@echo "📊 Generating lint report..."
	@./scripts/save-lint-report.py

lint-history: ## Show available lint reports
	@echo "📚 Available lint reports:"
	@ls -la reports/lint_output_*.txt 2>/dev/null || echo "No reports found"

lint-latest: ## Show latest lint report
	@echo "📋 Latest lint report:"
	@cat reports/latest_lint.txt 2>/dev/null || echo "No latest report found"

# CI/CD targets
ci-report: ## Generate lint report for CI
	@echo "📊 Generating CI lint report..."
	@./scripts/lint-report.py --latest --markdown
# Deployment: commands are pasted into the YAGPDB control panel by hand
COMMAND_DIRS := commands
# everyone/staff (and utility/staff_utility before them) are the pre-restructure dir names,
# kept in the paste-list pathspec below so a rename from everyone/... -> commands/... is
# still detected as a rename relative to the deployed tag; harmless to keep once the
# deployed tag postdates the restructure.
DEPLOY_DIRS := $(COMMAND_DIRS) everyone staff utility staff_utility

changed-since-deploy: ## List command files changed since the `deployed` tag (paste these; skips deploy/panel.json's unmanaged files)
	@git rev-parse -q --verify deployed >/dev/null || (echo "No 'deployed' tag yet: run make mark-deployed after a paste" && exit 1)
	@python3 scripts/changed-since-deploy.py $(DEPLOY_DIRS)

mark-deployed: ## Record that the current commit's commands are live in YAGPDB
	@git tag -f deployed HEAD >/dev/null && echo "deployed → $$(git log -1 --format='%h %s' HEAD)"
	@git push -q -f origin deployed 2>/dev/null && echo "Tag pushed" || echo "Tag not pushed (offline?); run: git push -f origin deployed"

deploy-manifest: build-yagmin ## Print the deploy manifest for SERVER=<main|lotv> (needs HEAD pushed)
	@test -n "$(SERVER)" || (echo "Usage: make deploy-manifest SERVER=main" && exit 1)
	@python3 scripts/deploy-manifest.py $(SERVER)

test-deploy: build-yagmin ## Node parity tests for deploy.js + the panel.json/manifest/config_sync checks + the cloud setup test
	@echo "🧪 Running deploy tooling tests..."
	@node --test deploy/deploy.test.js
	@python3 scripts/deploy_panel_check.py
	@python3 scripts/deploy_panel_check_test.py
	@python3 scripts/deploy_manifest_test.py
	@python3 scripts/test_changed_since_deploy.py
	@python3 scripts/gen_config_sync_test.py
	@python3 scripts/cloud_setup_test.py
	@python3 scripts/gen-config-sync.py --check

config-sync: ## Regenerate commands/plumbing/config_sync.gohtml from deploy/panel.json
	@python3 scripts/gen-config-sync.py

# The vendored YAGPDB is a SNAPSHOT of upstream; production (hosted yagpdb.xyz) tracks
# upstream current. Run this before any unit whose design rests on what YAGPDB can or
# cannot do — and when vendor and upstream docs disagree, suspect your own absence grep
# first (2026-10-01: a truncated grep hid createForumPost, which was in the vendor all
# along; this target's first run contradicted the claim and caught it).
VENDOR_BRANCH := master

vendor-drift: ## Report vendor/yagpdb drift vs upstream (exit 1 when behind; needs network)
	@cd vendor/yagpdb && git fetch origin -q && \
	vendored=$$(git rev-parse --short HEAD) && \
	upstream=$$(git rev-parse --short origin/$(VENDOR_BRANCH)) && \
	echo "vendored: $$(git log -1 --format='%h %ad' --date=short HEAD)" && \
	if [ "$$vendored" = "$$upstream" ]; then \
		echo "✅ vendor is in sync with upstream $(VENDOR_BRANCH)"; \
	else \
		echo "⚠️  upstream $(VENDOR_BRANCH) moved: $$(git rev-list --count HEAD..origin/$(VENDOR_BRANCH)) commits behind"; \
		echo "   template/discordgo-touching commits:"; \
		git log --oneline HEAD..origin/$(VENDOR_BRANCH) -- common/templates lib/discordgo | head -10; \
		exit 1; \
	fi
