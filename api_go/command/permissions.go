package command

import (
	"errors"
	"fmt"

	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/spf13/cobra"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigratePermissions 回填已知路由的权限编码，保留未知资源供审计。
var MigratePermissions = &cobra.Command{Use: "migrate_permissions", Short: "为旧库补齐权限编码", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
	if err := migratePermissions(cli.CfDb); err != nil {
		return err
	}
	cmd.Println("已回填已知权限，请运行 audit_permissions 核对权限编码")
	return nil
}}

// AuditPermissions 只读核对菜单资源与服务端声明，发现未映射或冲突时失败。
var AuditPermissions = &cobra.Command{Use: "audit_permissions", Short: "只读核对菜单资源与权限编码", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
	n, e := auditPermissions(cli.CfDb)
	cmd.Printf("已核对 %d 条菜单资源\n", n)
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

// auditPermissions 按同一次查询的资源快照报告全部异常，避免误将空权限码当作有效映射。
func auditPermissions(db *gorm.DB) (int, error) {
	var resources []model.AdminMenuResource
	if err := db.Find(&resources).Error; err != nil {
		return 0, err
	}
	var issues []error
	for _, r := range resources {
		if key := access.Permission(r.Method, r.Path); key == "" || key != r.Permission {
			issues = append(issues, fmt.Errorf("资源 %d 未映射或编码不符", r.ID))
		}
	}
	return len(resources), errors.Join(issues...)
}
