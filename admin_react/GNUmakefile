.DEFAULT_GOAL := arch-check
-include Makefile

.PHONY: arch-check test verify install-hooks
arch-check:
	pnpm arch:check
test:
	pnpm test --runInBand
verify:
	pnpm verify
install-hooks:
	@sh checks/install-hooks.sh
