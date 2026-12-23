# Docker 打包与部署方案

M5 采用独立镜像和 Docker Compose。业务仓管理各自应用，模板仓统一维护 Agent 镜像，部署目录按项目保存版本、配置示例与网关路由。部署主机只需要 Docker 和 Compose。移动端和桌面端继续通过平台工具链发行。

## 交付边界

| 批次 | 实现和验收 |
|---|---|
| B10 | API、Agent 多阶段静态编译，管理端静态站，网站按项目选择静态或 SSR。验证镜像内容、非特权运行、启动和就绪探针 |
| B11 | 网关、可选服务、开发依赖、生产配置、显式初始化和持久化。验证入口隔离、服务发现、流式传输、依赖中断恢复与版本回退 |
| B12 | CLI 封装镜像、环境、部署状态和回滚。继续兼容原生 Compose |
| B13 | Codeup 和云效 Flow 按端测试与构建，ACR 分发多架构镜像，测试环境验收后审批生产发布 |

## 架构

单机运行一个项目的网关、业务服务与可选的独立助手。外部 HTTPS 终止在负载均衡或主机反向代理。网关按域名分流，后台同源 /api/ 保留前缀，会员站的同源请求交给 Next.js 校验来源与 Cookie，移动和桌面走业务 API 域名。只有 API 可以代表会员或管理用户向内网 Agent 发起 gRPC 请求。Agent 回调业务 API，公网不开放内部入口。

API 的 MySQL、Redis 和 Agent 专用数据库可使用独立托管服务。本地开发可通过 Compose 提供数据库和缓存。助手使用独立账号、数据库、密钥与文件卷，应用容器替换不能删除数据。继续遵守单项目单 Agent 实例的数据库锁，不做多副本写入。数据库初始化、升级、备份与恢复独立执行。

## 发布原则

各端按项目名和 Git 修订生成不可变版本，记录基础镜像摘要、应用镜像摘要、架构、配置版本及最低数据库版本。镜像不包含本机配置、令牌或开发数据库。生产按摘要拉取，先确认数据库变更兼容旧版，再依次升级引擎、API、客户端和网关。失败时恢复上一份镜像及配置清单，数据库按独立恢复计划处理。B12 和 B13 的本地实现、云效配置及待验收项见 [M5 发布与回滚](M5发布与回滚.md)。

## B10 构建镜像

CLI 1.3.0 和模板 1.2.1 已将 Dockerfile、忽略规则及选中端的部署文件纳入固定清单。创建项目默认按端选择部署配置，可用 `--deploy none` 关闭。通过 [CLI 使用说明](CLI使用说明.md)创建项目时，镜像名前缀自动取项目 ID。旧版项目保留原 CLI 和模板进行同版本增补，跨版本采用人工核对。本节命令使用项目根目录作为构建上下文。各端 Dockerfile.dockerignore 仅放行必要源码、协议和依赖锁。构建阶段用固定版本工具生成所需协议，不读取宿主机生成目录。生成项目按自己的镜像名调整，分仓时构建上下文仍为各应用目录。

~~~sh
docker build -t ddstarter-api:local -f api_go/Dockerfile .
docker build -t ddstarter-admin:local -f admin_react/Dockerfile .
docker build --target static -t ddstarter-web:local -f web_nextjs/Dockerfile .
docker build -t ddstarter-agent:local -f agent_go/Dockerfile .
~~~

会员网站需要项目配置 `web_nextjs/project.json` 中的 `member=true`。构建时改用以下命令，按实际地址设置站点源。静态和动态网站使用各自独立的发布标签，切换时更新 `WEB_IMAGE`。修改站点域名后应重建带有 canonical 地址的页面。

~~~sh
docker build --target ssr --build-arg SITE_URL=https://www.example.org \
  -t studio-web:member -f web_nextjs/Dockerfile .
~~~

