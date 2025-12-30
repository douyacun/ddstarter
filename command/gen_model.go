package command

import (
	"github.com/go-admin-prime/go_admin_prime/internal/cli"

	"github.com/spf13/cobra"
	"gorm.io/gen"
	"gorm.io/gorm"
)

var GenModel = &cobra.Command{
	Use:   "gen_model",
	Short: "",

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

		//models := make([]interface{}, 0)
		tableNames := []string{
			"admin_user",
			"admin_menu",
			"admin_menu_resource",
			"admin_role",
			"admin_role_menu",
			"admin_user_role",
			"members",
			"member_injurys",
		}
		for _, tableName := range tableNames {
			g.GenerateModel(tableName)
			//models = append(models, )
		}
		//g.ApplyBasic(models...)

		g.Execute()
	},
}
