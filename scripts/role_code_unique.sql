-- 仅供存量库升级，先核对查询结果。若有重复编码，请业务确认并处理后再执行 ALTER。
-- 不自动删除或合并旧角色。新安装已包含此约束，无需重复执行。
SELECT code, COUNT(*) AS role_count FROM admin_role
WHERE status >= 0 GROUP BY code HAVING COUNT(*) > 1;

ALTER TABLE admin_role
  ADD COLUMN active_code varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci
    GENERATED ALWAYS AS (CASE WHEN status >= 0 THEN code ELSE NULL END) VIRTUAL,
  ADD UNIQUE KEY uk_admin_role_active_code (active_code);
