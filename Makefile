PROJECT_ROOT := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
.DEFAULT_GOAL := help

include make/adr-intent.mk
include make/quality.mk
ifneq ($(wildcard evaluation/make/openjev.mk),)
include evaluation/make/openjev.mk evaluation/make/litellm.mk
endif

.PHONY: help
help:
	@echo "ADR 合意検証"
	@echo "  make adr-source-stage        3 ホストの導入内容と合成判定を検査"
	@echo "  make adr-intent-e2e-dry      合成会話で Claude Code と Codex の起票を検証"
	@echo "  make adr-product-preflight   送信前に合成要求を照合（送信なし）"
	@echo "  make adr-product-live        承認済み合成事例を送信（従量課金）"
	@echo "  make verify-hooks            コミット・プッシュの検査を実行"
	@echo "  make verify-push             静的検査、テスト、組み立てを実行"
	@echo "  make verify-checkout         一時ディレクトリでソース導入を検査"
ifneq ($(wildcard evaluation/make/openjev.mk),)
	@echo "  make help-openjev / help-litellm   評価環境のコマンド"
endif
