# 桌面端开发约定

核对 `desktop_tauri/src/main.tsx` 与 `desktop_tauri/src-tauri/src/main.rs` 的命令参数。Rust 端限制文件访问范围，验证选择取消、拒绝覆盖和错误提示。按需开放 Tauri 权限。

执行 `pnpm build`，在 src-tauri 执行 `cargo test --locked`。单列各平台安装、签名和真机验证结果。

## 会员空间

核对 `desktop_tauri/src/Member.tsx` 与 `desktop_tauri/src-tauri/src/cloud.rs` 的云端调用。凭据留在原生端，核验断网、退出和换号后离线功能。

## 会员助手

在 `desktop_tauri/src/MemberResult.tsx` 只渲染 TextResult，异常回退纯文本。模型输出不得触发本地文件操作或原生命令。
