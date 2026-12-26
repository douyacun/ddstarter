# 保留部署版原有默认目标，非 Docker 项目默认只做离线检查。
.DEFAULT_GOAL := arch-check
-include Makefile

.PHONY: arch-check test verify install-hooks
arch-check:
	@GOWORK=off GO111MODULE=off go test -count=1 architecture_test.go
test:
	go test -count=1 ./...
verify: arch-check
	$(MAKE) test
	go vet ./...
	go build ./...
install-hooks:
	@sh checks/install-hooks.sh
