# Single entry point. Pinned versions live in deploy/versions.env.
include deploy/versions.env

SHELL := /usr/bin/env bash
OS := $(shell uname -s | tr A-Z a-z)
ARCH := $(shell uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
BIN := $(CURDIR)/bin
export PATH := $(BIN):$(PATH)
export CELL_NAME ?= cell
export KUBECONFIG := $(CURDIR)/.cell/kubeconfig

K3D := $(BIN)/k3d-$(K3D_VERSION)
KUBECTL := $(BIN)/kubectl-$(KUBECTL_VERSION)
FLUX := $(BIN)/flux-$(FLUX_VERSION)
LINT := $(BIN)/golangci-lint-$(GOLANGCI_LINT_VERSION)
RCLONE := $(BIN)/rclone-$(RCLONE_VERSION)

.PHONY: help tools cell-up cell-down status lint check test test-pkg e2e e2e-world demo lima vm-test vm-unattended generate malware-index model-prices db-test live-test console console-mock console-test look perf perf-live smooth a11y a11y-signin steady world smoke stories catalog-test detection edge faults release mail-image platform-image catalog-malware evals problems

help:
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

$(K3D):
	@mkdir -p $(BIN)
	curl -fsSL -o $@ https://github.com/k3d-io/k3d/releases/download/$(K3D_VERSION)/k3d-$(OS)-$(ARCH)
	chmod +x $@

$(KUBECTL):
	@mkdir -p $(BIN)
	curl -fsSL -o $@ https://dl.k8s.io/release/$(KUBECTL_VERSION)/bin/$(OS)/$(ARCH)/kubectl
	chmod +x $@

$(FLUX):
	@mkdir -p $(BIN)
	curl -fsSL https://github.com/fluxcd/flux2/releases/download/v$(FLUX_VERSION)/flux_$(FLUX_VERSION)_$(OS)_$(ARCH).tar.gz | tar xz -C $(BIN) flux
	mv $(BIN)/flux $@

$(LINT):
	@mkdir -p $(BIN)
	curl -fsSL https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION)/golangci-lint-$(GOLANGCI_LINT_VERSION)-$(OS)-$(ARCH).tar.gz | tar xzO golangci-lint-$(GOLANGCI_LINT_VERSION)-$(OS)-$(ARCH)/golangci-lint > $@.part
	chmod +x $@.part && mv $@.part $@
	@ln -sf $(notdir $@) $(BIN)/golangci-lint

$(RCLONE):
	@mkdir -p $(BIN)
	curl -fsSL --retry 5 -o $@.zip https://github.com/rclone/rclone/releases/download/v$(RCLONE_VERSION)/rclone-v$(RCLONE_VERSION)-$(OS:darwin=osx)-$(ARCH).zip
	unzip -p $@.zip '*/rclone' > $@.part && rm $@.zip
	chmod +x $@.part && mv $@.part $@
	@ln -sf $(notdir $@) $(BIN)/rclone

tools: $(K3D) $(KUBECTL) $(FLUX) ## Download pinned CLI tools into bin/
	@ln -sf $(notdir $(K3D)) $(BIN)/k3d
	@ln -sf $(notdir $(KUBECTL)) $(BIN)/kubectl
	@ln -sf $(notdir $(FLUX)) $(BIN)/flux

cell-up: tools ## Start the local cell (k3d) with all base services
	deploy/local-up.sh

cell-down: tools ## Delete the local cell (the backup S3 next to it stays)
	@if docker inspect -f '{{json .NetworkSettings.Networks}}' cell-backup-s3 2>/dev/null | grep -q '"k3d-$(CELL_NAME)"'; then \
		docker network disconnect k3d-$(CELL_NAME) cell-backup-s3; fi
	k3d cluster delete $(CELL_NAME)
	rm -f "$(KUBECONFIG)"

status: ## Show the state of the cell base services
	go run ./cmd/cellctl status

console: ## Install the console's pinned packages and type-check it
	cd console && npm ci --no-audit --no-fund && npm run check

evals: ## Score the agents on everyday IT tasks with a real model, costs tokens (ARGS="-only vague -runs 1"; docs/agents.md, Evals)
	go run ./test/evals $(ARGS)

detection: ## Replay requests against the cell's detection in Docker: whom it catches (30 s)
	test/detection.sh

