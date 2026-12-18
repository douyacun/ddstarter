-- 仅用于 MySQL 8+ 独立空库，由 init_db 创建十六张业务表。已有业务库须使用版本化升级脚本。
CREATE TABLE `admin_menu` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '菜单主键',
  `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单编码',
  `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单名称',
  `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '菜单说明，可为空串',
  `sequence` bigint NOT NULL COMMENT '排序权重',
  `type` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '节点类型，page 页面、button 操作，兼容 menu 目录',
  `parent_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '父节点，引用 admin_menu.id，0 表示根节点',
  `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '页面路由，按钮可留空',
  `properties` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '扩展属性，空串表示未设置',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态，1 启用、0 停用、-1 已删除',
  `parent_path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '父级路由，根节点为空',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台菜单';

CREATE TABLE `admin_menu_resource` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '菜单资源主键',
  `menu_id` bigint unsigned NOT NULL COMMENT '引用 admin_menu.id',
  `method` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '兼容 HTTP 请求方法',
  `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '兼容路由模板，动态编号使用 :id',
  `permission` varchar(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '' COMMENT '区分大小写的操作编码，空串不授予 RBAC 权限',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒',
  PRIMARY KEY (`id`),
  KEY `idx_menuid` (`menu_id`, `permission`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='菜单绑定的接口';

CREATE TABLE `admin_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '角色主键',
  `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色编码',
  `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色名称',
  `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '角色说明，可为空串',
  `sequence` bigint unsigned NOT NULL DEFAULT '0' COMMENT '排序权重',
  `status` tinyint NOT NULL COMMENT '状态，1 启用、0 停用、-1 已删除',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒',
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '最后更新时间，北京时间，精确到毫秒',
  `active_code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (CASE WHEN status >= 0 THEN code ELSE NULL END) VIRTUAL COMMENT '未删除角色的唯一编码，删除后为 NULL 可复用',
  UNIQUE KEY `uk_admin_role_active_code` (`active_code`),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台角色';

