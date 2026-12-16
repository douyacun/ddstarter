package main

import (
	"github.com/go-admin-prime/go_admin_prime/command"

	"github.com/spf13/cobra"
)

// @title go_admin_prime api
// @version 1.0
// @description 接口文档

// @contact.name daning
// @contact.url https://github.com/go-admin-prime/go_admin_prime

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:8080
// @BasePath /
// @schemes http
func main() {
	var rootCmd = &cobra.Command{
		Use: "app",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			command.Before()
			return nil
		},
	}
	rootCmd.AddCommand(command.GenModel)
	rootCmd.AddCommand(command.ResetPassword)
	rootCmd.AddCommand(command.ServerCmd)
	rootCmd.Execute()
}
