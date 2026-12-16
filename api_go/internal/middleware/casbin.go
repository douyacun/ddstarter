package middleware

import (
	"fmt"

	"ddstarter/api_go/internal/cli"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Enforcer 保存当前实例的兼容策略执行器，启动时初始化。
var Enforcer *casbin.SyncedEnforcer

// InitCasbin 在服务接受请求前加载策略，适配器或模型初始化失败时终止启动。
func InitCasbin() error {
	// 1. 初始化适配器（Casbin 会自动创建 casbin_rule 表）
	adapter, err := gormadapter.NewAdapterByDB(cli.CfDb)
	if err != nil {
		return err
	}

	// 2. 创建执行器
	e, err := casbin.NewSyncedEnforcer("config/rbac_model.conf", adapter)
	if err != nil {
		return err
	}

	// 3. 开启自动保存，这样调用 AddPolicy 时会自动写回数据库
	e.EnableAutoSave(true)

	Enforcer = e

	return nil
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

// legacySnapshot 使用调用方的事务读取策略，避免回切到其他实例的旧缓存。
// 仅兼容期使用，写入前锁住当前策略，暂不支持非标准策略形状。
func legacySnapshot(db *gorm.DB, lock bool) (*casbin.Enforcer, error) {
	e, err := casbin.NewEnforcer("config/rbac_model.conf")
	if err != nil {
		return nil, err
	}
	var rules []struct {
		Ptype string
		V0    string
		V1    string
		V2    string
		V3    string
		V4    string
		V5    string
	}
	q := db.Table("casbin_rule")
	if lock {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if err = q.Find(&rules).Error; err != nil {
		return nil, err
	}
	for _, r := range rules {
		if r.V3 != "" || r.V4 != "" || r.V5 != "" || (r.Ptype == "g" && r.V2 != "") {
			return nil, fmt.Errorf("策略字段与模板模型不符")
		}
		switch r.Ptype {
		case "p":
			_, err = e.AddPolicy(r.V0, r.V1, r.V2)
		case "g":
			_, err = e.AddGroupingPolicy(r.V0, r.V1)
		default:
			return nil, fmt.Errorf("无法读取策略类型 %s", r.Ptype)
		}
		if err != nil {
			return nil, err
		}
	}
	return e, nil
}
