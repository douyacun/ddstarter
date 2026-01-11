# go-admin-prime

本框架是（[gin-adimn](https://github.com/LyricTian/gin-admin)）前端二次开发的，前端react实现优雅，但是GO后端API不能满足实际需求。

## 功能特性

### 后端框架

- 使用字节跳动开源的 Go 微服务 [Hertz](https://www.cloudwego.io/zh/docs/hertz/) 框架，具有高易用性、高性能、高扩展性等特点，可快速构建企业级应用
- Hertz提供了很多[中间件](https://www.cloudwego.io/zh/docs/hertz/tutorials/third-party/middleware/)（跨域、JWT、trace链路追踪、访问日志、CSRF、Casbin）等中间件，不用自己造轮子了。
- 数据库使用GORM操作，使用 [gorm gen](https://github.com/go-gorm/gen?tab=readme-ov-file) 自动生成model和数据库保持一致，无需改动
  - `command/gen_model.go` 文件中指定表名
  - `go run main.go gen_model` 会将指定的表生成model，不要自己改动，重新运行会覆盖
  - gen_model 会生成一些query，本框架没用到就没有提交到代码仓库中，query会有一些0值判断的问题，如果使用query需要注意下，防止每次读全表


###  接口文档：

- RESTful API路由，路由看起来会更优雅一点。

- 集成 Swagger提供API接口文档
  - Swagger 安装 `go install github.com/swaggo/swag/cmd/swag@latest`
  - swagger官方提供的一些写法案例，[Swagger example](https://github.com/swaggo/swag/blob/master/example/basic/api/api.go)
  - Swagger 文档更新，提供了
    - `swag init`
    - 也可以 `make swag`，一样的命令
  
- swagger ui
  
  - ui接入原理：
  
    - 核心路由：`swagger/doc.json` ，这是数据
  
  - 默认库。这里他们的[live demo](https://petstore.swagger.io/)
  
    - 比较难用，就没有打开，如果需要的话，可以将取消注释：
  
      ```
      //swagger 默认UI
      //route.GET("/swagger/doc.json", adaptor.HertzHandler(httpSwagger.WrapHandler))
      ```
  
  - 其他[官方库](https://github.com/swagger-api/swagger-ui/tree/master/dist)
  
  - scalar
  
    - 官方有提供[CDN地址](https://cdn.jsdelivr.net/npm/@scalar/api-reference) , 对外开放建议替换成国内的CDN，并将代码ScalarDoc函数中的CDN替换
  
  - Knife4j 
    - 文档地址：[https://github.com/xiaoymin/knife4j](https://github.com/xiaoymin/knife4j)
    - 没有提供go的接入文档，需要自己打包，已经打包一份好放到 `swagger-ui/Knife4j` 下面，可以直接使用
    - 如何打包问题
      - 只需要Knife4j的UI页面
      - 修改 `knife4j-vue3/src/layout/BasicLayout.vue` 文件中 `initKnife4jFront` 函数中的`url:/services.json` 为 `Knife4j/service.json`
        - go后端提供的路由是 `Knife4j/services.json`, 也可以把 go后端路由的 `Knife4j/services.json` 改成 `services.json`, 接口要一致
      - 打包命令：`npm run build:Knife4jFront`
      - 将打包出来的dist下面的文件复制到 `swagger-ui/Knife4j` 下
    
  - 下面是Gemini给出的对比结果：
  
    | **维度**        | **Scalar (2025/2026 流行方案)**                     | **Knife4j (经典国产方案)**                     |
    | :-------------- | --------------------------------------------------- | ---------------------------------------------- |
    | **设计布局**    | **现代三栏式**（左导航/中详情/右代码）。            | **经典两栏式**（左侧树状菜单），支持多页签。   |
    | **视觉风格**    | **极高**。磨砂玻璃质感、极致动画、支持多主题。      | **稳重**。标准 Ant Design 风格，符合国内习惯。 |
    | **Go 集成成本** | **极低**。一行 CDN 代码渲染，不占项目体积。         | **较高**。包装库已失效，需手动管理静态资源。   |
    | **搜索体验**    | **IDE 级**。支持 `Cmd/Ctrl + K` 全局闪电搜索。      | **传统级**。基于菜单标题的关键词搜索。         |
    | **代码片段**    | **极其强大**。生成 30+ 种请求示例（含 Go/Native）。 | **基础**。提供 cURL 和简易请求示例。           |
    | **调试测试**    | 现代化调试器，环境管理功能强。                      | 调试面板丰富，支持**参数缓存**。               |
    | **离线导出**    | 较弱。主要针对在线展示。                            | **极强**。支持导出 **Word / PDF / Markdown**。 |
    | **响应式适配**  | **完美**。在手机和 Tablet 上阅读体验极佳。          | **较差**。主要适配 PC，移动端布局易错位。      |
    | **生态背景**    | 全球化开源，OpenAPI 官方社区推荐。                  | 国内开发者维护，深受 Java/Spring 圈喜爱。      |

### 安全性

- 使用Casbin实现RBAC + API的权限控制，可满足大部分中心企业权限需求控制 
  - casbin rbac的实现方式是，把每一种 user、role、menu、api 多对多的条件平铺成一条string，启动时直接加载到内存中，所以如何很复杂的话建议使用redis优化存储
  - 权限管理还是rbac页面，已经支持增量修改casbin权限，修改后无需重启进程
- Jwt登录认证，默认使用HS256（对称密钥）签名，极快，计算压力小适用于微服务内部（所有服务共享 Secret）。可以切换成更安全非对称密钥RS256
- 敏感信息脱敏
  - 支持密码bcrypt脱敏和加密, 数据库存储不支持反解
  - 支持手机号、身份证、邮箱、真实姓名等信息AES脱敏，数据库存储支持通过密钥获取原文
    - 敏感信息是需要从数据上进行物理隔离（单独的服务和数据库），业务存储uuid+脱敏数据（加星的数据）
    - 框架只提供了脱敏函数

## 日志

- 关于日志，cli.Logger，把日志输出当作客户端使用，业务无需关心底层是zlog，还是slog实现的，
  - 如果习惯zlog只需要实现ILogger interface即可 
- gorm 打印sql，实现自定义Logger（`cli.gorm_logger.go`），测试环境可打印全部sql（返回行数，执行时间），方便调试及Sql优化

## 截图

#### 登录页面

![login.png](assert/login.png)



#### 权限管理页面

![rbac.png](assert/rbac.png)

Scalar 接口文档

![scalar.png](assert/scalar.png)



# 目录结构

```
├── Makefile.md
├── assert
│   ├── login.png
│   ├── rbac.png
│   └── scalar.png
├── command   																		（命令行工具）
│   ├── before.go
│   ├── gen_model.go
│   └── server.go
├── config																				（配置）
│   ├── config.go
│   ├── config.yml
│   └── rbac_model.conf
├── docs																					（swagger文档目录）
│   ├── docs.go
│   ├── swagger.json
│   └── swagger.yaml
├── go.mod
├── go.sum
├── idl
├── internal
│   ├── cli																				（实例化的客户端）
│   │   ├── gorm_logger.go
│   │   ├── logger.go
│   │   ├── mysql.go
│   │   └── redis.go
│   ├── dao																				（dao层，数据访问对象，基本就是sql）
│   │   ├── admin_menu.go
│   │   ├── admin_menu_resource.go
│   │   ├── admin_role.go
│   │   ├── admin_role_menu.go
│   │   ├── admin_user.go
│   │   ├── admin_user_login_log.go
│   │   └── admin_user_role.go
│   ├── entity																		（entity实体层，数据结构）
│   │   ├── admin_menu.go
│   │   ├── admin_menu_test.go
│   │   ├── admin_role.go
│   │   ├── admin_role_menu.go
│   │   ├── admin_user.go
│   │   ├── admin_user_role.go
│   │   └── login.go
│   ├── handler																		（路由处理函数）
│   │   ├── current.go														（当前登录用户）
│   │   ├── login.go															（登录处理逻辑）
│   │   ├── rbac.go																（权限处理逻辑）
│   │   └── swagger.go														（接口文档逻辑）
│   ├── middleware																（中间件）
│   │   ├── casbin.go															（API权限验证）
│   │   └── jwt.go																（JWT登录权限验证）
│   ├── model																			（gorm gen生成，不负责对外数据）
│   │   ├── admin_menu.gen.go
│   │   ├── admin_menu_resource.gen.go
│   │   ├── admin_role.gen.go
│   │   ├── admin_role_menu.gen.go
│   │   ├── admin_user.gen.go
│   │   ├── admin_user_login_log.gen.go
│   │   └── admin_user_role.gen.go			
│   ├── query																			（gorm gen生成，已忽略提交）
│   ├── router.go																	（路由）
│   └── utils
│       ├── resp.go																（基础响应）
│       └── sensitive															（脱敏函数）
│           ├── aes.go														（AES脱敏）
│           ├── aes_test.go
│           ├── bcrypt.go													（bcrypt脱敏，密码）
│           ├── bcrypt_test.go
│           └── interface.go											
├── main.go																				（入口文件）
├── readme.md
├── scripts
│   └── mysql_bak.sh
└── swagger-ui
    └── Knife4j
        ├── doc.html
        ├── favicon.ico
        ├── ...

```

## todo

- 支持LDAP接入
- 生成docker镜像 
- 操作日志


## 前端
- [go-admin-prime](https://github.com/go-admin-prime/go_admin_prime_react)