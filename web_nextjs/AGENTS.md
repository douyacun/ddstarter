# 网站开发约定

从 `web_nextjs/project.json` 核对模式。修改路由源文件，避免直接修改构建准备的产物。用 Next.js、Tailwind 和已有 UI 组件，执行 `pnpm check` 与 `pnpm build`。

新增、修改或审查后台和网站界面时，必须先读取 [responsive-ui](../.agents/skills/responsive-ui/SKILL.md)，同时考虑大屏和手机触控。实现后分别验证关键操作，单端改动须回归另一端，交付说明实测范围和未测项。

## 静态站点

静态导出保持可独立托管，避免引入登录接口和服务端运行依赖。

## 会员空间

会员网站从 @ddstarter/proto 按需引入会员与助手契约，禁止引入后台协议。

在 `web_nextjs/lib/backend.ts` 核对服务端身份转发，按用户隔离缓存。验证刷新、退出和切换账号，禁止把凭据传给客户端组件。

## 会员助手

仅在 `web_nextjs/components/MemberResult.tsx` 渲染已支持的 TextResult。未知版本回退纯文本，避免注入 HTML 或绑定管理动作。
