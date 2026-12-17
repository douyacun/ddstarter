package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// usage 保留各命令的调用形式，按新项目从创建到交付的顺序展示。
const usage = `DDStarter ` + version + `  ·  多端项目脚手架
用法  ddstarter <命令> [参数]

开始新项目（在项目父目录执行）
  create [ID]              创建项目。省略 ID 可进入交互向导
  help create              查看所有创建参数、默认值、组合约束和示例
  常用创建参数              --name 名称  --module Go模块前缀  --targets 应用和功能
                           --platforms 移动平台  --git mono|separate|none  --deploy docker|none
                           --dry-run 仅预览  --yes 直接创建
  doctor [--targets 列表]   检查模板及选中应用的开发工具
  version                  显示 CLI 版本，项目内还显示模板信息

开发与验证（在含 ddstarter.yaml 的项目根目录执行）
  add 目标 [--yes]          增补应用或功能，移动端另传 --platforms
  check                    检查声明、目录、模块路径及关键文件
  dev [--targets 列表]      启动开发服务，多平台移动端用 --platforms 选一个
  build [--targets 列表]    构建应用，可用 --platforms 限定移动平台
  verify [--targets 列表]   按端校验协议、测试和构建，--dry-run 仅预览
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

  ddstarter create                    在终端逐步选择，回车接受方括号中的默认值
  ddstarter create ID [选项]           ID 必须放在选项前，写入前默认询问确认
  ddstarter create --config 文件 [选项]  从项目声明读取配置

项目身份
  ID                   输出目录名，例如 mall。小写字母开头，限小写字母、数字和连字符，
                       最长 63 位。目录必须不存在，即使 --yes 也不会覆盖。
  --name 名称           界面显示名称，默认同 ID。支持中文和空格，空格需加引号。
                       最多 256 字节，不含控制字符，桌面应用还需符合文件名规则。
  --module 路径前缀     选择 api 时必填。填写 Go 模块前缀，例如 example.com/mall，
                       生成的模块为 example.com/mall/api_go。不要再追加 /api_go。
  --config 文件         读取 JSON 形式的 YAML（schemaVersion 1，最多 64 KiB）。
                       命令行的 ID 和显式项目选项覆盖对应配置，列表整体替换。
                       省略 ID 时从 project.id 读取。不能使用缩进式 YAML。

应用与功能
  --targets 列表        默认 api,admin。英文逗号分隔，不加空格、不重复。
                       应用至少选一个，member 和 agent 是附加功能。
                       例 api,admin,web,mobile,desktop,member,agent
` + targetHelp + `

  --platforms 列表      仅选择 mobile 时必填，可多选。例 weixin,android,ios
` + platformHelp + `
  --api-url 源地址      不含 api 但选择 admin 或 member 时必填，连接已有兼容 API。
                       例 https://api.example.org，不带路径、凭据、查询串或片段。
                       HTTP 仅允许 localhost 或 127.0.0.1，可带端口。

工程布局
  --git 模式            Git 仓库初始化方式，默认 mono
` + gitHelp + `
  --deploy 模式         是否生成容器构建和部署文件，不会实际启动或发布
                       docker   包含 api、admin 或 web 时默认启用
                       none     省略 Docker 文件。只有移动端或桌面端时请省略或选 none

模板来源
  --source 来源         默认从 Codeup 获取固定模板，首次下载需要 SSH 读权限。
                       在模板仓根目录默认读取本地源码。也可指定本地模板目录、
                       ` + codeupSource + ` 或自建 HTTPS 模板 ZIP 地址。
  --template-version 版本  当前支持 ` + templateVersion + `，指模板版本，和 CLI 版本分别管理。
                       显式指定版本可在维护仓选择发行版。
  --sha256 摘要         模板 ZIP 的 64 位小写十六进制 SHA-256。自建站需同时提供
                       --template-version 和 --sha256，Codeup 自动校验内置摘要。
                       使用本地目录时不要传版本和归档摘要。
  --offline             远程模板只用本机缓存，缺失或损坏时报错。首次联网可运行
                       ddstarter doctor --template-version ` + templateVersion + ` 预热缓存。
                       此选项不负责安装项目依赖。

执行与输出
  --dry-run             只预览文件和配置，不创建目录、不初始化 Git、不填充缓存。
                       仍需读取模板，可能联网。与 --yes 同时使用时仍只预览。
  --yes                 跳过交互和最终确认，校验通过后直接创建。请先提供完整参数。
  --non-interactive     禁止提问，脚本中需搭配 --yes 或 --dry-run。
  --json                标准输出返回 JSON，同时关闭交互，需搭配 --yes 或 --dry-run。
  --verbose             输出文件明细，显式指定本地模板时还会显示来源目录。
  -h, --help            显示本页，不创建项目。

示例
  # 预览 API 和管理后台，确认后将 --dry-run 换成 --yes
  ddstarter create mall --name 商城 --module example.com/mall --dry-run
  # 只创建网站，无需 Go 模块
  ddstarter create portal --targets web --git none --yes
  # 管理后台对接已有服务
  ddstarter create consoleapp --targets admin --api-url https://api.example.org --yes
  # 一个移动端项目支持微信、Android 和 iOS
  ddstarter create field --targets mobile --platforms weixin,android,ios --yes
  # 创建 API、后台和助手配置
  ddstarter create desk --module example.com/desk --targets api,admin,agent --yes

创建后进入项目目录，阅读 README.md 和 AGENTS.md，执行 ddstarter verify --dry-run。
创建只生成源码及配置，不会安装依赖、初始化数据库或推送 Git 远端。`

