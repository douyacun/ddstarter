// Package scripts 将初始化脚本与二进制绑定，避免从工作目录误读其他版本的 SQL。
package scripts

import _ "embed"

// Schema 仅包含新库表结构，不执行删除或升级。
//
//go:embed init.sql
var Schema string

// Seed 包含系统菜单、资源及管理员角色，无账号或登录记录。
//
//go:embed seed.sql
var Seed string
