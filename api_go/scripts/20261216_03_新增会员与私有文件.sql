-- 用途：MySQL 8+ 的 M3 已有业务库增加独立会员服务，空库使用 init_db。
-- 先备份，确认 member_account、member_session、member_identity 和 member_file 不存在。
-- 同名表须逐项核对字段、排序规则、外键及唯一键，存在冲突停止，不自动转换旧会员或后台账号。
-- 依次建表，失败后核对 SHOW CREATE TABLE，修复后仅补建缺失表。回退时停用会员入口并保留数据或恢复备份。

CREATE TABLE IF NOT EXISTS member_account (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '会员编号，独立于后台账号',
 account VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE COMMENT '小写登录账号',
 password_hash VARCHAR(128) CHARACTER SET ascii NOT NULL COMMENT '单向口令摘要',
 name VARCHAR(48) NOT NULL COMMENT '会员显示名称',
 status TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用',
 assistant TINYINT NOT NULL DEFAULT 0 COMMENT '0 禁止使用助手，1 已授权',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '注册时间，北京时间毫秒'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='终端会员主档';

CREATE TABLE IF NOT EXISTS member_identity (
 provider VARCHAR(24) NOT NULL COMMENT '身份提供方，weixin 表示微信小程序',
 app_id VARCHAR(96) NOT NULL COMMENT '提供方应用作用域',
 subject_hash CHAR(64) NOT NULL COMMENT '提供方验证的外部身份摘要',
 member_id BIGINT UNSIGNED NOT NULL COMMENT '所属会员，引用 member_account.id',
 PRIMARY KEY(provider,app_id,subject_hash),
 UNIQUE KEY one_identity(member_id,provider,app_id),
 FOREIGN KEY(member_id) REFERENCES member_account(id)
) ENGINE=InnoDB DEFAULT CHARSET=ascii COLLATE=ascii_bin COMMENT='已验证登录身份绑定';

CREATE TABLE IF NOT EXISTS member_session (
 digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY COMMENT '随机设备令牌的 SHA256 摘要',
 member_id BIGINT UNSIGNED NOT NULL COMMENT '所属会员，引用 member_account.id',
 expires_at BIGINT NOT NULL COMMENT '过期时间，Unix 秒',
 KEY by_member(member_id,expires_at),
 FOREIGN KEY(member_id) REFERENCES member_account(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='可独立撤销的会员设备会话';

CREATE TABLE IF NOT EXISTS member_file (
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