CREATE TABLE `admin_role_menu` (
  `role_id` bigint unsigned NOT NULL COMMENT '引用 admin_role.id',
  `menu_id` bigint unsigned NOT NULL COMMENT '引用 admin_menu.id',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒',
  UNIQUE KEY `idx_role_menu` (`role_id`,`menu_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台角色菜单';

CREATE TABLE `admin_user` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '账号主键',
  `username` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录名，全表唯一，停用及删除后仍占用',
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '账号名称',
  `password` char(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT 'bcrypt 密码摘要，禁止保存明文',
  `email` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联系邮箱，空串表示未填写',
  `phone` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联系电话，空串表示未填写',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态，1 启用、0 停用、-1 已删除',
  `is_admin` tinyint NOT NULL DEFAULT '0' COMMENT '超级管理员标记，1 是、0 否',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '账号备注，可为空串',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒',
  UNIQUE KEY `uk_admin_user_username` (`username`),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台管理账号';

CREATE TABLE `admin_user_login_log` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '登录日志主键',
  `user_id` bigint unsigned NOT NULL COMMENT '引用 admin_user.id',
  `ip` varchar(45) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '登录来源 IPv4 或 IPv6 地址',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间，北京时间，精确到秒',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最后更新时间，北京时间，精确到秒',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台账号登录日志';

CREATE TABLE `admin_user_role` (
  `user_id` bigint unsigned NOT NULL COMMENT '引用 admin_user.id',
  `role_id` bigint unsigned NOT NULL COMMENT '引用 admin_role.id',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间，北京时间，精确到毫秒',
  UNIQUE KEY `idx_user_role` (`user_id`,`role_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台账号角色';

-- 可选助手由项目单独启用。绑定有效角色，禁用助手不改动基础菜单与角色绑定。
CREATE TABLE admin_agent_role (
 role_id BIGINT UNSIGNED PRIMARY KEY COMMENT '关联 admin_role.id，允许使用助手的角色'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台助手入口授权';

CREATE TABLE admin_agent_confirmation (
 run_id CHAR(32) PRIMARY KEY COMMENT '任务幂等键',
 actor BIGINT UNSIGNED NOT NULL COMMENT '关联 admin_user.id，操作发起人',
 approval CHAR(32) NOT NULL UNIQUE COMMENT '随机确认编号',
 digest CHAR(64) NOT NULL COMMENT '冻结内容摘要',
 payload BLOB NOT NULL COMMENT '含角色版本的完整更新请求',
 expires BIGINT NOT NULL COMMENT '确认截止时间，Unix 毫秒',
 committed TINYINT NOT NULL DEFAULT 0 COMMENT '0 等待提交，1 已与业务操作一同提交'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='角色操作确认与提交回执';

CREATE TABLE member_account (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '会员编号，独立于后台账号',
 account VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE COMMENT '小写登录账号',
 password_hash VARCHAR(128) CHARACTER SET ascii NOT NULL COMMENT '单向口令摘要',
 name VARCHAR(48) NOT NULL COMMENT '会员显示名称',
 status TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用，-1 注销并保留账号',
 assistant TINYINT NOT NULL DEFAULT 0 COMMENT '0 禁止使用助手，1 已授权',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '注册时间，北京时间毫秒'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='终端会员主档';

CREATE TABLE member_identity (
 provider VARCHAR(24) NOT NULL COMMENT '身份提供方，weixin 表示微信小程序',
 app_id VARCHAR(96) NOT NULL COMMENT '提供方应用作用域',
 subject_hash CHAR(64) NOT NULL COMMENT '提供方验证的外部身份摘要',
 member_id BIGINT UNSIGNED NOT NULL COMMENT '所属会员，引用 member_account.id',
 PRIMARY KEY(provider,app_id,subject_hash),
 UNIQUE KEY one_identity(member_id,provider,app_id),
 FOREIGN KEY(member_id) REFERENCES member_account(id)
) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin COMMENT='已验证登录身份绑定';

CREATE TABLE member_session (
 digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY COMMENT '随机设备令牌的 SHA256 摘要',
 member_id BIGINT UNSIGNED NOT NULL COMMENT '所属会员，引用 member_account.id',
 expires_at BIGINT NOT NULL COMMENT '过期时间，Unix 秒',
 KEY by_member(member_id,expires_at),
 FOREIGN KEY(member_id) REFERENCES member_account(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='可独立撤销的会员设备会话';

CREATE TABLE member_file (
 ordinal BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '文件分页游标',
 id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE COMMENT '不可预测的文件编号',
 member_id BIGINT UNSIGNED NOT NULL COMMENT '所属会员，引用 member_account.id',
 request_id VARCHAR(80) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '会员内唯一上传请求键',
 name VARCHAR(128) NOT NULL COMMENT '文件展示名，禁止用作路径',
 content MEDIUMBLOB NOT NULL COMMENT '不可变 UTF-8 文本，最多 1 MiB',
 sha256 CHAR(64) CHARACTER SET ascii NOT NULL COMMENT '内容摘要',
 created_at BIGINT NOT NULL COMMENT '创建时间，Unix 毫秒',
 UNIQUE KEY idem(member_id,request_id),
 KEY by_member(member_id,ordinal),
 FOREIGN KEY(member_id) REFERENCES member_account(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会员私有文本文件';

CREATE TABLE admin_session (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '后台会话编号，公开给会话管理页',
 user_id BIGINT UNSIGNED NOT NULL COMMENT '账号引用 admin_user.id',
 digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '令牌 SHA256 十六进制摘要',
 ip VARCHAR(45) NOT NULL COMMENT '登录来源地址，空串表示未知',
 expires_at BIGINT NOT NULL COMMENT '过期时间，Unix 秒',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '登录时间，北京时间毫秒',
 UNIQUE KEY uk_session_digest(digest), KEY by_user(user_id,expires_at), KEY by_expiry(expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台有效会话，撤销时删除';

CREATE TABLE admin_audit (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '审计流水号',
 actor BIGINT UNSIGNED NOT NULL COMMENT '操作者引用 admin_user.id，0 表示未认证',
 target BIGINT NOT NULL COMMENT '操作目标编号，0 表示无单一目标',
 operation VARCHAR(160) NOT NULL COMMENT '系统 RPC 全名，兼容入口使用相同名称',
 result VARCHAR(40) NOT NULL COMMENT 'ok 表示成功，失败记录 Connect 状态名',
 trace VARCHAR(64) NOT NULL COMMENT '服务端追踪编号',
 request_id VARCHAR(128) NOT NULL COMMENT '客户端关联编号，空串表示未提供',
 ip VARCHAR(45) NOT NULL COMMENT '来源地址，空串表示未知',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '完成时间，北京时间毫秒',
 KEY by_actor(actor,id), KEY by_operation(operation,id), KEY by_trace(trace)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台操作结果，不保存请求正文';

CREATE TABLE admin_option (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '配置或字典项编号',
 category VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT 'system 为公开系统配置，其他值为字典分组',
 code VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '分组内唯一编码',
 label VARCHAR(128) NOT NULL COMMENT '中文名称或字典展示文本',
 content VARCHAR(1024) NOT NULL COMMENT '公开配置内容或字典值，禁止保存凭据',
 enabled TINYINT NOT NULL COMMENT '1 启用，0 停用',
 revision BIGINT NOT NULL DEFAULT 1 COMMENT '乐观锁版本，从 1 开始递增',
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间，北京时间毫秒',
 UNIQUE KEY uk_category_code(category,code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='系统公开配置及分组数据字典';
