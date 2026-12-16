# DDStarter API

从 [后端模板使用说明](../docs/后端模板使用说明.md) 开始。新项目使用 ConnectRPC 和 RBAC，既有项目升级前请阅读 [权限与数据库迁移](../docs/M2使用与迁移说明.md)。请勿对已有库执行初始化。

接口定义位于 [proto](../proto)。开发环境可用 Scalar 与 Knife4j 查看兼容 HTTP 接口。生产环境关闭这两个入口。助手引擎独立运行，详见 [后台助手使用说明](../docs/M3后台助手使用说明.md)。

## 历史界面参考

#### 登录页面

![login.png](assert/login.png)



#### 权限管理页面

![rbac.png](assert/rbac.png)

Scalar 接口文档

![scalar.png](assert/scalar.png)

knife4j接口文档

![knife4j.png](assert/knife4j.png)
