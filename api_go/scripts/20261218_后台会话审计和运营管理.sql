-- MySQL 8，1.4.2 升级前备份全库并暂停写入。确认唯一启用的 system 根菜单，首次执行以下查询应为空。
-- SELECT id,path FROM admin_menu WHERE path IN ('/system/logins','/system/audits','/system/sessions','/system/members','/system/settings','/system/dictionary');
-- 路由、权限或同名表已由其他业务占用时停止并人工核对。DDL 可重跑，失败回滚数据事务后复核表结构再执行。
-- 验收：核对新增三张表、六个菜单和十一条操作。普通角色未自动授权。所有后台用户须重新登录。
-- 回退先停止新版服务，恢复备份及旧二进制。保留新增审计流水供核对。
CREATE TABLE IF NOT EXISTS admin_session (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '后台会话编号，公开给会话管理页',
 user_id BIGINT UNSIGNED NOT NULL COMMENT '账号引用 admin_user.id',
 digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '令牌 SHA256 十六进制摘要',
 ip VARCHAR(45) NOT NULL COMMENT '登录来源地址，空串表示未知',
 expires_at BIGINT NOT NULL COMMENT '过期时间，Unix 秒',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '登录时间，北京时间毫秒',
 UNIQUE KEY uk_session_digest(digest), KEY by_user(user_id,expires_at), KEY by_expiry(expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台有效会话，撤销时删除';

CREATE TABLE IF NOT EXISTS admin_audit (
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

CREATE TABLE IF NOT EXISTS admin_option (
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

ALTER TABLE member_account MODIFY COLUMN status TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用，0 停用，-1 注销并保留账号';

-- 确保存在唯一启用的系统根菜单。使用临时检查表，异常时停止，不向旧角色自动添加任何绑定。
DROP TEMPORARY TABLE IF EXISTS ddstarter_ops_preflight;
CREATE TEMPORARY TABLE ddstarter_ops_preflight (ok_flag INT COMMENT '1 允许安装运营菜单' CHECK(ok_flag=1)) COMMENT='本次升级的前置条件';
INSERT INTO ddstarter_ops_preflight SELECT COUNT(*) FROM admin_menu WHERE parent_id=0 AND code='system' AND status>=0 AND status=1;
INSERT INTO ddstarter_ops_preflight SELECT COUNT(*)=1 FROM admin_menu WHERE parent_id=0 AND code='system' AND status>=0;
DROP TEMPORARY TABLE ddstarter_ops_preflight;
START TRANSACTION;
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'logins','登录日志','',60,'page',p.id,'/system/logins','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/logins');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListLogins','system.logins.list' FROM admin_menu m WHERE m.path='/system/logins' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListLogins');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'audits','操作审计','',59,'page',p.id,'/system/audits','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/audits');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListAudits','system.audits.list' FROM admin_menu m WHERE m.path='/system/audits' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListAudits');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'sessions','在线会话','',58,'page',p.id,'/system/sessions','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/sessions');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListSessions','system.sessions.list' FROM admin_menu m WHERE m.path='/system/sessions' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListSessions');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'revoke','撤销指定会话','',1,'button',p.id,'','',1 FROM admin_menu p WHERE p.path='/system/sessions' AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id=p.id AND code='revoke');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/RevokeSession','system.sessions.revoke' FROM admin_menu m WHERE m.parent_id IN (SELECT id FROM admin_menu WHERE path='/system/sessions') AND m.code='revoke' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/RevokeSession');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'members','会员管理','',57,'page',p.id,'/system/members','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/members');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListMembers','system.members.list' FROM admin_menu m WHERE m.path='/system/members' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListMembers');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'write','创建或修改会员，停用撤销所有设备','',1,'button',p.id,'','',1 FROM admin_menu p WHERE p.path='/system/members' AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id=p.id AND code='write');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/SaveMember','system.members.write' FROM admin_menu m WHERE m.parent_id IN (SELECT id FROM admin_menu WHERE path='/system/members') AND m.code='write' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/SaveMember');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'delete','注销会员并撤销所有设备','',1,'button',p.id,'','',1 FROM admin_menu p WHERE p.path='/system/members' AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id=p.id AND code='delete');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/DeleteMember','system.members.delete' FROM admin_menu m WHERE m.parent_id IN (SELECT id FROM admin_menu WHERE path='/system/members') AND m.code='delete' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/DeleteMember');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'settings','系统配置','',56,'page',p.id,'/system/settings','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/settings');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListSettings','system.settings.list' FROM admin_menu m WHERE m.path='/system/settings' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListSettings');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'write','保存或移除配置项，版本冲突时刷新','',1,'button',p.id,'','',1 FROM admin_menu p WHERE p.path='/system/settings' AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id=p.id AND code='write');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/SaveSetting','system.settings.write' FROM admin_menu m WHERE m.parent_id IN (SELECT id FROM admin_menu WHERE path='/system/settings') AND m.code='write' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/SaveSetting');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'dictionary','数据字典','',55,'page',p.id,'/system/dictionary','',1 FROM admin_menu p WHERE p.code='system' AND p.parent_id=0 AND p.status>=0 AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE path='/system/dictionary');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/ListDictionary','system.dictionary.list' FROM admin_menu m WHERE m.path='/system/dictionary' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/ListDictionary');
INSERT INTO admin_menu(code,name,description,sequence,type,parent_id,path,properties,status)
 SELECT 'write','保存或移除配置项，版本冲突时刷新','',1,'button',p.id,'','',1 FROM admin_menu p WHERE p.path='/system/dictionary' AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id=p.id AND code='write');
INSERT INTO admin_menu_resource(menu_id,method,path,permission)
 SELECT m.id,'POST','/system.v1.OperationsService/SaveDictionary','system.dictionary.write' FROM admin_menu m WHERE m.parent_id IN (SELECT id FROM admin_menu WHERE path='/system/dictionary') AND m.code='write' AND NOT EXISTS (SELECT 1 FROM admin_menu_resource WHERE path='/system.v1.OperationsService/SaveDictionary');
INSERT INTO admin_option(category,code,label,content,enabled)
 SELECT 'system','title','工作台标题','管理工作台',1 WHERE NOT EXISTS (SELECT 1 FROM admin_option WHERE category='system' AND code='title');
INSERT INTO admin_option(category,code,label,content,enabled)
 SELECT 'system','notice','工作台公告','欢迎使用管理后台',1 WHERE NOT EXISTS (SELECT 1 FROM admin_option WHERE category='system' AND code='notice');
COMMIT;
