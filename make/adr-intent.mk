.PHONY: adr-sdk-runtime
adr-sdk-runtime:
	bash scripts/adr-secretspec.sh "$(ADR_INTENT_DIST)" "$(ADR_OS)"
	devenv shell -- sh -ec 'install -m 644 "$$(go list -mod=readonly -m -f "{{.Dir}}" github.com/ebitengine/purego)/LICENSE" "$(ADR_INTENT_DIST)/bin/LICENSE-purego"'

.PHONY: adr-sdk-setup
adr-sdk-setup:
	devenv shell -- go mod download
	devenv shell -- go mod verify

# 配布物と隔離実起票。外部 API を使う試験は明示した場合のみ実行する。
ADR_INTENT_DIST ?= $(PROJECT_ROOT)/dist/adr-intent
ADR_INTENT_CLAUDE ?= $(shell command -v claude)
ADR_INTENT_CODEX ?= $(shell command -v codex)
.PHONY: adr-intent-package adr-intent-e2e-package adr-intent-e2e-dry adr-intent-e2e-live-gemini adr-intent-e2e-live-openai

.PHONY: adr-intent-binary
adr-intent-binary: adr-sdk-runtime
	@set -eu; cd "$(ADR_INTENT_DIST)"; \
	for file in bin/adr-intent-hook hooks/hooks.json; do \
		if test -f "$$file"; then \
			backup=$$(mktemp -d ../adr-intent-legacy.XXXXXX); mv "$$file" "$$backup/"; \
		fi; \
	done
	devenv shell -- $(ADR_BUILD_ENV) go build -trimpath -buildvcs=false -mod=readonly -tags netgo,osusergo -ldflags "-X main.version=0.2.0 -X main.libraryHash=$$(shasum -a 256 '$(ADR_INTENT_DIST)/bin/libsecretspec.$(if $(filter linux,$(ADR_OS)),so,$(if $(filter Darwin,$(shell uname -s)),dylib,so))' | awk '{print $$1}') -X main.cliHash=$$(shasum -a 256 '$(ADR_INTENT_DIST)/bin/secretspec' | awk '{print $$1}')" -o "$(ADR_INTENT_DIST)/bin/adr-intent" ./cmd/adr-intent
ifeq ($(shell uname -s),Darwin)
	@if [ -z "$(findstring GOOS=linux,$(ADR_BUILD_ENV))" ]; then \
		set -eu; exe="$(ADR_INTENT_DIST)/bin/adr-intent"; \
		lib=$$(/usr/bin/otool -L "$$exe" | awk '$$1 ~ /^\/nix\/store\/.*\/libresolv\.9\.dylib$$/ {print $$1}'); \
		if [ -n "$$lib" ]; then \
			/usr/bin/install_name_tool -change "$$lib" /usr/lib/libresolv.9.dylib "$$exe"; \
			/usr/bin/codesign --force --sign - "$$exe"; \
		fi; \
		/usr/bin/codesign --verify "$$exe"; \
	fi
endif

adr-intent-package: adr-intent-binary
	mkdir -p "$(ADR_INTENT_DIST)/bin" "$(ADR_INTENT_DIST)/.claude-plugin" "$(ADR_INTENT_DIST)/skills/adr-agreement"
	mkdir -p "$(ADR_INTENT_DIST)/skills/decisions-raw"
	cp LICENSE THIRD_PARTY.md "$(ADR_INTENT_DIST)/"
	mkdir -p "$(ADR_INTENT_DIST)/.antigravity-plugin"
	cp .antigravity-plugin/plugin.json "$(ADR_INTENT_DIST)/.antigravity-plugin/"
	cp .claude-plugin/plugin.json .claude-plugin/marketplace.json "$(ADR_INTENT_DIST)/.claude-plugin/"
	cp skills/adr-agreement/SKILL.md "$(ADR_INTENT_DIST)/skills/adr-agreement/"
	cp skills/decisions-raw/SKILL.md "$(ADR_INTENT_DIST)/skills/decisions-raw/"

