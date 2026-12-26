package main

// usage 保留各命令的调用形式，按新项目从创建到交付的顺序展示。
const usage = `DDStarter ` + version + `  ·  多端项目脚手架
用法  ddstarter <命令> [参数]

开始新项目（在项目父目录执行）
  config list|set|reset    个人默认值，详见 ddstarter config --help
  create [ID]              创建项目。省略 ID 可进入交互向导
  help create              查看所有创建参数、默认值、组合约束和示例
  常用创建参数              --name 名称  --module Go模块前缀  --targets 应用和功能
                           --platforms 移动平台  --git mono|separate|none  --deploy docker|none
                           --services shared|docker|manual|later
                           --dry-run 仅预览  --yes 直接创建
  doctor [--targets 列表]   检查模板或本地项目、工具版本和配置状态
  self upgrade|rollback    升级或回退 CLI 本身，详见 ddstarter help self
  completion bash|zsh      输出当前 Shell 的补全脚本
  version                  显示 CLI 版本，项目内还显示模板信息

开发与验证（在含 ddstarter.yaml 的项目根目录执行）
  info                     查看项目、模板摘要、应用和部署信息
  reset-password           重置本地 admin 密码并撤销旧会话
  setup                    选择本地服务、安装依赖、初始化空库，详见 ddstarter help setup
  add [目标] [--yes]          省略目标进入增补菜单，已有应用保留
  check                    检查声明、目录、模块路径及关键文件
  start [--targets 列表]    使用已配置的数据服务启动应用，详见 ddstarter help start
  dev [--targets 列表]      启动开发服务，助手需显式指定 --targets agent，多平台移动端用 --platforms 选一个
  build [--targets 列表]    构建应用，可用 --platforms 限定移动平台
  verify [--targets 列表]   按端生成并校验协议、测试和构建，--dry-run 仅预览
  gen proto [--check]      生成协议代码，--check 只比较，--against 旧协议目录检查兼容性
  gen model [--check]      读取开发库并比较模型，确认后用 --apply 摘要写回

容器与发布
  infra up|down --yes                 启停本地数据服务，默认 --env local
  docker build [--version 标签]        构建镜像，省略标签使用 local
  docker push --registry 仓库/命名空间 --version 标签 --yes
                                      构建并推送版本镜像
  deploy|rollback --env 环境 --version 标签 --yes
                                      部署或回退指定版本
  status [--env 环境]                  查看部署状态
  pack --source 目录 --output 文件      将模板打包为 ZIP

常用选项  --json 结构化输出   --verbose 展示明细   --non-interactive 禁止交互
快速预览  ddstarter create mall --module example.com/mall --targets api,admin --dry-run
创建帮助  ddstarter help create  或  ddstarter create --help`

