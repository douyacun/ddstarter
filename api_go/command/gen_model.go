// Package command 负责命令装配、启动检查和显式运维操作。
package command

import (
	"ddstarter/api_go/internal/cli"

	"github.com/spf13/cobra"
	"gorm.io/gen"
	"gorm.io/gorm"
)

// GenModel 从显式选定的业务库生成业务表模型，忽略不可写的生成列。
var GenModel = &cobra.Command{
	Use:   "gen_model",
	Short: "从当前数据库重新生成基础模型",

	Run: func(cmd *cobra.Command, args []string) {
		g := gen.NewGenerator(gen.Config{
			OutPath:      "./internal/query",
			ModelPkgPath: "./internal/model",
		})

		g.WithDataTypeMap(map[string]func(gorm.ColumnType) string{
			"tinyint": func(columnType gorm.ColumnType) string {
				return "int32"
			},
			"date": func(ct gorm.ColumnType) string {
				if nullable, ok := ct.Nullable(); ok && nullable {
					return "*time.Time"
				}
				return "time.Time"
			},
			"datetime": func(ct gorm.ColumnType) string {
				if nullable, ok := ct.Nullable(); ok && nullable {
					return "*time.Time"
				}
				return "time.Time"
			},
			"timestamp": func(ct gorm.ColumnType) string {
				if nullable, ok := ct.Nullable(); ok && nullable {
					return "*time.Time"
				}
				return "time.Time"
			},
		})

		g.UseDB(cli.CfDb)

		tableNames := []string{
			"admin_user",
			"admin_menu",
			"admin_menu_resource",
			"admin_role",
			"admin_role_menu",
			"admin_user_role",
			"admin_user_login_log",
			"admin_session", "admin_audit", "admin_option",
			"admin_agent_role",
			"member_account", "member_session", "member_identity", "member_file",
			"admin_agent_confirmation",
		}
		for _, tableName := range tableNames {
			// active_code 是 MySQL 生成列，不能写入新增或修改语句。
			if tableName == "admin_role" {
				g.GenerateModel(tableName, gen.FieldIgnore("active_code"))
				continue
			}
			g.GenerateModel(tableName)
		}

		g.Execute()
	},
}