| 镜像 | 构建与运行 | 探针 |
|---|---|---|
| [API](../api_go/Dockerfile) | Go 1.24.13，Scratch 仅带静态程序、CA 和公开配置样例。默认运行 server，容器监听 :8080。升级前按[旧库升级](M2使用与迁移说明.md#旧库升级)核对授权 | GET /livez 与 /readyz。就绪同时检查 MySQL、Redis，助手停机不影响结果 |
| [Agent](../agent_go/Dockerfile) | Go 1.27.5、Scratch、UID 65532。配置和技能只读挂载，附件使用独立卷 | 9081 端口用 h2c 接收同名探针，其他入口仅允许 gRPC。就绪检查专用 MySQL，实例锁连接丢失时退出重启 |
| [管理端](../admin_react/Dockerfile) | Node 24、pnpm 10.11.0 锁文件构建，Nginx 非特权运行，支持管理路由刷新 | 容器内 8080 检查首页 |
| [网站](../web_nextjs/Dockerfile) | static 使用 Nginx 提供 out 与 404.html，ssr 使用 Next.js standalone 和 .next/static，Node 用户运行 | 静态版检查入口文件，动态版访问首页。会员能力独立联调 |

基础镜像用版本和 SHA-256 固定。升级先核对镜像来源、架构和许可，再更换摘要并重跑两种架构。使用 BuildKit，Go 构建按目标架构交叉编译，Node 的平台依赖在目标平台阶段安装。容器探针使用镜像约定的端口，改变端口时同步更新探针和上游。两个 Go 容器内可直接执行 `/service healthcheck`，无需安装 Shell。

## B11 本地运行

[部署目录](../deploy/)以 `compose.yml` 提供网关，`compose.api.yml`、`compose.admin.yml`、`compose.web.yml`、`compose.agent.yml` 按端追加服务。项目只包含需要的片段。开发数据服务由 `compose.dev.yml` 和可选 `compose.agent-db.yml` 提供，`compose.local-api.yml`、`compose.local-agent.yml` 添加对应就绪顺序。纯客户端不需要数据库。

1. 复制[环境示例](../deploy/.env.example)。每个项目使用独立的 COMPOSE_PROJECT_NAME、端口和卷。按环境逐项填写，使用不同的随机值，可分别执行 `openssl rand -hex 32`。开发 Redis 密码仅用字母、数字、下划线和连字符。不要复用 JWT、服务委托密钥或数据库管理口令。示例不包含真实凭据。
2. 仅需数据库和缓存时，在 deploy 目录运行 `docker compose -f compose.dev.yml up -d --wait`。同机 Go 进程使用 127.0.0.1 和映射后的端口，默认 MySQL 13306、Redis 16379。助手库默认 13307。开发依赖端口仅绑定回环地址。运行 API、后台和网站时仍可使用原生开发命令。
3. 全栈联调按以下步骤。若没有选择 Agent，去掉 agent-db、助手建表和模型配置。仅网站或前端托管场景跳过建库。根模板示例列出全部服务，使用静态网站且会员默认关闭。生成项目按选择裁剪，`add` 后请对照最新 .env.example 合并本地 .env。

~~~sh
cd deploy
cp -n .env.example .env
chmod 600 .env
# 按上文填写 .env 后再继续
docker compose config -q
docker compose config --services
docker compose up -d --wait mysql redis agent-db
~~~

已有助手库升级至 Agent 0.6.0 前，请先按[发行说明](releases/2.2.0/README.md)备份并检查会话表。

**仅首次初始化专用新库**。为当前终端临时注入 `DDSTARTER_ADMIN_PASSWORD`，不要写入镜像或常驻容器。API 对非空库拒绝初始化。源码版使用项目内的 `agent_go/scripts/init.sql`，正式模板 1.5.0 使用发布包内的 agent-0.5.0.sql。已存在数据库按 [M3](M3后台助手使用说明.md) 和 [M4](M4多端模板使用说明.md) 对应升级流程执行，禁止重复初始化业务库。

~~~sh
docker compose run --rm --no-deps -e DDSTARTER_ADMIN_PASSWORD api init_db
unset DDSTARTER_ADMIN_PASSWORD
docker compose exec -T agent-db sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -uassistant assistant' < ../agent_go/scripts/init.sql
docker compose up -d --wait --wait-timeout 120
sh scripts/release.sh check
~~~

在 deploy 目录运行 `docker compose down` 停止服务并保留卷。不要给日常重建或回退添加 `-v`。更改项目名会切换到另一套卷。修改环境变量不会修改已初始化的数据库密码。

## 入口与隔离

| 本地默认入口 | 行为 |
|---|---|
| http://admin.localhost:18080 | 管理端静态站，/api/ 走 ADMIN_API_ORIGIN。复用外部 API 时填写可信 HTTPS 源，Nginx 校验证书 |
| http://web.localhost:18080 | 公开站或会员 SSR。SITE_URL 必须与浏览器源一致。会员站由 Next.js 处理同源 /api/，保留 Origin、HttpOnly Cookie 与 private, no-store |
| http://api.localhost:18080/api/ | 终端 API，保留路径前缀。网关不转发 /internal/，也不开放调试文档、数据库或助手监听端口 |
| http://127.0.0.1:18080/livez | 网关存活，其他未知主机请求返回 404。业务健康用 Compose 分服务检查 |

生产入口在主机反代或负载均衡终止 TLS，保留原始 Host、Origin 和路径，禁用 /api/ 的代理缓存、缓冲和自动重试。网关默认只绑定本机 127.0.0.1，外部负载均衡应通过受控的主机入口接入。域名配置仅填写主机名，SITE_URL 和外部 API 使用完整源。容器中的 localhost 指容器自身。Next.js 只对显式设置的 http://api:8080 放行 Compose 内网源。移动端、桌面端仍使用真实可达的 HTTPS 地址。

源码版运行 `ddstarter docker build --targets agent`，默认镜像名为 `项目ID-agent:local`。单独部署可用 `docker compose -f deploy/agent.compose.yml up -d --build`。模板 1.5.0 配置 v3 使用本地构建的 `ddstarter-agent:0.5.0`，正式部署改用实际发布的镜像摘要。旧镜像 0.4.0 不支持 v3。启动前执行[离线配置检查](M3后台助手使用说明.md#4-运行配置与升级)。两个 Compose 文件都将 `agent_go/` 下的 `config/`、`agents/`、`skills/` 分别只读挂载到 `/config`、`/agents`、`/skills`。仅引擎读取 DEEPSEEK_API_KEY，API 与引擎共用独立项目委托密钥。业务库、助手库、Redis、助手附件分别用 mysql_data、assistant_data、redis_data、assistant_files 卷。会员文件随业务库备份。停止写入后协调备份助手库和附件卷，恢复时核对文件与记录。只运行助手而 API 在宿主机时沿用 [独立助手编排](../deploy/agent.compose.yml)，每个助手库只部署一个引擎容器，RPC 与任务池共用进程。详见[运行约定](Agent架构与实施方案.md#进程与升级)。

## 生产发布和回退

生产使用单独的版本环境文件，权限 0600，密钥由发布环境注入。不要在 CI 输出完整的 `docker compose config`。下面是完整组合的选择方式，未选择的端从列表移除。

~~~dotenv
COMPOSE_FILE=compose.yml:compose.api.yml:compose.admin.yml:compose.web.yml:compose.agent.yml:compose.prod.yml
~~~

1. 将本地数据库片段和两份 local 片段移除，填写可访问的 MYSQL_HOST、REDIS_HOST、AGENT_DSN。单机自建数据库也应独立管理生命周期。设置 API_HOST、WEB_HOST、ADMIN_HOST、SITE_URL，保持项目名稳定。
2. 设置 NGINX_IMAGE、API_IMAGE、ADMIN_IMAGE、WEB_IMAGE、AGENT_IMAGE，全部使用可信仓库的 `仓库/名称@sha256:摘要`。准备好与目标版本相配的挂载配置，确认数据库兼容。请在干净的发布环境执行，Shell 同名变量会覆盖文件。
3. 从 deploy 目录执行以下命令。脚本只读取指定文件，先拉取全部镜像，再按 Agent、API、后台、网站、网关顺序替换已选服务，逐个等到健康。单机替换会短暂中断服务，安排维护窗口。失败后立即停止后续步骤，不自动处理数据库。

~~~sh
docker compose --env-file current.env config -q
sh scripts/release.sh deploy current.env
sh scripts/release.sh check current.env
~~~

回退前确认旧应用兼容当前数据，恢复上一版配置与 Skills，执行 `sh scripts/release.sh rollback previous.env`，再用 `check previous.env` 核验。脚本不移除额外服务，不回滚数据，不推送镜像。变更拓扑时单独处理停用的服务。发布后验证登录、换号、会员文件、助手事件续订及端到端 HTTPS，检查异常时只读取必要的脱敏日志。

[本轮验收、已知限制和后续批次](progress/2026-12-M5-history.md)
