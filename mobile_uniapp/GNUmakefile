.DEFAULT_GOAL := arch-check
.PHONY: arch-check test verify install-hooks
arch-check:
	pnpm arch:check
test:
	pnpm test
verify:
	pnpm verify
install-hooks:
	@sh checks/install-hooks.sh