# Trinity APK の共通インストーラは 0.0.1 の同梱物をそのまま使用する。
.PHONY: adr-dual-source adr-dual-source-stage adr-dual-source-cold
adr-dual-source-cold:
	devenv shell -- python3 -I tests/adrintent/dual/test_download.py --cold "$(MAKE)"
adr-dual-source:
	$(MAKE) --no-print-directory adr-intent-binary ADR_INTENT_DIST="$(DP_ROOT)/native" ADR_BUILD_ENV="$(DP_ENV)"
	@set -eu; cd "$(DP_ROOT)/native/bin"; ext=so; if [ "$$(uname -s)" = Darwin ]; then ext=dylib; fi; \
	for file in adr-intent secretspec libsecretspec.$$ext LICENSE-purego LICENSE-secretspec secretspec.sha256; do \
		test -f "$$file" && test ! -L "$$file" || exit 1; \
	done; test "$$(find . ! -name . -print | wc -l)" -eq 6

adr-dual-source-stage: adr-test-probe
	cd scripts && shasum -a 256 -c "$(PROJECT_ROOT)/tests/adrintent/dual/installer.sha256"
	@set -eu; for host in claude codex agy; do \
		result=$$(./scripts/install.sh stage --$$host); \
		dir=$$(printf '%s' "$$result" | python3 -c 'import json,sys; print(json.load(sys.stdin)["dir"])'); \
		test -n "$$dir"; diff -r "$(DP_ROOT)/native/bin" "$$dir/bin"; \
		cmp .claude-plugin/plugin.json "$$dir/.antigravity-plugin/plugin.json"; \
		cmp scripts/adr-intent.sh "$$dir/scripts/adr-intent.sh"; \
		test "$$(bash "$$dir/scripts/adr-intent.sh" version)" = 0.2.0; \
		cmp LICENSE "$$dir/LICENSE"; cmp THIRD_PARTY.md "$$dir/THIRD_PARTY.md"; \
		cmp secretspec.toml "$$dir/secretspec.toml"; \
		test ! -e "$$dir/hooks/hooks.json"; \
		cmp skills/adr-agreement/SKILL.md "$$dir/skills/adr-agreement/SKILL.md"; \
		cmp skills/decisions-raw/SKILL.md "$$dir/skills/decisions-raw/SKILL.md"; \
		test "$$("$$dir/bin/adr-intent" version)" = 0.2.0; \
		test ! -e "$$dir/bin/adr-intent-hook"; \
		if "$$dir/bin/adr-intent" evaluate --mode fixture --input tests/adrintent/fixtures/agreement.json >/dev/null 2>&1; then exit 1; fi; \
		report=$$("$(ADR_PROBE)" --input tests/adrintent/fixtures/agreement.json); \
		printf '%s' "$$report" | python3 -c 'import json,sys; r=json.load(sys.stdin); sys.exit(0 if r["status"]=="evaluated" and r["items"][0]["status"]=="agreed" else 1)'; \
		echo "$$host source stage PASS"; \
	done
DP_ROOT := $(PROJECT_ROOT)/dist/adr-intent-dual
DP_PACKAGE := $(DP_ROOT)/native
DP_LINUX := $(DP_ROOT)/linux
DP_TEST = $(DP_ROOT)/tests/$(if $(filter linux,$(ADR_OS)),linux,native)

# 以下の組み立て済みプラグインは隔離試験専用。通常の導入では使用しない。
.PHONY: adr-intent-dual-package adr-intent-dual-linux adr-intent-dual-register adr-intent-dual-isolated adr-intent-dual-e2e

ifeq ($(shell uname -s),Darwin)
DP_ENV := env CC=/usr/bin/clang CGO_ENABLED=1 CGO_CFLAGS=-O2 CGO_LDFLAGS=-O2 SDKROOT=$(shell /usr/bin/xcrun --sdk macosx --show-sdk-path)
endif
adr-intent-dual-isolated adr-intent-dual-e2e adr-dual-linux-probe: ADR_OS := linux
adr-intent-dual-linux: DP_PACKAGE := $(DP_LINUX)
adr-intent-dual-linux: ADR_OS := linux
adr-intent-dual-linux: DP_ENV := env GOOS=linux CGO_ENABLED=0
adr-intent-dual-linux: adr-intent-dual-package adr-dual-scripts

