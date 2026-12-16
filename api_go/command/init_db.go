package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/utils/sensitive"
	"ddstarter/api_go/scripts"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// InitDB 在独立空库安装基础结构并创建初始管理员，非空库拒绝执行。
var InitDB = &cobra.Command{
	Use:   "init_db",
	Short: "仅初始化已创建的 MySQL 空库，管理员 admin 的密码从 DDSTARTER_ADMIN_PASSWORD 读取",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := initializeDB(cli.CfDb.WithContext(cmd.Context()), os.Getenv("DDSTARTER_ADMIN_PASSWORD")); err != nil {
			return err
		}
		cmd.Println("初始化完成，已创建管理员 admin")
		return nil
	},
}

// execScript 只处理内嵌的固定格式脚本，语句以分号和换行结束，不开启驱动的多语句执行。
func execScript(db *gorm.DB, script string) error {
	for i, stmt := range strings.Split(strings.ReplaceAll(script, "\r\n", "\n"), ";\n") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("第 %d 条语句失败: %w", i+1, err)
		}
	}
	return nil
}

// initializeDB 先验证口令及空库，再创建表。MySQL DDL 会隐式提交，不能依赖回滚，
// 因此不使用 DROP 或 IF NOT EXISTS，竞争初始化时只有首条建表成功者能继续。
// 基础数据、管理员和权限在同一事务内写入，失败时保留表结构供排查。
func initializeDB(db *gorm.DB, password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("请设置 DDSTARTER_ADMIN_PASSWORD")
	}
	hash, err := sensitive.IPasswordImpl.Encrypt(password)
	if err != nil {
		return err
	}
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return err
	}
	if len(tables) > 0 {
		return errors.New("目标数据库非空，已停止初始化")
	}
	if err := execScript(db, scripts.Schema); err != nil {
		return fmt.Errorf("建表失败，请检查已创建的表: %w", err)
	}
	if _, err := gormadapter.NewAdapterByDB(db); err != nil {
		return fmt.Errorf("创建 Casbin 策略表失败: %w", err)
	}
	// 不将带密码摘要的 SQL 写入调试日志。
	err = db.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		if err := execScript(tx, scripts.Seed); err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO admin_user (id,username,name,password,status,is_admin) VALUES (1,'admin','admin',?,1,1)", hash).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO admin_user_role (user_id,role_id) VALUES (1,1)").Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO casbin_rule(ptype,v0,v1,v2,v3,v4,v5) VALUES ('g','1','1','','','','')").Error; err != nil {
			return err
		}
		return dao.RebuildRolePolicies(tx, 1)
	})
	if err != nil {
		return fmt.Errorf("基础数据事务失败，请检查已创建的表: %w", err)
	}
	return nil
}