const targetHelp = `    api       Go + ConnectRPC 后端，生成 api_go/
    admin     React + Ant Design 管理后台，生成 admin_react/
    web       Next.js 网站，生成 web_nextjs/，默认静态，选 member 后启用会员模式
    mobile    uni-app + Vue 3 移动端，生成 mobile_uniapp/，需指定 --platforms
    desktop   Tauri + React 桌面工具，生成 desktop_tauri/
    member    为 API 或用户端启用会员能力，需选 api、web、mobile、desktop 中至少一个
    agent     AI 助手，需选 admin 或 member。选 api 时生成 agent/ 配置，引擎独立部署`

const platformHelp = `    weixin    微信小程序
    android   Android 应用
    ios       iOS 应用`

const gitHelp = `    mono      所有应用和契约共用一个 Git 仓库
    separate  各应用独立建仓，根目录管理项目声明、契约与部署配置
    none      不初始化 Git，适合已有仓库或临时验证`

// createWizard 按已选应用询问相关参数。显式传入的值作为默认值，空输入不会覆盖用户选择。
func createWizard(in *bufio.Reader, o *options, c *config) {
	fmt.Fprintln(os.Stderr, "创建项目 · 回车接受默认值，完整选项见 ddstarter help create")
	o.source = ask(in, "模板来源（codeup://ddstarter、本地目录或已指定版本与摘要的 HTTPS 地址）", defaultSource(*o, *c))
	c.Project.ID = ask(in, "项目 ID（新目录名，小写字母开头，限小写字母、数字和连字符，最多 63 位）", "")
	if c.Project.Name == "" {
		c.Project.Name = c.Project.ID
	}
	c.Project.Name = ask(in, "显示名称（可用中文）", c.Project.Name)
	fmt.Fprintln(os.Stderr, targetHelp)
	c.Targets = strings.Split(ask(in, "应用和功能（英文逗号分隔）", strings.Join(c.Targets, ",")), ",")
	if has(*c, "api") {
		if c.Project.Module == "" {
			c.Project.Module = "example.com/" + c.Project.ID
		}
		c.Project.Module = ask(in, "Go 模块前缀（自动追加 /api_go）", c.Project.Module)
	} else if has(*c, "member") || has(*c, "admin") {
		o.apiURL = ask(in, "已有 API 源地址（例如 https://api.example.org）", o.apiURL)
	}
	if has(*c, "mobile") {
		fmt.Fprintln(os.Stderr, platformHelp)
		if o.platforms == "" {
			o.platforms = "weixin"
		}
		o.platforms = ask(in, "移动平台（英文逗号分隔）", o.platforms)
	}
	fmt.Fprintln(os.Stderr, gitHelp)
	c.Git = ask(in, "Git 布局", c.Git)
	if has(*c, "api") || has(*c, "admin") || has(*c, "web") {
		// 保留自动模式的空值，避免仅查看向导就改变默认项目声明。
		value := c.Deploy
		if value == "" {
			value = "docker"
		}
		if selected := ask(in, "部署配置（docker 生成容器文件，none 跳过）", value); selected != value {
			c.Deploy = selected
		}
	}
}
