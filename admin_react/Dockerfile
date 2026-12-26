FROM --platform=$BUILDPLATFORM golang:1.24.13@sha256:d2d2bc1c84f7e60d7d2438a3836ae7d0c847f4888464e7ec9ba3a1339a1ee804 AS buf
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go install github.com/bufbuild/buf/cmd/buf@v1.54.0
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1 HUSKY=0
RUN npm install -g pnpm@10.11.0
COPY --from=buf /go/bin/buf /usr/local/bin/buf
COPY pnpm-workspace.yaml ./
COPY proto/package.json proto/pnpm-lock.yaml proto/
WORKDIR /app/admin_react
COPY admin_react/package.json admin_react/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/pnpm/store pnpm install --frozen-lockfile --ignore-scripts --store-dir=/pnpm/store
COPY proto/ /app/proto/
RUN cd /app && PATH="/app/admin_react/node_modules/.bin:$PATH" buf generate proto --template proto/buf.web.yaml --path proto/agent --path proto/system --path proto/common
COPY admin_react/ .
RUN pnpm exec max setup && pnpm build

FROM nginx:1.30-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce AS static
# 独立运行也允许非特权用户建立 PID 文件和缓存。
RUN sed -i 's@/run/nginx.pid@/tmp/nginx.pid@' /etc/nginx/nginx.conf && chown nginx:nginx /var/cache/nginx
COPY admin_react/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/admin_react/dist/ /usr/share/nginx/html/
USER nginx
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s CMD ["wget","-q","-O","/dev/null","http://127.0.0.1:8080/readyz"]
ENTRYPOINT ["nginx","-g","daemon off;"]
