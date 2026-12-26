# @PROJECT@ 单机部署

每个应用用一份 Compose 和一个独立版本。只需在开发机运行 Make，服务器无需 DDStarter、源码、Go、Node.js 或私有镜像仓库。这里的目录只服务当前项目。已有整套 deploy/ 和独立部署请二选一，切换前先备份并安排数据迁移。

## 首次初始化

开发机准备 Bash、Make、Docker Buildx、ssh、rsync、gzip、sha256sum 或 shasum，确保 Docker 能构建目标 Linux 平台。服务器需要 Linux amd64 或 arm64、Bash、rsync、常用 GNU 工具、Docker 和支持 up --wait 的 Compose v2。SSH 用户需要 Docker 与目标目录写权限。脚本不执行 sudo。使用已有 SSH 别名和已核实的主机密钥。

在本目录执行以下任意一条，server 替换成 SSH 别名。

~~~sh
bash init.sh server
bash init.sh server --dir /opt/@PROJECT@
~~~

- 默认目录为 /data/@PROJECT@，可用无空格绝对路径。非空目录只接受本项目初始化过的目录。每个 Docker 主机上的项目名应唯一。
- 初始化显示磁盘和内存，核实资源能容纳数据库、应用和三份压缩包。按提示设置回环端口。启用助手时输入模型密钥或在本地设置 DEEPSEEK_API_KEY，密钥通过标准输入传给服务器。
- 本机 .env 只记录主机、目录和架构，不提交。服务器各服务 .env 独立保存运行密钥。备份这些文件和数据。再次执行沿用原配置，已有脚本不同需人工核对。请勿用本地开发配置覆盖服务器。
- 按项目创建 @PROJECT@-network、MySQL 和 Redis。业务库 app 与助手库 assistant 隔离账号。仅空助手库导入 agent_go/scripts/init.sql。外接 API 的助手需在对端设置相同项目和委托密钥，并确保双方内网可达。
- 只首次部署 API 时按提示输入 yes 确认初始化空库。admin 初始密码见服务器 api/initial-admin，登录修改后删除。非空库不运行 init_db。初始化中断且库已有表时先排查，不自动修复或执行升级 SQL。

## 独立发布

回到项目根目录，按实际生成的应用执行。首次建议先 API，再助手和界面。在对应目录直接执行 make deploy 即可。

~~~sh
make -C api_go preview
make -C api_go deploy
make -C agent_go deploy
make -C admin_react deploy
make -C web_nextjs deploy
~~~

| 命令 | 用途 |
| --- | --- |
| make preview | 离线显示目标、路径和平台 |
| make build | 仅构建镜像，未初始化时默认 linux/amd64 |
| make deploy | 构建工作树、压缩、上传、校验、切换并等待健康检查 |
| make status / make logs | 查看容器状态或跟踪最近日志 |
| make restart | 重启本服务，不重新构建 |
| make rollback | 回到本服务上一成功版本 |

镜像按 UTC 时间、提交号和进程号命名。releases 中保存来源版本、校验清单、镜像和助手配置。未提交修改会标记 dirty。助手文件卷独立持久化。服务器可在服务目录直接执行 docker compose ps。API、Admin、Web 默认分别监听本机 18080、18081、18082，助手和数据库不映射到宿主机。Web 上线前在服务器 web/.env 设置 SITE_URL。

同域后台的 Nginx 示例，放入已有 HTTPS server 块。外接 API 或修改端口时调整 upstream。不要将内部委托路径代理到公网。

~~~nginx
location /api/ {
    proxy_pass http://127.0.0.1:18080;
    proxy_http_version 1.1;
    proxy_buffering off;
    proxy_read_timeout 150s;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
}
location /internal/ { return 404; }
location / { proxy_pass http://127.0.0.1:18081; }
~~~

单实例重建会短暂停服。切换失败时尝试恢复上个健康版本并重新验证，首次失败无旧版可恢复。只保留三个成功版本。失败包可在排障后单独清理。回滚不改库、附件或运行密钥。SSH 中断或回滚失败时，先比对 docker compose ps -a、current-image、.env 的 REVISION 和容器实际镜像，确认没有部署进程后再处理遗留锁。数据库升级和备份由运维单独执行。
