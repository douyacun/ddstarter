-- 仅由 init_db 在空库建表后执行，预置系统导航及授权，不包含账号或凭据。
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`) VALUES
(1, 'welcome', '今日概览', '', 100, 'page', 0, '/welcome', '', 1, ''),
(2, 'system', '系统设置', '', 10, 'page', 0, '/system', '', 1, ''),
(3, 'menu', '菜单管理', '', 90, 'page', 2, '/system/menu', '', 1, ''),
(4, 'add', 'Add', '', 9, 'button', 3, '', '', 1, ''),
(5, 'edit', 'Edit', '', 8, 'button', 3, '', '', 1, ''),
(6, 'delete', 'Delete', '', 7, 'button', 3, '', '', 1, ''),
(7, 'search', 'Search', '', 6, 'button', 3, '', '', 1, ''),
(8, 'role', '角色管理', '', 80, 'page', 2, '/system/role', '', 1, ''),
(9, 'add', 'Add', '', 9, 'button', 8, '', '', 1, ''),
(10, 'edit', 'Edit', '', 8, 'button', 8, '', '', 1, ''),
(11, 'delete', 'Delete', '', 7, 'button', 8, '', '', 1, ''),
(12, 'search', 'Search', '', 6, 'button', 8, '', '', 1, ''),
(13, 'user', '后台账号', '', 70, 'page', 2, '/system/user', '', 1, ''),
(14, 'add', 'Add', '', 9, 'button', 13, '', '', 1, ''),
(15, 'edit', 'Edit', '', 8, 'button', 13, '', '', 1, ''),
(16, 'delete', 'Delete', '', 7, 'button', 13, '', '', 1, ''),
(17, 'search', 'Search', '', 6, 'button', 13, '', '', 1, '');

INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `permission`) VALUES
(1, 3, 'GET', '/api/v1/menus', 'system.menu.list'),
(2, 3, 'GET', '/api/v1/menus/:id', 'system.menu.read'),
(3, 4, 'POST', '/api/v1/menus', 'system.menu.create'),
(4, 5, 'PUT', '/api/v1/menus/:id', 'system.menu.update'),
(5, 6, 'DELETE', '/api/v1/menus/:id', 'system.menu.delete'),
(6, 8, 'GET', '/api/v1/menus', 'system.menu.list'),
(7, 8, 'GET', '/api/v1/roles', 'system.role.list'),
(8, 8, 'GET', '/api/v1/roles/:id', 'system.role.read'),
(9, 9, 'POST', '/api/v1/roles', 'system.role.create'),
(10, 10, 'PUT', '/api/v1/roles/:id', 'system.role.update'),
(11, 11, 'DELETE', '/api/v1/roles/:id', 'system.role.delete'),
(12, 13, 'GET', '/api/v1/roles', 'system.role.list'),
(13, 13, 'GET', '/api/v1/users', 'system.user.list'),
(14, 13, 'GET', '/api/v1/users/:id', 'system.user.read'),
(15, 14, 'POST', '/api/v1/users', 'system.user.create'),
(16, 15, 'PUT', '/api/v1/users/:id', 'system.user.update'),
(17, 16, 'DELETE', '/api/v1/users/:id', 'system.user.delete');

INSERT INTO `admin_role` (`id`, `code`, `name`, `description`, `sequence`, `status`) VALUES
(1, 'admin', 'admin', '', 1, 1);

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

INSERT INTO admin_role_menu (role_id, menu_id) SELECT 1, id FROM admin_menu;
