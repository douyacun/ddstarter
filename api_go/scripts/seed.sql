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

INSERT INTO admin_role_menu (role_id, menu_id) SELECT 1, id FROM admin_menu;