// createUsage 同时供 help create 和 create --help 使用。展示固定版本，避免为了看帮助而读取项目或下载模板。
const createUsage = `ddstarter create [ID] [选项]  ·  在当前目录下新建独立项目

  ddstarter create                    方向键移动，空格多选，回车确认，q 取消
                                      简易终端可用编号选择，例如 1,2
  ddstarter create ID [选项]           ID 必须放在选项前，写入前默认询问确认
  ddstarter create --config 文件 [选项]  从项目声明读取配置

  菜单按 b 返回、q 取消，文本输入 :back 或 :q。确认前可查看文件清单。
  使用 ddstarter config --help 查看个人默认值。显式选项优先，--config 不合并个人配置。

项目身份
  ID                   输出目录名，例如 mall。小写字母开头，限小写字母、数字和连字符，
                       最长 63 位。目录必须不存在，即使 --yes 也不会覆盖。
  --name 名称           界面显示名称，默认同 ID。支持中文和空格，空格需加引号。
                       最多 256 字节，不含控制字符，桌面应用还需符合文件名规则。
  --module 路径前缀     选择 api 时必填。填写 Go 模块前缀，例如 example.com/mall，
                       自动追加 /api_go 或 /agent_go。外部 API 的助手默认前缀为 example.com/项目ID。
  --config 文件         读取 JSON 形式的 YAML（schemaVersion 1，最多 64 KiB）。
                       命令行的 ID 和显式项目选项覆盖对应配置，列表整体替换。
                       省略 ID 时从 project.id 读取。不能使用缩进式 YAML。

应用与功能
  --preset 预设         management 管理系统，ai AI 应用，site 企业官网，saas 应用网站，
                       app 移动应用，tool 桌面工具，all 全端，custom 自定义。
                       app 默认 weixin，all 默认三平台，可用 --platforms 修改。
                       --preset 与 --config、--targets 互斥。
  --targets 列表        默认 api,admin。英文逗号分隔，不加空格、不重复。
                       应用至少选一个，agent 是可选功能，用户端默认支持登录。
                       例 api,admin,web,mobile,desktop,agent
` + targetHelp + `

  --platforms 列表      仅选择 mobile 时必填，可多选。例 weixin,android,ios
` + platformHelp + `
  --api-url 源地址      不含 api 时必填，连接已有兼容 API。
                       例 https://api.example.org，不带路径、凭据、查询串或片段。
                       HTTP 仅允许 localhost 或 127.0.0.1，可带端口。

工程布局
  --git 模式            Git 仓库初始化方式，默认 mono。新仓使用 master，首次提交「项目初始化」
` + gitHelp + `
  --langfuse 模式       Agent 本地追踪，env 导入终端三项配置，manual 创建空配置，off 关闭并忽略终端配置
                        本机回环地址默认采集正文，LANGFUSE_TRACE_CAPTURE_INPUT=false 仅保留元数据。
  --services 模式       本机 MySQL 与 Redis，shared 共享、docker 自动分配端口、manual 自填、later 稍后配置（非交互默认）
  --deploy 模式         是否生成容器构建和部署文件，不会实际启动或发布
                       docker   包含 api、admin、web 或助手源码时默认启用
                       none     省略 Docker 文件。仅含移动端或桌面端时请省略或选 none

模板来源
  --source 来源         默认从 GitHub 获取固定模板，历史 Codeup 版本需要 SSH 读权限。
                       在模板仓根目录默认读取本地源码。也可指定本地模板目录、
                       ` + officialSource + ` 或自建 HTTPS 模板 ZIP 地址。
  --template-version 版本  默认 ` + templateVersion + `，兼容 ` + startVersion + "、" + rpcVersion + "、" + hertzVersion + "、" + configOnlyVersion + "、" + layeredVersion + "、" + previousVersion + "、" + legacyVersion + `，已有项目沿用创建时的模板。
                       显式指定版本可在维护仓选择发行版。
  --sha256 摘要         模板 ZIP 的 64 位小写十六进制 SHA-256。自建站需同时提供
                       --template-version 和 --sha256，GitHub 自动校验内置摘要。
                       使用本地目录时不要传版本和归档摘要。
  --skip-deps           创建后跳过依赖安装和协议生成，稍后执行 ddstarter setup --mode deps --yes。离线创建自动跳过。
  --offline             远程模板只用本机缓存，缺失或损坏时报错。首次联网可运行
                       ddstarter doctor --template-version ` + templateVersion + ` 预热缓存。
                       此选项不负责安装项目依赖。

执行与输出
  --dry-run             只预览文件和配置，不创建目录、不初始化 Git、不填充缓存。
                       仍需读取模板，可能联网。与 --yes 同时使用时仍只预览。
  --yes                 跳过交互和最终确认，创建项目并按锁文件安装依赖。请先提供完整参数。
  --non-interactive     禁止提问，脚本中需搭配 --yes 或 --dry-run。
  --json                标准输出返回 JSON，同时关闭交互，需搭配 --yes 或 --dry-run。
  --verbose             输出文件明细，显式指定本地模板时还会显示来源目录。
  -h, --help            显示本页，不创建项目。

示例
  # 预览 API 和管理后台，确认后将 --dry-run 换成 --yes
  ddstarter create mall --name 商城 --module example.com/mall --dry-run
  ddstarter create portal-demo --preset site --api-url https://api.example.org --dry-run
  # 只创建网站，无需 Go 模块
  ddstarter create portal --targets web --api-url https://api.example.org --git none --yes
  # 管理后台对接已有服务
  ddstarter create consoleapp --targets admin --api-url https://api.example.org --yes
  # 一个移动端项目支持微信、Android 和 iOS
  ddstarter create field --targets mobile --api-url https://api.example.org --platforms weixin,android,ios --yes
  # 创建 API、后台和助手
  ddstarter create desk --module example.com/desk --targets api,admin,agent --yes

创建后进入项目目录，阅读 README.md 和 AGENTS.md，执行 ddstarter verify --dry-run。
选择 shared 或 docker 会初始化项目空库。暂不配置时先运行 ddstarter setup，再运行 ddstarter start。不会推送 Git 远端。`

const targetHelp = `    api       Go + ConnectRPC 后端，生成 api_go/
    admin     React + Ant Design 管理后台，生成 admin_react/
    web       Next.js 网站，生成 web_nextjs/，默认支持用户登录
    mobile    uni-app + Vue 3 移动端，生成 mobile_uniapp/，需指定 --platforms
    desktop   Tauri + React 桌面工具，生成 desktop_tauri/
    agent     AI 助手，需选后台或用户端。默认生成独立 agent_go/ 源码模块，旧版按原清单交付`

const platformHelp = `    weixin    微信小程序
    android   Android 应用
    ios       iOS 应用`

