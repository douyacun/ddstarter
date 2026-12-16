package command

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"

	"github.com/casbin/casbin/v2"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigratePermissions 回填已知路由的权限编码，保留未知资源供审计。
var MigratePermissions = &cobra.Command{Use: "migrate_permissions", Short: "为旧库补齐权限编码，不自动切换授权", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
	if err := migratePermissions(cli.CfDb); err != nil {
		return err
	}
	cmd.Println("已回填已知权限，请运行 audit_permissions 核对授权矩阵")
	return nil
}}

// AuditPermissions 在同一只读快照比较有效绑定与兼容策略，有差异时命令失败。
var AuditPermissions = &cobra.Command{Use: "audit_permissions", Short: "只读核对旧策略与有效绑定，差异未清零时退出失败", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
	n, e := auditPermissions(cli.CfDb)
	cmd.Printf("已核对 %d 项账号操作\n", n)
	return e
}}

// MySQL DDL 单独提交。回填按真实路由匹配，保留自定义资源和非空编码供核对。
func migratePermissions(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&model.AdminMenuResource{}, "permission") {
		if e := db.Exec("ALTER TABLE admin_menu_resource ADD COLUMN permission varchar(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '' COMMENT '区分大小写的操作编码，空串不授予 RBAC 权限' AFTER path").Error; e != nil {
			return e
		}
	}
	if !db.Migrator().HasIndex(&model.AdminUserRole{}, "idx_user_role") {
		if e := db.Exec("ALTER TABLE admin_user_role ADD INDEX idx_user_role(user_id,role_id)").Error; e != nil {
			return e
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var rows []model.AdminMenuResource
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; e != nil {
			return e
		}
		for _, row := range rows {
			code := access.Permission(row.Method, row.Path)
			if code == "" {
				continue
			}
			if row.Permission != "" && row.Permission != code {
				return fmt.Errorf("资源 %d 编码冲突", row.ID)
			}
			if row.Permission == "" {
				if e := tx.Model(&row).UpdateColumn("permission", code).Error; e != nil {
					return e
				}
			}
		}
		return nil
	})
}

// 在同一只读快照内重建旧判定。不能把两个时间点的结果误认为授权差异。
// 同时比较派生策略集合，避免直接授权、孤立策略、通配符因没有活跃账号而漏检。
func auditPermissions(db *gorm.DB) (int, error) {
	checked := 0
	e := db.Transaction(func(tx *gorm.DB) error {
		old, e := casbin.NewEnforcer("config/rbac_model.conf")
		if e != nil {
			return e
		}
		var resources []model.AdminMenuResource
		if e = tx.Find(&resources).Error; e != nil {
			return e
		}
		var issues []error
		for _, r := range resources {
			if key := access.Permission(r.Method, r.Path); key == "" || key != r.Permission {
				issues = append(issues, fmt.Errorf("资源 %d 未映射或编码不符", r.ID))
			}
		}
		type rule struct {
			Ptype string
			V0    string
			V1    string
			V2    string
			V3    string
			V4    string
			V5    string
		}
		var actual, expected []rule
		if e = tx.Table("casbin_rule").Find(&actual).Error; e != nil {
			return e
		}
		if e = tx.Raw(`SELECT DISTINCT 'p' ptype,CAST(r.id AS CHAR) v0,mr.path v1,mr.method v2
 FROM admin_role_menu rm JOIN admin_role r ON r.id=rm.role_id AND r.status=1
 JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1 JOIN admin_menu_resource mr ON mr.menu_id=m.id
`).Scan(&expected).Error; e != nil {
			return e
		}
		// 分开读取，避免旧表排序规则与当前连接默认字符集不同导致 UNION 失败。
		var groups []rule
		if e = tx.Raw(`SELECT DISTINCT 'g' ptype, ur.user_id v0,ur.role_id v1
 FROM admin_user_role ur JOIN admin_user u ON u.id=ur.user_id JOIN admin_role r ON r.id=ur.role_id`).Scan(&groups).Error; e != nil {
			return e
		}
		expected = append(expected, groups...)
		missing := map[rule]bool{}
		for _, r := range expected {
			missing[r] = true
		}
		for _, r := range actual {
			if !missing[r] {
				issues = append(issues, fmt.Errorf("额外或重复策略 %s %s %s %s", r.Ptype, r.V0, r.V1, r.V2))
				continue
			}
			delete(missing, r)
			if r.Ptype == "p" {
				_, e = old.AddPolicy(r.V0, r.V1, r.V2)
			} else {
				_, e = old.AddGroupingPolicy(r.V0, r.V1)
			}
			if e != nil {
				return e
			}
		}
		for r := range missing {
			issues = append(issues, fmt.Errorf("策略缺失 %s %s %s %s", r.Ptype, r.V0, r.V1, r.V2))
		}
		var users []model.AdminUser
		if e = tx.Select("id,status,is_admin").Find(&users).Error; e != nil {
			return e
		}
		for _, user := range users {
			for _, op := range access.System.Methods {
				if op.Permission == "" {
					continue
				}
				checked++
				if user.Status != 1 || user.IsAdmin == 1 {
					continue
				}
				a, e := old.Enforce(strconv.FormatInt(user.ID, 10), strings.Replace(op.Path, ":id", "1", 1), op.Method)
				if e != nil {
					return e
				}
				b, e := middleware.Allowed(tx, user.ID, op.Permission, false)
				if e != nil {
					return e
				}
				if a != b {
					issues = append(issues, fmt.Errorf("账号 %d %s casbin=%t rbac=%t", user.ID, op.Permission, a, b))
				}
			}
		}
		return errors.Join(issues...)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return checked, e
}
