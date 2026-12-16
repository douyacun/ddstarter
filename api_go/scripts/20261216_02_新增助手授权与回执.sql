-- 用途：为已完成 M2 的 MySQL 8+ 业务库新增助手入口授权、角色变更回执。新库执行 init_db 即可。
-- 先备份业务库，检查两个目标表均不存在。如已有同名表，先核对结构和约束，再决定是否继续。
-- 逐条执行并核验 SHOW CREATE TABLE、字段注释和唯一键。失败时停用助手，核对已建表后补执行缺失项。
-- 回退时关闭助手配置并保留表与回执，待未决任务核销后按备份恢复，不自动删表。
-- 可选助手由项目单独启用。绑定有效角色，禁用助手不改动基础菜单与兼容策略。
CREATE TABLE IF NOT EXISTS admin_agent_role (
 role_id BIGINT UNSIGNED PRIMARY KEY COMMENT '关联 admin_role.id，允许使用助手的角色'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台助手入口授权';

CREATE TABLE IF NOT EXISTS admin_agent_confirmation (
 run_id CHAR(32) PRIMARY KEY COMMENT '任务幂等键',
 actor BIGINT UNSIGNED NOT NULL COMMENT '关联 admin_user.id，操作发起人',
 approval CHAR(32) NOT NULL UNIQUE COMMENT '随机确认编号',
 digest CHAR(64) NOT NULL COMMENT '冻结内容摘要',
 payload BLOB NOT NULL COMMENT '含角色版本的完整更新请求',
 expires BIGINT NOT NULL COMMENT '确认截止时间，Unix 毫秒',
 committed TINYINT NOT NULL DEFAULT 0 COMMENT '0 等待提交，1 已与业务操作一同提交'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='角色操作确认与提交回执';