.PHONY: adr-dual-scripts adr-dual-mac-register adr-dual-mac-isolated adr-dual-mac-e2e
# 試験配布物は Git 管理外。親リポジトリの除外設定をゲスト転送に適用しない。
adr-dual-mac-isolated adr-dual-mac-e2e adr-intent-dual-isolated adr-intent-dual-e2e: export GIT_CEILING_DIRECTORIES := $(DP_ROOT)
adr-dual-mac-register adr-dual-mac-isolated adr-dual-mac-e2e: export PATH := /usr/bin:/bin:/usr/sbin:/sbin:$(PATH)
adr-dual-mac-register: export CURL_SSL_BACKEND := secure-transport
adr-dual-mac-register: adr-intent-dual-package
	trinity-test-env mac register "$(DP_ROOT)/native"

adr-dual-mac-isolated: adr-intent-dual-package adr-dual-scripts
	trinity-test-env mac isolated "$(DP_ROOT)/native" "$(DP_TEST)/isolated"

adr-dual-mac-e2e: adr-intent-dual-package adr-dual-scripts
	trinity-test-env mac e2e "$(DP_ROOT)/native" "$(DP_TEST)/e2e"

.PHONY: adr-dual-mac-startup
adr-dual-mac-startup: export PATH := /usr/bin:/bin:/usr/sbin:/sbin:$(PATH)
adr-dual-mac-startup: export GIT_CEILING_DIRECTORIES := $(DP_ROOT)
adr-dual-mac-startup: adr-intent-dual-package
	mkdir -p "$(DP_TEST)/startup"
	cp tests/adrintent/dual/terminal.sh "$(DP_TEST)/startup/"
	install -m 755 tests/adrintent/dual/startup "$(DP_TEST)/startup/run"
	trinity-test-env mac isolated "$(DP_ROOT)/native" "$(DP_TEST)/startup"

adr-dual-scripts:
	@for f in tests/adrintent/dual/isolated tests/adrintent/dual/terminal.sh tests/adrintent/dual/startup tests/adrintent/dual/e2e; do bash -n "$$f" || exit 1; done
	mkdir -p "$(DP_TEST)/isolated" "$(DP_TEST)/e2e"
	devenv shell -- env CGO_ENABLED=0 $(if $(filter linux,$(ADR_OS)),GOOS=linux) go build -mod=readonly -o "$(DP_TEST)/isolated/probe" ./tests/adrintent/probe
	cp "$(DP_TEST)/isolated/probe" "$(DP_TEST)/e2e/probe"
	cp tests/adrintent/fixtures/agreement.json "$(DP_TEST)/isolated/"
	cp tests/adrintent/fixtures/agreement.json "$(DP_TEST)/e2e/"
	install -m 755 tests/adrintent/dual/isolated "$(DP_TEST)/isolated/run"
	cp tests/adrintent/dual/terminal.sh "$(DP_TEST)/e2e/"
	install -m 755 tests/adrintent/dual/e2e "$(DP_TEST)/e2e/run"

adr-intent-dual-package:
	mkdir -p "$(DP_PACKAGE)/scripts"
	cp scripts/install.sh scripts/installer.pyz scripts/adr-intent.sh "$(DP_PACKAGE)/scripts/"
	cd "$(DP_PACKAGE)/scripts" && shasum -a 256 -c "$(PROJECT_ROOT)/tests/adrintent/dual/installer.sha256"
	cp scripts/adr-intent-prebuilt.toml "$(DP_PACKAGE)/adr-intent.config.toml"
	$(MAKE) --no-print-directory adr-intent-package ADR_INTENT_DIST="$(DP_PACKAGE)" ADR_BUILD_ENV="$(DP_ENV)" ADR_OS="$(ADR_OS)"