const gitHelp = `    mono      所有应用和契约共用一个 Git 仓库
    separate  应用、proto、deploy 独立建仓，根目录仅作本地工作区
    none      不初始化 Git，适合已有仓库或临时验证`

var commandHelp = map[string]string{
	"start": `ddstarter start [--targets api,admin] [--platforms weixin] [--dry-run] [--verbose]
  从 10001 递增分配端口，跳过已占用端口。各服务日志写入项目 logs/，--verbose 同步显示日志。
  在项目根目录直接启动开发服务。首次请先运行 ddstarter setup。共享库和独立 Docker 库启动前按目标检查。缺库或空库时确认后初始化，默认取消。
  仅预览或非交互模式不写库。自备连接不自动建库。
  同时选择 api 和助手源码时联启 Agent，缺少 DEEPSEEK_API_KEY 时仅启动其他应用。
  --targets 只启动指定应用。移动端默认使用首个已选平台。Ctrl+C 停止应用，数据容器继续运行。
  --dry-run 只预览。仅启动应用、不准备本地数据服务请用 ddstarter dev。`,
	"reset-password": `ddstarter reset-password [--dry-run | --yes] [--json]
  在项目根目录重置本地开发库的初始管理员 admin，撤销旧会话并记录审计。默认询问确认。
  新密码保存到 .env.admin，仅终端显示一次。JSON 和重定向不输出密码。
  --dry-run 仅预览，--yes 确认执行。生产或外部连接不支持。`,
	"setup": `ddstarter setup [--mode shared|docker|manual|deps] [--targets api,admin] [--dry-run|--yes]
  终端中选择模式并确认。--yes 自动执行，首次 API 优先显式配置的共享目录，其次独立 Docker，最后手动配置。
  交互模式识别已有共享配置。自备连接默认只装依赖。
  --langfuse env|manual|off  仅 Agent。导入终端配置、自填或关闭。单独使用只创建 .env.langfuse，不操作数据库。已有文件请直接编辑。
                        本机回环地址默认采集正文，LANGFUSE_TRACE_CAPTURE_INPUT=false 仅保留元数据。
  --reconfigure  显式配合 --mode 切换服务，将本地配置备份到 .env.backup-*，不迁移库或停止原服务
  --mode shared  使用 ../infra_docker 或 DDSTARTER_INFRA_DIR，分别检查业务库和助手库。缺库重建，空库初始化，已有表只校验。
                 --targets api 或 --targets agent 单独处理一个库，--skip-deps 跳过依赖安装。重建不恢复历史数据。
  --mode docker  启动项目独立 MySQL 和 Redis，首次生成 API 配置并初始化空库
  同选 api 和 agent 时，docker 和 shared 模式共用 MySQL 实例，助手独立库和账号，指定 AGENT_DSN 时不自动建助手表。
  --mode manual  首次生成 API 私有配置，自行填写后再运行此模式验证 MySQL 和 Redis，不建表
  --mode deps    安装锁定依赖并生成所需协议。--targets 限定应用，多个用逗号分隔
  --infra        仅启动独立容器并补齐配置，可与 --init-db 同用，不与 --mode 同用
  --init-db      明确初始化目标空库，非空拒绝。单独使用时按 API 配置及环境变量连接
                 自动创建 admin，随机密码保存到 .env.admin，成功后仅在终端显示一次。自设 DDSTARTER_ADMIN_PASSWORD 不回显
  --skip-deps    跳过依赖安装，须指定服务模式、--infra 或 --init-db
  --dry-run      只预览。--json 输出结构化结果，执行需加 --yes`,
	"info":   "ddstarter info [--json]  离线显示项目、CLI、模板摘要、应用、平台和部署方式",
	"doctor": "ddstarter doctor [--targets api,admin] [--json]  项目内检查已生成文件、开发工具和配置状态。项目外检查模板，指定 --source 或 --template-version 可切换到模板检查。",
	"self": `ddstarter self upgrade --version X.Y.Z --sha256 二进制摘要 [--binary 本地文件 | --offline] --dry-run|--yes
ddstarter self rollback [--sha256 旧版二进制摘要] --dry-run|--yes
  --version  指定 CLI 正式版本，默认从 GitHub 对应标签构建
  --sha256   从可信发行清单独立核对当前平台的二进制 SHA-256，旧安装器缺少回退摘要时也要提供
  --binary   使用本地发行文件，不联网。--offline 仅使用已安装版本
  --prefix   安装前缀绝对路径，默认 ~/.local。只切换受管链接，回退使用上一次切换记录
  --dry-run  仅查看切换计划，--yes 确认，--json 输出结构化结果。不会更新项目或模板`,
	"completion": `ddstarter completion bash|zsh  输出补全脚本，不修改 Shell 配置
  Bash  source <(ddstarter completion bash)
  Zsh   autoload -Uz compinit && compinit
        source <(ddstarter completion zsh)`,
}
