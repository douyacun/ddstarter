# go-admin-prime

本框架是站在巨人肩膀上（[gin-adimn](https://github.com/LyricTian/gin-admin)）的，前端react实现优雅，但是GO后端API不能满足微服务化需求。

## 功能特性
- 后端框架
  - 使用字节跳动开源的 Go 微服务 [Hertz](https://www.cloudwego.io/zh/docs/hertz/) 框架，具有高易用性、高性能、高扩展性等特点，可快速构建企业级应用
  - Hertz提供了很多[中间件](https://www.cloudwego.io/zh/docs/hertz/tutorials/third-party/middleware/)（跨域、JWT、trace链路追踪、访问日志、CSRF、Casbin）等中间件，不用自己造轮子了。
  - 数据库使用GORM操作，实现自定义Logger，测试环境可打印全部sql（返回行数，执行时间），方便调试及Sql优化，开发时会把所有sql都看一遍
- API以及文档：
  - RESTful API路由，路由看起来会更优雅一点。
  - 集成 Swagger + Knife4j 提供API接口文档，页面看起来比较好看
    - Swagger 安装 `go install github.com/swaggo/swag/cmd/swag@latest`
    - [Swagger example](https://github.com/swaggo/swag/blob/master/example/basic/api/api.go)
    - Swagger 文档更新
      - `swag init`
      - `make swag`
- 安全性
  - 使用Casbin实现RBAC + API的权限控制，可满足大部分中心企业权限需求控制 
    - casbin rbac的实现方式是，把每一种 user、role、menu、api 多对多的条件平铺成一条string，启动时直接加载到内存中，所以如何很复杂的话建议使用redis优化存储
    - 权限管理还是rbac页面，已经支持增量修改casbin权限，修改后无需重启进程
  - Jwt登录认证，默认使用HS256（对称密钥）签名，极快，计算压力小适用于微服务内部（所有服务共享 Secret）。可以切换成更安全非对称密钥RS256
  - 关于日志，cli.Logger，把日志输出当作客户端使用，业务无需关心底层是zlog，还是slog实现的，
    - 如果习惯zlog只需要实现ILogger interface即可 
  - 敏感信息脱敏
    - 支持密码bcrypt脱敏和加密, 数据库存储不支持反解
    - 支持手机号、身份证、真实姓名等信息AES脱敏，数据库存储支持通过密钥获取原文


## 截图

![login.png](assert/login.png)
![rbac.png](assert/rbac.png)
## todo
- 支持LDAP接入
- 生成docker镜像 


## 前端
- [go-admin-prime](https://github.com/go-admin-prime/go_admin_prime_react)