edge: ## Ask the cell's real ingress as a stranger: plain HTTP, an app's rules in every spelling of a path, somebody else's name in a header (Docker, 90 s)
	$(ENVTEST_ASSETS) test/edge.sh

console-mock: ## Show the console without a cell, on made-up data (http://localhost:5210)
	cd console && npm ci --no-audit --no-fund && npm run mock

tools-live: ## Ask the makers of the tools people connect (internal/api/mytools.json) whether they still let us in (20 s, real sign-ups; by hand)
	LIVE_TOOLS=1 go test ./internal/api -count=1 -run TestKnownToolsLetUsIn -v

look: ## Pictures of what you built, in .look/ to look at and judge: a page or window (RUN=Backups, PAGE=/backups) in dark, light and on a phone, or a command (CLI="apps list"), on made-up data (20 s; CELL_LANG=de)
	@cd console && { [ -d node_modules ] || npm ci --no-audit --no-fund; } && npx playwright install chromium
	@cd console && RUN='$(RUN)' PAGE='$(PAGE)' $(if $(CLI),CLI='$(CLI)') COLS='$(COLS)' npm run --silent look

console-test: ## What the console's pages do with answers no cell gives when asked, in a browser on made-up data (30 s; RUN="stops" takes some)
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	@cd console && npm run --silent pages -- $(if $(RUN),-g '$(RUN)')

lint: $(LINT) ## Static analysis (golangci-lint, default linters)
	golangci-lint run ./...

ENVTEST_ASSETS = KUBEBUILDER_ASSETS="$$(go tool setup-envtest use $(ENVTEST_K8S_VERSION) --bin-dir $(BIN)/envtest -p path)"

check: $(LINT) ## Fast check of what changed: format, vet, lint, unit tests, build (seconds, no cell)
	test/check.sh

test: console lint test-go ## Full suite for a finished feature: console check, lint, all Go tests (10 min)

test-go: $(RCLONE) ## All Go tests, those against a test API server too (5 min with 4 cores)
	deploy/lib_test.sh
	go vet ./...
	go vet -tags e2e ./test/e2e/...
	$(ENVTEST_ASSETS) go test -timeout 20m $$(go list ./... | grep -vE '/internal/(controller|api)$$')
# These two share one cell per process and mostly wait: split over processes (4 cores: 5 min instead of 14).
	$(ENVTEST_ASSETS) test/shards.sh ./internal/api 3
	$(ENVTEST_ASSETS) test/shards.sh ./internal/controller 6

test-pkg: ## One package with envtest: make test-pkg PKG=./internal/controller [RUN=TestName]
	@[ -n "$(PKG)" ] || { echo "usage: make test-pkg PKG=./internal/controller [RUN=TestName]" >&2; exit 1; }
	$(ENVTEST_ASSETS) $(if $(RUN),go test -count=1 -timeout 20m -run '$(RUN)' $(PKG),test/shards.sh $(PKG) 6)

# What it changes runs in a sandbox of its own, which takes root.
faults: ## What the tests of a package are worth: plants small mistakes into its code and looks which tests notice (PKG=./internal/names; ARGS="-sample 500"; Linux, a minute to hours)
	@[ -n "$(PKG)" ] || { echo 'usage: make faults PKG=./internal/names [ARGS="-sample 500"]' >&2; exit 1; }
	go build -o $(BIN)/faults ./test/faults
	$(ENVTEST_ASSETS) $(if $(filter 0,$(shell id -u)),,sudo -E env "PATH=$$PATH") $(BIN)/faults -o $(BIN)/faults.json $(ARGS) $(PKG)

CATALOG_ARCH ?= amd64
catalog-malware: ## Check every image of the catalog for malicious packages, before a new app or version is merged (Docker, GBs of downloads; CATALOG_ARCH=arm64)
	CATALOG_MALWARE=$(BIN)/malware CATALOG_ARCH=$(CATALOG_ARCH) go test -count=1 -v -timeout 3h -run TestCatalogBringsNoMalware ./internal/program/source

# Measured one after the other, with nothing else running; the report comes last and fails on a broken limit.
PERF := $(CURDIR)/.perf

