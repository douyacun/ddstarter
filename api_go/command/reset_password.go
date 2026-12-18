package command

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
)

var (
	resetUsername = "admin"
	resetPassword string
)

// ResetPassword 按登录名重置密码，查无账号时会创建超级管理员。
var ResetPassword = &cobra.Command{
	Use:   "reset_password",
	Short: "重置密码，账号不存在时创建超级管理员",
	RunE: func(cmd *cobra.Command, args []string) error {
		password := resetPassword
		if !cmd.Flags().Changed("password") {
			password = os.Getenv("DDSTARTER_ADMIN_PASSWORD")
		}
		if strings.TrimSpace(resetUsername) == "" || strings.TrimSpace(password) == "" {
			return errors.New("请提供用户名和密码，可通过 DDSTARTER_ADMIN_PASSWORD 设置密码")
		}

		ctx := context.Background()
		var user model.AdminUser
		err := cli.CfDb.WithContext(ctx).Where("username = ?", resetUsername).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			hash, err := sensitive.IPasswordImpl.Encrypt(password)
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
			slog.Info("已创建管理员，编号", "id", user.ID)
			return nil
		}
		if err != nil {
			return err
		}

		hash, err := sensitive.IPasswordImpl.Encrypt(password)
		if err != nil {
			return err
		}
		// 口令更新与撤销会话必须共同提交，避免运维重置后旧设备仍可操作。
		err = cli.CfDb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.AdminUser{}).Where("id=?", user.ID).Update("password", hash).Error; err != nil {
				return err
			}
			if err := tx.Where("user_id=?", user.ID).Delete(&model.AdminSession{}).Error; err != nil {
				return err
			}
			return tx.Create(&model.AdminAudit{Target: user.ID, Operation: "cli/reset_password", Result: "ok"}).Error
		})
		if err != nil {
			return err
		}
		slog.Info("已重置账号密码，编号", "id", user.ID)
		return nil
	},
}

func init() {
	ResetPassword.Flags().StringVar(&resetUsername, "username", resetUsername, "管理员登录名")
	ResetPassword.Flags().StringVar(&resetPassword, "password", resetPassword, "新密码，建议通过 DDSTARTER_ADMIN_PASSWORD 设置")
}
