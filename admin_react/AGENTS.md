# 管理后台开发约定

以角色编辑为例，从 `admin_react/config/routes.ts` 和 `admin_react/src/access.ts` 核对入口，再看 `admin_react/src/services/system/role.ts`、`admin_react/src/pages/system/Role/index.tsx` 和 `admin_react/src/pages/system/Role/components/SaveForm.tsx`。编辑应使用详情返回的版本。权限变化时清理旧状态，冲突时提示刷新，不自动覆盖。用 `admin_react/src/pages/system/Role/permissions.test.ts` 对照按钮授权，页面隐藏不能替代服务端鉴权。

新增、修改或审查后台和网站界面时，必须先读取 [responsive-ui](../.agents/skills/responsive-ui/SKILL.md)，同时考虑大屏和手机触控。实现后分别验证关键操作，单端改动须回归另一端，交付说明实测范围和未测项。

## 后台中英文（强制）

新增、修改或审查管理后台界面、路由和提示时，必须先读取 [i18n](../.agents/skills/i18n/SKILL.md)，同步维护简体中文与英文，禁止硬编码界面文案。运行 `pnpm i18n:check`，验证大屏和手机双向切换及输入保留。

## 架构与独立审查

遵循[本地门禁](../.codex/README.md)。未验证、未独审或 P0/P1 未清零不得提交或宣称通过。

- 开工、恢复与返修先读[后台架构](docs/architecture.md)，按 R01–R10 确认改动归属与验收范围。
- 开发按 [admin-development](../.agents/skills/admin-development/SKILL.md) 执行，每轮在后台运行 pnpm arch:check 和 pnpm i18n:check。不得扩大历史例外或放宽测试绕过失败。
- 交付前运行 pnpm verify，由独立审查者按 [admin-review](../.agents/skills/admin-review/SKILL.md) 只读复核。P0/P1 修复后重新验证并复审，分别报告功能、架构、双端与双语、独审及未验证项。

## 管理端验证

- 通过 @ddstarter/proto 按需导入共享类型和服务，不在应用内保留生成代码。
- 管理端在 `admin_react/` 执行 `pnpm tsc`、`pnpm test --runInBand` 和 `pnpm build`。

## 管理助手

在 `admin_react/src/pages/Assistant/` 用 Ant Design X 维护 Chat 和 Workspace，共用运行状态与事件去重。A2UI v0.9 仅渲染受信目录中的 RoleResult、MenuDiff、AdminQuery，未知组件或版本回退纯文本。禁止执行模型输出的 HTML、脚本或自定义动作。提交动作携带原运行和修订号，草案须独立确认。回归模式切换、过期卡片、撤权和重复点击。

从生成的系统方法注解识别只读卡片，新增普通查询不维护第二份工具名列表。工具标题、字段名称和确认提示同步维护中英文。审批沿用 Review 与 ConfirmRun，密码和验证码只在确认弹窗输入，口令加密后直达 API，禁止进入对话、日志、持久化草稿或模型。验证触屏、键盘及切换语言后的草稿保留。