perf: ## Performance tests without a cell, on purpose only: the API on a cell's amount of data, the console's pages (2 min; limits in test/perf/limits.json, result in .perf/report.json)
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	@rm -rf "$(PERF)" && mkdir -p "$(PERF)"
	$(ENVTEST_ASSETS) CELL_PERF="$(PERF)" go test -count=1 -timeout 10m -run '^TestPerformance$$' ./internal/api
	cd console && CELL_PERF="$(PERF)" npx playwright test --config perf/playwright.config.ts
	@go run ./test/perf/run report "$(PERF)"

smooth: ## Whether the console moves without a hitch, on a computer with a graphics card (10 s a page; RUN=map,storage; result in .perf/smooth.json)
	@mkdir -p "$(PERF)"
	cd console && node perf/smooth.ts $(if $(RUN),--only $(RUN)) --out "$(PERF)/smooth.json"

perf-live: ## The same routes on a running cell, read only: CELL_PERF_URL (the API's address) and CELL_PERF_TOKEN in the environment
	@go run ./test/perf/run live "$(PERF)"

a11y: ## Accessibility of the console on made-up data, on purpose only (4 min; RUN=Team looks at one page; known problems in console/a11y/known.json, KNOWN=write takes today's; result in .a11y/report.json)
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	@cd console && KNOWN=$(KNOWN) RUN='$(RUN)' npm run --silent a11y -- $(if $(RUN),--no-deps -g '$(RUN)')

steady: ## Whether the console's pages hold still while they load, on made-up data and a slow cell, on purpose only (4 min; RUN=Start looks at one page)
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	@cd console && npm run --silent steady -- $(if $(RUN),-g '$(RUN)')

a11y-signin: ## Accessibility of the way in, on purpose only: invitation, sign-in pages and their mail from a real identity (Docker, 1 min; RUN=code looks at some pages)
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	test/signin.sh $(if $(RUN),-g '$(RUN)')

# A whole cell in Docker, without a server (test/world), one at a time on a
# computer. The two below run in the one "make world" keeps up, or bring one up
# and take it down again.
STORIES = go run ./test/world/run sh -c 'cd console && npx playwright test --config stories/playwright.config.ts --trace $(if $(findstring |,$(RUN)),retain-on-failure,$(if $(RUN),on,off)) $(1)'
console/node_modules: console/package-lock.json
	cd console && npm ci --no-audit --no-fund && npx playwright install chromium
	@touch $@

world: tools ## A whole cell on this computer, up in 2 min and kept until Ctrl-C, for make smoke and make stories (Docker; docs/testing.md)
	go run ./test/world/run

smoke: tools console/node_modules ## Does it work at all: a new cell, its first day, every page of the console (2 min; 40 s in make world)
	$(call STORIES,--project smoke)

stories: tools console/node_modules ## The smoke test and the stories of docs/stories.md in a real browser, in a whole cell (10 min; RUN=B1 tells one, with a trace; KEYS=1 without a mouse)
	KEYS=$(KEYS) $(call STORIES,--project stories --project smoke $(if $(RUN),--grep "$(RUN)"))

problems: tools console/node_modules ## How well a problem of docs/problems.md is solved: makes its situation and waits for a test person, a "READY" line says what to give them (RUN=P5; docs/testing.md)
	@test -n "$(RUN)" || { echo "Which one? make problems RUN=P5"; exit 1; }
	RUN=$(RUN) go run ./test/world/run sh -c 'cd console && npx playwright test --config problems/playwright.config.ts --project problems $(if $(filter P1,$(RUN)),--no-deps) --grep "$(RUN) "'


catalog-test: tools console/node_modules ## Do the catalog's apps keep what people put into them: the real app, an update, a backup, all gone, brought back (APP=paperless takes one; docs/testing.md)
	$(call STORIES,--project keeps)

e2e: ## End-to-end tests against the local cell; RUN=TestName runs one
	go test -tags e2e -count=1 -timeout 90m -run '$(RUN)' ./test/e2e/...; status=$$?; test/cell-caches.sh; exit $$status

e2e-world: tools ## The end-to-end tests that need no server, in a whole cell on this computer (RUN=TestMCPGateway takes one; docs/testing.md)
	go run ./test/world/run go test -tags e2e -count=1 -timeout 150m -v $(if $(RUN),-run '^($(RUN))$$') ./test/e2e

