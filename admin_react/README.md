# DDStarter 管理后台

使用 Node 24、pnpm 10 和本项目的 pnpm-lock.yaml。执行 `pnpm install --frozen-lockfile`，再运行 `pnpm dev`。先按 [后端使用说明](../docs/后端模板使用说明.md) 启动 API。

默认开发代理指向本机 8080 端口。可用 `DDSTARTER_API_URL` 覆盖，生产由[同源网关](../docs/Docker打包与部署方案.md)转发。可选助手见 [M3 使用说明](../docs/M3后台助手使用说明.md)。
