package main

import (
	"github.com/go-admin-prime/go_admin_prime/command"

	"github.com/spf13/cobra"
)

func main() {
	var rootCmd = &cobra.Command{
		Use: "app",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			command.Before()
			return nil
		},
	}
	rootCmd.AddCommand(command.GenModel)
	rootCmd.AddCommand(command.ServerCmd)
	rootCmd.Execute()
}
