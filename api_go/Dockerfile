FROM --platform=$BUILDPLATFORM golang:1.24.13@sha256:d2d2bc1c84f7e60d7d2438a3836ae7d0c847f4888464e7ec9ba3a1339a1ee804 AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go install github.com/bufbuild/buf/cmd/buf@v1.54.0 && \
    go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6 && \
    go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.18.1
COPY proto/ proto/
RUN buf generate proto --template proto/buf.gen.yaml
WORKDIR /src/api_go
COPY api_go/go.mod api_go/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && mkdir -p /empty/goimports
COPY api_go/ .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w" -o /service .

FROM scratch
# 模型生成库初始化时检查此目录，预置空目录可保持运行容器只读。
ENV XDG_CACHE_HOME=/cache
COPY --from=build /empty /cache
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /service /service
COPY api_go/config/config.example.yml /config/config.example.yml
ENV DDSTARTER_SERVER_ADDR=:8080 DDSTARTER_ENV=prod DDSTARTER_LOG_LEVEL=info
EXPOSE 8080
USER 65532:65532
HEALTHCHECK --interval=10s --timeout=4s --start-period=10s CMD ["/service","healthcheck"]
ENTRYPOINT ["/service"]
CMD ["server"]
