FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go install github.com/bufbuild/buf/cmd/buf@v1.54.0 && \
    go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6 && \
    go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.18.1
COPY proto/ proto/
RUN buf generate proto --template proto/buf.agent.yaml --path proto/agent --path proto/common/v1/base.proto
WORKDIR /src/agent_go
COPY agent_go/go.mod agent_go/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && mkdir /empty
COPY agent_go/ .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w" -o /service .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /service /service
# 将空卷初始属主设为引擎用户，绑定宿主目录时由运维预先授权。
COPY --from=build --chown=65532:65532 /empty /files
# config、agents、skills 由项目分别只读挂载。
ENV AGENT_LISTEN=:9081 AGENT_FILES=/files AGENT_CONFIG=/config/config.yaml
EXPOSE 9081
USER 65532:65532
HEALTHCHECK --interval=10s --timeout=4s --start-period=10s CMD ["/service","healthcheck"]
ENTRYPOINT ["/service"]
