# 移动端开发约定

从 `mobile_uniapp/src/pages.json` 核对路由和分包。Vue 3 页面共享业务状态，平台差异集中在适配层。按所选平台分别验证。

## 架构与独立审查

遵循[本地门禁](../.codex/README.md)。未验证、未独审或 P0/P1 未清零不得提交或宣称通过。

- 开工、恢复与返修先读[移动端架构](docs/architecture.md)，按 M01–M10 核对所选平台、页面归属、会话和反例。
- 开发按 [mobile-development](../.agents/skills/mobile-development/SKILL.md) 执行，每轮在移动端运行 pnpm arch:check，禁止放宽分包、权限或预算检查。
- 交付前在移动端运行 pnpm verify，由独立审查者按 [mobile-review](../.agents/skills/mobile-review/SKILL.md) 只读复核。P0/P1 修复后重跑原场景及完整门禁并复审，注明各平台实测和未测项。

## 微信小程序

执行 `pnpm build:weixin`，检查主包 2 MB 预算、分包和按需加载。在开发者工具复核授权与真机体积。

## Android

执行 `pnpm build:android`，分别记录资源编译、签名安装、权限和返回键行为。

## iOS

执行 `pnpm build:ios`，分别记录资源编译、签名安装、安全区和前后台恢复。

## 会员空间

会员端仅以 import type 引入 @ddstarter/proto/mobile，禁止把完整 Protobuf 运行时打入小程序。

参考 `mobile_uniapp/src/account/index.vue`，回归弱网、前后台切换、退出及换号，避免缓存串号。

## 会员助手

在 `mobile_uniapp/src/assistant/` 仅展示会员文本和 TextResult。校验会话归属，重连去重，不支持的卡片回退纯文本。
