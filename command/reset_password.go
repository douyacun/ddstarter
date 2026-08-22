package command

import (
	"context"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
)

var (
	resetUsername = "admin"
	resetPassword = "123456"
)

var ResetPassword = &cobra.Command{
	Use:   "reset_password",
	Short: "reset an admin user password, or initialize the default admin",
	RunE: func(cmd *cobra.Command, args []string) error {
		if resetUsername == "" || resetPassword == "" {
			return errors.New("username and password are required")
		}

		ctx := context.Background()
		var user model.AdminUser
		err := cli.CfDb.WithContext(ctx).Where("username = ?", resetUsername).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			hash, err := sensitive.IPasswordImpl.Encrypt(resetPassword)
			if err != nil {
				return err
			}
			user = model.AdminUser{
				Username: resetUsername,
				Name:     resetUsername,
				Password: hash,
				Status:   1,
				IsAdmin:  1,
				Remark:   "initialized by reset_password",
			}
			if err = cli.CfDb.WithContext(ctx).Create(&user).Error; err != nil {
				return err
			}
			cli.Logger.Infof("initialized admin user %s", resetUsername)
			return nil
		}
		if err != nil {
			return err
		}

		hash, err := sensitive.IPasswordImpl.Encrypt(resetPassword)
		if err != nil {
			return err
		}
		if err = cli.CfDb.WithContext(ctx).Model(&model.AdminUser{}).
			Where("id = ?", user.ID).Update("password", hash).Error; err != nil {
			return err
		}
		cli.Logger.Infof("reset password for admin user %s", resetUsername)
		return nil
	},
}

func init() {
	ResetPassword.Flags().StringVar(&resetUsername, "username", resetUsername, "admin username")
	ResetPassword.Flags().StringVar(&resetPassword, "password", resetPassword, "new password")
}