.PHONY: adr-dual-preflight adr-dual-stage
adr-dual-preflight: export CURL_SSL_BACKEND := secure-transport
adr-dual-preflight:
	devenv shell -- curl --version
	devenv shell -- curl -fsS --max-time 20 https://downloads.claude.ai/claude-code-releases/latest

.PHONY: adr-product-connectivity
ifeq ($(shell uname -s),Darwin)
adr-product-connectivity: export CURL_SSL_BACKEND := secure-transport
endif
adr-product-connectivity:
	@failed=0; for url in https://generativelanguage.googleapis.com/v1beta/decisions https://api.openai.com/v1/decisions; do \
		curl -q -sS --head --connect-timeout 5 --max-time 10 --proto '=https' -o /dev/null -w "$$url %{http_code}\\n" "$$url" || failed=1; \
	done; exit $$failed

.PHONY: adr-product-auth-status
adr-product-auth-status:
	"$(DP_ROOT)/native/bin/adr-intent" auth status

.PHONY: adr-dual-linkage
adr-dual-linkage: adr-intent-dual-package
	/usr/bin/otool -L "$(DP_ROOT)/native/bin/adr-intent"
	@/usr/bin/otool -L "$(DP_ROOT)/native/bin/adr-intent" | awk 'NR>1 && $$1 !~ /^\/(usr\/lib|System\/Library)\// {exit 1}'

adr-dual-stage: adr-intent-dual-package adr-test-probe
	devenv shell -- bash "$(DP_ROOT)/native/scripts/install.sh" stage --claude
	devenv shell -- bash "$(DP_ROOT)/native/scripts/install.sh" stage --codex
	devenv shell -- bash "$(DP_ROOT)/native/scripts/install.sh" stage --agy
	"$(DP_ROOT)/native/bin/adr-intent" version
	"$(ADR_PROBE)" --input tests/adrintent/fixtures/agreement.json

ifeq ($(shell uname -s),Darwin)
adr-intent-dual-register: export CURL_SSL_BACKEND := secure-transport
endif
adr-intent-dual-register: adr-intent-dual-linux
	trinity-test-env linux register "$(DP_LINUX)"

.PHONY: adr-dual-mac-keyring
adr-dual-mac-keyring: export GIT_CEILING_DIRECTORIES := $(DP_ROOT)
adr-dual-mac-keyring: export PATH := /usr/bin:/bin:/usr/sbin:/sbin:$(PATH)
adr-dual-mac-keyring: adr-intent-dual-package
	bash -n tests/adrintent/dual/keyring-mac
	mkdir -p "$(DP_TEST)/keyring-mac"
	devenv shell -- env CGO_ENABLED=0 go test -mod=readonly -tags isolated_keyring,netgo -c -o "$(DP_TEST)/keyring-mac/keyring.test" ./cmd/adr-intent
	install -m 755 tests/adrintent/dual/keyring-mac "$(DP_TEST)/keyring-mac/run"
	trinity-test-env mac isolated "$(DP_ROOT)/native" "$(DP_TEST)/keyring-mac"

.PHONY: adr-dual-linux-probe
adr-dual-linux-probe: adr-intent-dual-linux
	devenv shell -- env GOOS=linux CGO_ENABLED=0 go test -mod=readonly -tags isolated_keyring -c -o "$(DP_TEST)/keyring.test" ./cmd/adr-intent
	docker build -t adr-intent-keyring-test - < tests/adrintent/dual/keyring.Dockerfile
	docker run --rm --network none --mount "type=bind,src=$(DP_TEST)/isolated/probe,dst=/fixture-probe,readonly" --mount "type=bind,src=$(DP_TEST)/keyring.test,dst=/keyring.test,readonly" --mount "type=bind,src=$(DP_LINUX)/bin,dst=/opt/adr/bin,readonly" --mount "type=bind,src=$(DP_LINUX)/secretspec.toml,dst=/opt/adr/secretspec.toml,readonly" --mount "type=bind,src=$(PROJECT_ROOT)/tests/adrintent/fixtures/agreement.json,dst=/agreement.json,readonly" --mount "type=bind,src=$(PROJECT_ROOT)/tests/adrintent/dual/keyring-probe,dst=/probe,readonly" adr-intent-keyring-test

