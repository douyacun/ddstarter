-- 用途：将后台菜单资源转换为 RPC 全名，保持资源编号、菜单绑定及权限编码不变。
-- 环境：MySQL 8，已完成轻量 RBAC 和后台会话升级。停写，用旧版 audit_permissions 核对后备份全库。
-- 在目标库使用 mysql 客户端执行，需临时表、存储过程和 ALTER 权限。不要使用 --force。
-- 未匹配或编码冲突则停止，按旧版声明人工核对后重试。DDL 独立提交，已转换的行可重复执行。
-- 核验：新版 audit_permissions、绑定数量、普通账号读写权限。回退须停写并恢复备份和旧程序。
DROP PROCEDURE IF EXISTS ddstarter_migrate_rpc_20261218;
DELIMITER //
CREATE PROCEDURE ddstarter_migrate_rpc_20261218()
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE()
             AND table_name='admin_menu_resource' AND column_name='method') THEN
    DROP TEMPORARY TABLE IF EXISTS ddstarter_rpc_map;
    CREATE TEMPORARY TABLE ddstarter_rpc_map (
      verb varchar(20) NOT NULL COMMENT '原请求方法',
      old_path varchar(255) NOT NULL COMMENT '原资源路径',
      code varchar(128) PRIMARY KEY COMMENT '预期权限编码',
      rpc varchar(255) NOT NULL COMMENT '目标 RPC 全名'
    );
    INSERT INTO ddstarter_rpc_map (verb,old_path,code,rpc) VALUES
    ('GET','/api/v1/menus','system.menu.list','/system.v1.MenuService/ListMenus'),
    ('GET','/api/v1/menus/:id','system.menu.read','/system.v1.MenuService/GetMenu'),
    ('POST','/api/v1/menus','system.menu.create','/system.v1.MenuService/CreateMenu'),
    ('PUT','/api/v1/menus/:id','system.menu.update','/system.v1.MenuService/UpdateMenu'),
    ('DELETE','/api/v1/menus/:id','system.menu.delete','/system.v1.MenuService/DeleteMenu'),
    ('GET','/api/v1/roles','system.role.list','/system.v1.RoleService/ListRoles'),
    ('GET','/api/v1/roles/:id','system.role.read','/system.v1.RoleService/GetRole'),
    ('POST','/api/v1/roles','system.role.create','/system.v1.RoleService/CreateRole'),
    ('PUT','/api/v1/roles/:id','system.role.update','/system.v1.RoleService/UpdateRole'),
    ('DELETE','/api/v1/roles/:id','system.role.delete','/system.v1.RoleService/DeleteRole'),
    ('GET','/api/v1/users','system.user.list','/system.v1.UserService/ListUsers'),
    ('GET','/api/v1/users/:id','system.user.read','/system.v1.UserService/GetUser'),
    ('POST','/api/v1/users','system.user.create','/system.v1.UserService/CreateUser'),
    ('PUT','/api/v1/users/:id','system.user.update','/system.v1.UserService/UpdateUser'),
    ('DELETE','/api/v1/users/:id','system.user.delete','/system.v1.UserService/DeleteUser');

    -- 自定义 RPC 只允许经过旧版审计的 POST 全名，未知 REST 映射不得猜测转换。
    IF EXISTS (
      SELECT 1 FROM admin_menu_resource r LEFT JOIN ddstarter_rpc_map m
        ON BINARY r.method=m.verb AND BINARY r.path=m.old_path AND BINARY r.permission=m.code
      WHERE m.code IS NULL AND NOT (BINARY r.method='POST' AND r.permission<>''
        AND REGEXP_LIKE(r.path,'^/[A-Za-z0-9_.]+/[A-Za-z0-9_]+$','c')
        AND r.path NOT LIKE '/api/%')
    ) THEN
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='菜单资源或权限编码不匹配，请先核对';
    END IF;
    UPDATE admin_menu_resource r JOIN ddstarter_rpc_map m
      ON BINARY r.method=m.verb AND BINARY r.path=m.old_path AND BINARY r.permission=m.code
      SET r.path=m.rpc,r.method='POST',r.updated_at=r.updated_at;
    DROP TEMPORARY TABLE ddstarter_rpc_map;
    ALTER TABLE admin_menu_resource DROP COLUMN method,
      MODIFY COLUMN path varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT 'RPC 完整方法名，区分大小写';
  END IF;
END//
DELIMITER ;
CALL ddstarter_migrate_rpc_20261218();
DROP PROCEDURE ddstarter_migrate_rpc_20261218;
