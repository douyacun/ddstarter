.DEFAULT_GOAL := arch-check
-include Makefile

.PHONY: arch-check config-check test verify install-hooks
arch-check:
	@GO111MODULE=off GOWORK=off go test -count=1 architecture_test.go
config-check:
	go test -count=1 -run '^TestProjectConfiguration$$' ./internal/config
test:
	go test -count=1 ./...
verify: arch-check
	$(MAKE) test
	go vet ./...
	go build ./...
install-hooks:
	@sh checks/install-hooks.sh