adr-intent-dual-isolated: adr-intent-dual-linux
	trinity-test-env linux isolated "$(DP_LINUX)" "$(DP_TEST)/isolated"

adr-intent-dual-e2e: adr-intent-dual-linux
	trinity-test-env linux e2e "$(DP_LINUX)" "$(DP_TEST)/e2e"

# 一回の試験だけで使う配布先を用意する。同時実行・前回の配布物と共有しない。
ADR_PROBE := $(PROJECT_ROOT)/dist/adr-intent-tests/probe
.PHONY: adr-test-probe
adr-test-probe:
	devenv shell -- go build -mod=readonly -o "$(ADR_PROBE)" ./tests/adrintent/probe

define adr_intent_suite
	@set -eu; \
	dist=$$(mktemp -d "$${TMPDIR:-/tmp}/adr-intent-package.XXXXXXXX"); \
	$(MAKE) --no-print-directory adr-intent-package ADR_INTENT_DIST="$$dist"; \
	printf 'package=%s\n' "$$dist"; \
	$(if $(1),devenv shell -- env ADR_TEST_PROBE="$(ADR_PROBE)" go run -mod=readonly ./tests/adrintent/cli "$$dist" "$(ADR_INTENT_CLAUDE)" "$(ADR_INTENT_CODEX)" $(1),:)
endef

.PHONY: adr-intent-e2e-fmt
.PHONY: adr-product-fmt adr-product-test
adr-product-fmt:
	devenv shell -- gofmt -w cmd/adr-intent internal/adrintent

adr-product-test:
	devenv shell -- go test -mod=readonly -race -count=1 ./cmd/adr-intent ./internal/adrintent

adr-intent-e2e-fmt:
	devenv shell -- gofmt -w tests/adrintent/cli

adr-intent-e2e-package:
	$(call adr_intent_suite,)

.PHONY: adr-product-preflight adr-product-live
adr-product-preflight: adr-intent-dual-package adr-test-probe
	devenv shell -- env ADR_TEST_PROBE="$(ADR_PROBE)" go run -mod=readonly ./tests/adrintent/cli "$(DP_ROOT)/native" "$(ADR_INTENT_CLAUDE)" "$(ADR_INTENT_CODEX)" direct-preflight

# 承認済み合成事例だけを実際の有料 API に各2要求。通常の製品には試験ドライバを含めない。
.PHONY: adr-product-terminal-test
adr-product-terminal-test: adr-dual-source
	python3 -B -m unittest discover -s tests/adrintent/cli -p 'test_live_terminal.py'

.PHONY: adr-product-live-openai adr-product-live-gemini
adr-product-live adr-product-live-openai adr-product-live-gemini: adr-product-terminal-test adr-product-preflight
	devenv shell -- env ADR_TEST_PROBE="$(ADR_PROBE)" go run -mod=readonly ./tests/adrintent/cli "$(DP_ROOT)/native" "$(ADR_INTENT_CLAUDE)" "$(ADR_INTENT_CODEX)" $(subst adr-product-live,direct,$@)

adr-intent-e2e-dry: adr-test-probe
	$(call adr_intent_suite,dry)

adr-intent-e2e-live-gemini: adr-test-probe
	$(call adr_intent_suite,gemini)

adr-intent-e2e-live-openai: adr-test-probe
	$(call adr_intent_suite,openai)

.PHONY: adr-intent-bridge-stopped
adr-intent-bridge-stopped:
	@result=$$(LC_ALL=C nc -vz -w 2 127.0.0.1 18795 2>&1); \
		printf '%s\n' "$$result"; \
		case "$$result" in *"Connection refused"*) exit 0 ;; *) exit 1 ;; esac