demo: cell-up ## Target demo on the local cell, step by step (docs/status.md)
	test/demo.sh

release: ## Sign and publish the tagged release VERSION=vX.Y.Z once its update test passed (key: CELL_RELEASE_KEY); URGENT="why" for one that closes a hole
	@[ -n "$(VERSION)" ] || { echo "usage: make release VERSION=vX.Y.Z" >&2; exit 1; }
	deploy/release.sh publish $(VERSION)

MAIL_BUILD = docker buildx build --builder cell-build --build-arg STALWART_COMMIT=$(STALWART_COMMIT) -f deploy/mail.Dockerfile -t $(MAIL_IMAGE):$(STALWART_VERSION)

# One platform at a time, since two release builds at once do not fit in a
# laptop's Docker; the push then takes both from the build cache.
mail-image: ## Build the mail server image (Stalwart without its enterprise code, amd64 and arm64), push it and print its digest for images.lock (E-208)
	docker buildx inspect cell-build >/dev/null 2>&1 || docker buildx create --name cell-build --driver docker-container >/dev/null
	$(MAIL_BUILD) --platform linux/arm64 deploy
	$(MAIL_BUILD) --platform linux/amd64 deploy
	$(MAIL_BUILD) --platform linux/amd64,linux/arm64 --push deploy
	@echo "$(MAIL_IMAGE):$(STALWART_VERSION)@$$(docker buildx imagetools inspect $(MAIL_IMAGE):$(STALWART_VERSION) | awk '/^Digest:/ {print $$2; exit}')"

# Tags of the push; the workflow adds main or the release tag.
PLATFORM_TAGS ?= $(shell git rev-parse HEAD)
PLATFORMS ?= linux/amd64,linux/arm64

platform-image: ## Build the platform image for amd64 and arm64 and push it as PLATFORM_IMAGE:<commit> (E-216); the workflow runs it on main and release tags
	docker buildx inspect cell-build >/dev/null 2>&1 || docker buildx create --name cell-build --driver docker-container >/dev/null
	@# Packed as small as it gets, and with one time for every file: a layer whose content did not change stays the same, and an update downloads only the others (E-1111).
	docker buildx build --builder cell-build --platform $(PLATFORMS) --target operator $(foreach t,$(PLATFORM_TAGS),-t $(PLATFORM_IMAGE):$(t)) --build-arg SOURCE_DATE_EPOCH=1767225600 \
		--output type=image,push=true,oci-mediatypes=true,compression=zstd,compression-level=19,force-compression=true,rewrite-timestamp=true .

db-test: ## The platform's queries on a real PostgreSQL, and what agents ask an app's MariaDB or MySQL (Docker, 1 min; RUN=TestDBActions)
	test/db.sh $(if $(RUN),'$(RUN)')

live-test: ## The clients of Keycloak, the mail server, the backup gateway and the metrics store against the real ones (Docker, 1 min; RUN=TestLiveShared)
	test/live.sh $(if $(RUN),-run '$(RUN)')

LIMACTL := $(BIN)/lima/bin/limactl

$(LIMACTL):
	@mkdir -p $(BIN)/lima
	curl -fsSL https://github.com/lima-vm/lima/releases/download/v$(LIMA_VERSION)/lima-$(LIMA_VERSION)-$(shell uname -s)-$(shell uname -m).tar.gz | tar xz -C $(BIN)/lima

lima: $(LIMACTL)

vm-test: $(LIMACTL) ## Cell check on a fresh Ubuntu VM (Lima, local)
	test/vm/run.sh

vm-unattended: $(LIMACTL) ## Installation without a person on a fresh Ubuntu VM, from a wrong setting to the first invite (E-474)
	test/vm/unattended.sh

malware-index: ## Bring the list of malicious packages that comes with the platform's image up to date, before a release (E-1228)
	go build -o $(BIN)/source ./cmd/helpers
	$(BIN)/source malware-file internal/malware/index.gz

model-prices: ## Refresh the exchange rates (E-935), and the model price list from LiteLLM at a commit: make model-prices COMMIT=<sha> (E-177)
	go run ./internal/modelprices/gen $(COMMIT)

generate: ## Regenerate deepcopy code and CRDs from api/
	go tool controller-gen object paths=./api/... crd paths=./api/... output:crd:artifacts:config=deploy/crd
