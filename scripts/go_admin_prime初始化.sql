/*
 Navicat Premium Data Transfer

 Source Server         : poizon
 Source Server Type    : MySQL
 Source Server Version : 80403 (8.4.3)
 Source Host           : 47.245.55.29:3306
 Source Schema         : spider

 Target Server Type    : MySQL
 Target Server Version : 80403 (8.4.3)
 File Encoding         : 65001

 Date: 22/08/2026 13:38:50
*/

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ----------------------------
-- Table structure for admin_menu
-- ----------------------------
DROP TABLE IF EXISTS `admin_menu`;
CREATE TABLE `admin_menu` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `sequence` bigint NOT NULL COMMENT '排序',
  `type` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT 'button | menu',
  `parent_id` bigint unsigned NOT NULL DEFAULT '0',
  `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `properties` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1 启用 0 禁用',
  `parent_path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=90192 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台菜单';

-- ----------------------------
-- Records of admin_menu
-- ----------------------------
BEGIN;
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (1, 'welcome', '今日概览', '', 100, 'page', 9001, '/welcome', '', 1, '', '2025-12-20 09:53:41', '2026-05-04 21:32:13');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (2, 'system', '系统设置', '', 10, 'page', 0, '/system', '', 1, '', '2025-12-20 09:53:41', '2026-05-04 21:32:13');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (3, 'menu', '菜单管理', '', 90, 'page', 2, '/system/menu', '', 1, '', '2025-12-20 09:53:41', '2026-01-22 23:15:55');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (4, 'add', 'Add', '', 9, 'button', 3, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:48:45');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (5, 'edit', 'Edit', '', 8, 'button', 3, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:48:47');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (6, 'delete', 'Delete', '', 7, 'button', 3, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:48:50');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (7, 'search', 'Search', '', 6, 'button', 3, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:48:55');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (8, 'role', '角色管理', '', 80, 'page', 2, '/system/role', '', 1, '', '2025-12-20 09:53:41', '2026-01-22 21:53:36');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (9, 'add', 'Add', '', 9, 'button', 8, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:49:42');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (10, 'edit', 'Edit', '', 8, 'button', 8, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:49:45');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (11, 'delete', 'Delete', '', 7, 'button', 8, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:49:49');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (12, 'search', 'Search', '', 6, 'button', 8, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:49:52');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (13, 'user', '后台账号', '', 70, 'page', 2, '/system/user', '', 1, '', '2025-12-20 09:53:41', '2026-05-04 21:32:13');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (14, 'add', 'Add', '', 9, 'button', 13, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:50:10');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (15, 'edit', 'Edit', '', 8, 'button', 13, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:50:12');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (16, 'delete', 'Delete', '', 7, 'button', 13, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:50:24');
INSERT INTO `admin_menu` (`id`, `code`, `name`, `description`, `sequence`, `type`, `parent_id`, `path`, `properties`, `status`, `parent_path`, `created_at`, `updated_at`) VALUES (17, 'search', 'Search', '', 6, 'button', 13, '', '', 1, '', '2025-12-20 09:53:41', '2025-12-21 10:50:26');
COMMIT;

-- ----------------------------
-- Table structure for admin_menu_resource
-- ----------------------------
DROP TABLE IF EXISTS `admin_menu_resource`;
CREATE TABLE `admin_menu_resource` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `menu_id` bigint NOT NULL COMMENT '菜单id',
  `method` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '请求方法',
  `path` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT '' COMMENT '接口路径',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_menuid` (`menu_id`)
) ENGINE=InnoDB AUTO_INCREMENT=178 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='菜单绑定的接口';

-- ----------------------------
-- Records of admin_menu_resource
-- ----------------------------
BEGIN;
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (1, 3, 'GET', '/api/v1/menus', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (2, 3, 'GET', '/api/v1/menus/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (3, 4, 'POST', '/api/v1/menus', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (4, 5, 'PUT', '/api/v1/menus/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (5, 6, 'DELETE', '/api/v1/menus/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (6, 8, 'GET', '/api/v1/menus', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (7, 8, 'GET', '/api/v1/roles', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (8, 8, 'GET', '/api/v1/roles/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (9, 9, 'POST', '/api/v1/roles', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (10, 10, 'PUT', '/api/v1/roles/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (11, 11, 'DELETE', '/api/v1/roles/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (12, 13, 'GET', '/api/v1/roles', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (13, 13, 'GET', '/api/v1/users', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (14, 13, 'GET', '/api/v1/users/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (15, 14, 'POST', '/api/v1/users', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (16, 15, 'PUT', '/api/v1/users/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
INSERT INTO `admin_menu_resource` (`id`, `menu_id`, `method`, `path`, `created_at`, `updated_at`) VALUES (17, 16, 'DELETE', '/api/v1/users/:id', '2025-12-20 09:53:41', '2026-03-24 21:12:39');
COMMIT;

-- ----------------------------
-- Table structure for admin_role
-- ----------------------------
DROP TABLE IF EXISTS `admin_role`;
CREATE TABLE `admin_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `name` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `description` varchar(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `sequence` bigint unsigned NOT NULL DEFAULT '0',
  `status` tinyint NOT NULL,
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `active_code` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (CASE WHEN status >= 0 THEN code ELSE NULL END) VIRTUAL,
  UNIQUE KEY `uk_admin_role_active_code` (`active_code`),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台角色';

-- ----------------------------
-- Records of admin_role
-- ----------------------------
BEGIN;
INSERT INTO `admin_role` (`id`, `code`, `name`, `description`, `sequence`, `status`, `created_at`, `updated_at`) VALUES (1, 'admin', 'admin', '', 1, 1, '2025-12-22 01:04:18.627', '2026-08-09 11:22:18.652');
COMMIT;

-- ----------------------------
-- Table structure for admin_role_menu
-- ----------------------------
DROP TABLE IF EXISTS `admin_role_menu`;
CREATE TABLE `admin_role_menu` (
  `role_id` bigint unsigned NOT NULL DEFAULT '0',
  `menu_id` bigint unsigned NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY `idx_role_menu` (`role_id`,`menu_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台角色菜单';

-- ----------------------------
-- Records of admin_role_menu
-- ----------------------------
BEGIN;
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 1, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 2, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 3, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 4, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 5, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 6, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 7, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 8, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 9, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 10, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 11, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 12, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 13, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 14, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 15, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 16, '2026-08-22 13:33:35.982');
INSERT INTO `admin_role_menu` (`role_id`, `menu_id`, `created_at`) VALUES (1, 17, '2026-08-22 13:33:35.982');
COMMIT;

-- ----------------------------
-- Table structure for admin_user
-- ----------------------------
DROP TABLE IF EXISTS `admin_user`;
CREATE TABLE `admin_user` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `username` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录用户名',
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '姓名',
  `password` char(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '密码',
  `email` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '邮箱',
  `phone` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '手机号',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态 1 有效 其他 无效',
  `is_admin` tinyint NOT NULL DEFAULT '0' COMMENT '是否超级管理员',
  `remark` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=31 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台管理账号';

-- ----------------------------
-- Records of admin_user
-- ----------------------------
BEGIN;
INSERT INTO `admin_user` (`id`, `username`, `name`, `password`, `email`, `phone`, `status`, `is_admin`, `remark`, `created_at`, `updated_at`) VALUES (30, 'admin', 'admin', '$2a$10$KxE632VJ.KtkNw3lcHQ3OuR3ijNBO/buhH63MBzsZ7fX.x8XQ.yGS', '', '', 1, 1, 'initialized by reset_password', '2026-08-22 13:23:14', '2026-08-22 13:23:14');
COMMIT;

-- ----------------------------
-- Table structure for admin_user_login_log
-- ----------------------------
DROP TABLE IF EXISTS `admin_user_login_log`;
CREATE TABLE `admin_user_login_log` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL DEFAULT '0',
  `ip` varchar(10) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=137 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台账号登录日志';

-- ----------------------------
-- Records of admin_user_login_log
-- ----------------------------
BEGIN;
INSERT INTO `admin_user_login_log` (`id`, `user_id`, `ip`, `created_at`, `updated_at`) VALUES (136, 30, '127.0.0.1', '2026-08-22 13:24:57', '2026-08-22 13:24:57');
COMMIT;

-- ----------------------------
-- Table structure for admin_user_role
-- ----------------------------
DROP TABLE IF EXISTS `admin_user_role`;
CREATE TABLE `admin_user_role` (
  `user_id` bigint unsigned NOT NULL DEFAULT '0',
  `role_id` bigint unsigned NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='后台账号角色';

-- ----------------------------
-- Records of admin_user_role
-- ----------------------------
BEGIN;
INSERT INTO `admin_user_role` (`user_id`, `role_id`, `created_at`) VALUES (30, 1, '2026-08-22 13:28:09.590');
COMMIT;

SET FOREIGN_KEY_CHECKS = 1;
