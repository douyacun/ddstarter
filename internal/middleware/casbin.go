package middleware

import (
	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/spf13/cast"
)

var Enforcer *casbin.SyncedEnforcer

func InitCasbin() {
	// 1. 初始化适配器（Casbin 会自动创建 casbin_rule 表）
	adapter, _ := gormadapter.NewAdapterByDB(cli.CfDb)

	// 2. 创建执行器
	e, _ := casbin.NewSyncedEnforcer("config/rbac_model.conf", adapter)

	// 3. 开启自动保存，这样调用 AddPolicy 时会自动写回数据库
	e.EnableAutoSave(true)

	Enforcer = e

	// 4. 【关键】全量从你的业务表同步到 Casbin
	//RefreshCasbinPolicies()
}

// RefreshCasbinPolicies 全量刷入策略
func RefreshCasbinPolicies() {
	Enforcer.ClearPolicy() // 先清空当前 Casbin 内存和数据库中的规则

	// A. 加载 [角色 - 资源] 关系 (p 策略)
	// 逻辑：admin_role_menu -> admin_menu_resource
	var rolePermissions []struct {
		RoleID string
		Path   string
		Method string
	}
	cli.CfDb.Table("admin_role_menu").
		Select("admin_role_menu.role_id, r.path, r.method").
		Joins("JOIN admin_menu_resource r ON admin_role_menu.menu_id = r.menu_id").
		Joins("left join admin_role ro on admin_role_menu.role_id = ro.id").
		Joins("JOIN admin_menu m ON m.id = admin_role_menu.menu_id").
		Where("ro.status = 1 AND m.status = 1").
		Scan(&rolePermissions)

	for _, rp := range rolePermissions {
		// p, role_1, /api/user, GET
		Enforcer.AddPolicy(cast.ToString(rp.RoleID), rp.Path, rp.Method)
	}

	// B. 加载 [用户 - 角色] 关系 (g 策略)
	var userRoles []struct {
		UserID string
		RoleID string
	}
	cli.CfDb.Table("admin_user_role").Select("user_id, role_id").Scan(&userRoles)

	for _, ur := range userRoles {
		// g, user_1, role_1
		Enforcer.AddGroupingPolicy(cast.ToString(ur.UserID), cast.ToString(ur.RoleID))
	}
}

// SyncedEnforcer.LoadPolicy 分开锁定读取和替换。串行执行整个刷新，
// 避免较早读出的快照覆盖新提交的策略或与账号分组变更交错。
func ReloadPolicies() error {
	e := Enforcer
	lock := e.GetLock()
	lock.Lock()
	defer lock.Unlock()
	return e.Enforcer.LoadPolicy()
}
