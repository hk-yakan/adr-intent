# 有料 API と本人のキーチェーンを使わない検査。
FORMAT_PATHS := cmd internal tests/adrintent
GOFMT ?= gofmt
GITLEAKS ?= gitleaks

.PHONY: verify-commit verify-push verify-installers verify-hooks verify-history verify-checkout
verify-installers:
	cd scripts && shasum -a 256 -c "$(PROJECT_ROOT)/tests/adrintent/dual/installer.sha256"
	bash -n scripts/install.sh
	bash -n scripts/adr-intent.sh
	bash -n scripts/adr-secretspec.sh
	python3 -I tests/adrintent/dual/test_download.py

.PHONY: verify-ignore
verify-ignore:
	@set -eu; for path in .env .env.local secretspec.local.toml .claude/settings.local.json .codex/config.toml history.json evaluation/sample.go dist/bin/adr-intent results/log.json; do \
		git check-ignore --quiet --no-index -- "$$path" || { echo "除外漏れ $$path"; exit 1; }; \
	done; \
	for path in .envrc .env.example .claude-plugin/plugin.json go.sum devenv.lock secretspec.toml scripts/install.sh scripts/installer.pyz; do \
		if git check-ignore --quiet --no-index -- "$$path"; then echo "除外対象外 $$path"; exit 1; else test "$$?" = 1; fi; \
	done

verify-commit: verify-installers verify-ignore
	git diff --cached --check
	$(GITLEAKS) git --staged --redact --no-banner .
	@set -eu; files=$$($(GOFMT) -l $(FORMAT_PATHS)); \
	if [ -n "$$files" ]; then printf 'gofmt 未適用\n%s\n' "$$files" >&2; exit 1; fi

# HEAD の製品ソースだけを一時ディレクトリに取り出す。
.PHONY: verify-source
verify-checkout:
	# 公開ファイルの一覧も検査対象と同じコミットから取得する。
	ADR_DOWNLOAD_CACHE="$(DP_ROOT)/downloads" devenv shell -- bash -o pipefail -c \
		'git show HEAD:tests/adrintent/check_source.py | python3 -I - "$(MAKE)"'

verify-source: verify-installers vet test adr-product-terminal-test adr-dual-source-stage

verify-history:
	$(GITLEAKS) git --log-opts=HEAD --redact --no-banner .

verify-push: verify-commit verify-history vet test adr-product-terminal-test adr-dual-source-stage verify-checkout

.PHONY: verify-rejection
verify-rejection:
	@set -eu; scratch=$$(mktemp -d); \
	printf 'package sample\nfunc sample( ){ }\n' > "$$scratch/reject.go"; \
	if $(MAKE) --no-print-directory verify-commit FORMAT_PATHS="$$scratch" > "$$scratch/result" 2>&1; then \
		echo "未整形の Go ファイルを検出できませんでした" >&2; exit 1; \
	fi; grep -F "gofmt 未適用" "$$scratch/result" >/dev/null; echo "未整形の Go ファイルを拒否しました"

verify-hooks:
	devenv shell -- $(MAKE) --no-print-directory verify-rejection
	devenv shell -- prek run --all-files --hook-stage pre-commit
	devenv shell -- prek run --all-files --hook-stage pre-push

.PHONY: test vet fmt
test:
	devenv shell -- go test -mod=readonly -race -count=1 ./...

fmt:
	devenv shell -- gofmt -w cmd internal tests/adrintent

vet:
	devenv shell -- go vet -mod=readonly ./...
	devenv shell -- sh -c 'out=$$(gofmt -l cmd internal tests/adrintent); if [ -n "$$out" ]; then echo "gofmt 未適用: $$out"; exit 1; fi'

.PHONY: check-diff
check-diff:
	git diff --check
	git diff --cached --check
