-- DDStarter M2 存量库升级，MySQL 8+。新库直接使用 init.sql。
-- 先完成角色唯一编码及权限迁移，备份整库，停写，核对 SHOW CREATE TABLE 与 M2 基线一致。
-- 尤其核对自定义列、生成表达式、排序规则和历史时区。脚本不换算已存时间，不合并历史记录。
-- 使用有创建例程权限的 mysql 客户端，选择目标库后执行，不使用 --force。
-- DDL 隐式提交。中断后先核对已完成的表，排除错误可重跑。需要回退时停写并恢复备份。
-- 核验末尾检查应返回 0 条缺注释记录、两组唯一索引与 unsigned 菜单编号。
DELIMITER $$
DROP PROCEDURE IF EXISTS ddstarter_20261216_constraints$$
CREATE PROCEDURE ddstarter_20261216_constraints()
BEGIN
  IF EXISTS (SELECT 1 FROM admin_user WHERE username IS NULL OR TRIM(username) = '') OR EXISTS (SELECT 1 FROM admin_user GROUP BY username HAVING COUNT(*) > 1) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '登录名缺失或重复，请核对全部账号（含已删除账号）';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_user_role GROUP BY user_id, role_id HAVING COUNT(*) > 1) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '账号角色绑定重复，请按 user_id 和 role_id 核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_user_role a LEFT JOIN admin_user b ON b.id = a.user_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_user_role.user_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_user_role a LEFT JOIN admin_role b ON b.id = a.role_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_user_role.role_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_role_menu a LEFT JOIN admin_role b ON b.id = a.role_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_role_menu.role_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_role_menu a LEFT JOIN admin_menu b ON b.id = a.menu_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_role_menu.menu_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_menu_resource a LEFT JOIN admin_menu b ON b.id = a.menu_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_menu_resource.menu_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_user_login_log a LEFT JOIN admin_user b ON b.id = a.user_id WHERE b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_user_login_log.user_id 存在孤立关联，请先核对';
  END IF;
  IF EXISTS (SELECT 1 FROM admin_menu a LEFT JOIN admin_menu b ON b.id = a.parent_id WHERE a.parent_id <> 0 AND b.id IS NULL) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'admin_menu.parent_id 存在孤立关联，请先核对';
  END IF;

  -- 限定模板列的类型和排序规则，防止整列 MODIFY 意外缩短定制字段。
  IF (SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND (
      (table_name = 'admin_menu' AND column_name = 'id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'code' AND column_type = 'varchar(32)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'name' AND column_type = 'varchar(128)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'description' AND column_type = 'varchar(1024)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'sequence' AND column_type = 'bigint' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'type' AND column_type = 'varchar(20)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'parent_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'path' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'properties' AND column_type = 'text' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'status' AND column_type = 'tinyint' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'parent_path' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'created_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu' AND column_name = 'updated_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'menu_id' AND column_type IN ('bigint', 'bigint unsigned') AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'method' AND column_type = 'varchar(20)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'path' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_0900_ai_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'permission' AND column_type = 'varchar(128)' AND collation_name = 'ascii_bin' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'created_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_menu_resource' AND column_name = 'updated_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'code' AND column_type = 'varchar(32)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'name' AND column_type = 'varchar(128)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'description' AND column_type = 'varchar(1024)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'sequence' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'status' AND column_type = 'tinyint' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'created_at' AND column_type = 'datetime(3)' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'updated_at' AND column_type = 'datetime(3)' AND is_nullable = 'NO') OR
      (table_name = 'admin_role' AND column_name = 'active_code' AND column_type = 'varchar(32)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'YES') OR
      (table_name = 'admin_role_menu' AND column_name = 'role_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_role_menu' AND column_name = 'menu_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_role_menu' AND column_name = 'created_at' AND column_type = 'datetime(3)' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'username' AND column_type = 'varchar(50)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'name' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'password' AND column_type = 'char(255)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'email' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'phone' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'status' AND column_type = 'tinyint' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'is_admin' AND column_type = 'tinyint' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'remark' AND column_type = 'varchar(255)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'created_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_user' AND column_name = 'updated_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_login_log' AND column_name = 'id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_login_log' AND column_name = 'user_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_login_log' AND column_name = 'ip' AND column_type = 'varchar(45)' AND collation_name = 'utf8mb4_unicode_ci' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_login_log' AND column_name = 'created_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_login_log' AND column_name = 'updated_at' AND column_type = 'datetime' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_role' AND column_name = 'user_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_role' AND column_name = 'role_id' AND column_type = 'bigint unsigned' AND is_nullable = 'NO') OR
      (table_name = 'admin_user_role' AND column_name = 'created_at' AND column_type = 'datetime(3)' AND is_nullable = 'NO'))) <> 51 THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '表结构与 M2 基线不兼容，请核对字段、类型和排序规则';
  END IF;
  IF EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'admin_user' AND index_name = 'uk_admin_user_username' GROUP BY index_name HAVING GROUP_CONCAT(column_name ORDER BY seq_in_index) <> 'username' OR COUNT(sub_part) > 0 OR MAX(non_unique) <> 0) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'uk_admin_user_username 定义冲突，请核对现有索引';
  END IF;
  IF EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'admin_user_role' AND index_name = 'idx_user_role' GROUP BY index_name HAVING GROUP_CONCAT(column_name ORDER BY seq_in_index) <> 'user_id,role_id' OR COUNT(sub_part) > 0) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'idx_user_role 定义冲突，请核对现有索引';
  END IF;

  ALTER TABLE `admin_menu`
    MODIFY COLUMN `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '菜单主键',
    MODIFY COLUMN `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单编码',
    MODIFY COLUMN `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单名称',
    MODIFY COLUMN `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单说明，可为空串',
    MODIFY COLUMN `sequence` bigint NOT NULL COMMENT '排序权重',
    MODIFY COLUMN `type` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '节点类型，page 页面、button 操作，兼容 menu 目录',
    MODIFY COLUMN `parent_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '父节点，引用 admin_menu.id，0 表示根节点',
    MODIFY COLUMN `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '页面路由，按钮可留空',
    MODIFY COLUMN `properties` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '扩展属性，空串表示未设置',
    MODIFY COLUMN `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态，1 启用、0 停用、-1 已删除',
    MODIFY COLUMN `parent_path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '父级路由，根节点为空',
    MODIFY COLUMN `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
    MODIFY COLUMN `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒';

  ALTER TABLE `admin_menu_resource`
    MODIFY COLUMN `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '菜单资源主键',
    MODIFY COLUMN `menu_id` bigint unsigned NOT NULL COMMENT '引用 admin_menu.id',
    MODIFY COLUMN `method` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '兼容 HTTP 请求方法',
    MODIFY COLUMN `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '兼容路由模板，动态编号使用 :id',
    MODIFY COLUMN `permission` varchar(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '' COMMENT '区分大小写的操作编码，空串不授予 RBAC 权限',
    MODIFY COLUMN `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
    MODIFY COLUMN `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒';

  ALTER TABLE `admin_role`
    MODIFY COLUMN `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '角色主键',
    MODIFY COLUMN `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色编码',
    MODIFY COLUMN `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色名称',
    MODIFY COLUMN `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色说明，可为空串',
    MODIFY COLUMN `sequence` bigint unsigned NOT NULL DEFAULT '0' COMMENT '排序权重',
    MODIFY COLUMN `status` tinyint NOT NULL COMMENT '状态，1 启用、0 停用、-1 已删除',
    MODIFY COLUMN `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒',
    MODIFY COLUMN `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '最后更新时间，北京时间，精确到毫秒',
    MODIFY COLUMN `active_code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (CASE WHEN status >= 0 THEN code ELSE NULL END) VIRTUAL COMMENT '未删除角色的唯一编码，删除后为 NULL 可复用';

  ALTER TABLE `admin_role_menu`
    MODIFY COLUMN `role_id` bigint unsigned NOT NULL COMMENT '引用 admin_role.id',
    MODIFY COLUMN `menu_id` bigint unsigned NOT NULL COMMENT '引用 admin_menu.id',
    MODIFY COLUMN `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒';

  ALTER TABLE `admin_user`
    MODIFY COLUMN `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '账号主键',
    MODIFY COLUMN `username` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录名，全表唯一，停用及删除后仍占用',
    MODIFY COLUMN `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '账号名称',
    MODIFY COLUMN `password` char(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT 'bcrypt 密码摘要，禁止保存明文',
    MODIFY COLUMN `email` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联系邮箱，空串表示未填写',
    MODIFY COLUMN `phone` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联系电话，空串表示未填写',
    MODIFY COLUMN `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态，1 启用、0 停用、-1 已删除',
    MODIFY COLUMN `is_admin` tinyint NOT NULL DEFAULT '0' COMMENT '超级管理员标记，1 是、0 否',
    MODIFY COLUMN `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '账号备注，可为空串',
    MODIFY COLUMN `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
    MODIFY COLUMN `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒';

  ALTER TABLE `admin_user_login_log`
    MODIFY COLUMN `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '登录日志主键',
    MODIFY COLUMN `user_id` bigint unsigned NOT NULL COMMENT '引用 admin_user.id',
    MODIFY COLUMN `ip` varchar(45) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '登录来源 IPv4 或 IPv6 地址',
    MODIFY COLUMN `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
    MODIFY COLUMN `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒';

  ALTER TABLE `admin_user_role`
    MODIFY COLUMN `user_id` bigint unsigned NOT NULL COMMENT '引用 admin_user.id',
    MODIFY COLUMN `role_id` bigint unsigned NOT NULL COMMENT '引用 admin_role.id',
    MODIFY COLUMN `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒';

  IF NOT EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE()
      AND table_name = 'admin_user' AND index_name = 'uk_admin_user_username') THEN
    ALTER TABLE admin_user ADD UNIQUE KEY uk_admin_user_username (username);
  END IF;
  IF EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE()
      AND table_name = 'admin_user_role' AND index_name = 'idx_user_role' AND non_unique = 1) THEN
    ALTER TABLE admin_user_role DROP INDEX idx_user_role, ADD UNIQUE KEY idx_user_role (user_id, role_id);
  ELSEIF NOT EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE()
      AND table_name = 'admin_user_role' AND index_name = 'idx_user_role') THEN
    ALTER TABLE admin_user_role ADD UNIQUE KEY idx_user_role (user_id, role_id);
  END IF;
END$$
CALL ddstarter_20261216_constraints()$$
DROP PROCEDURE ddstarter_20261216_constraints$$
DELIMITER ;

SELECT table_name, column_name FROM information_schema.columns
WHERE table_schema = DATABASE() AND table_name IN ('admin_menu', 'admin_menu_resource', 'admin_role', 'admin_role_menu', 'admin_user', 'admin_user_login_log', 'admin_user_role') AND column_comment = '';
SHOW INDEX FROM admin_user WHERE Key_name = 'uk_admin_user_username';
SHOW INDEX FROM admin_user_role WHERE Key_name = 'idx_user_role';
SHOW COLUMNS FROM admin_menu_resource LIKE 'menu_id';
