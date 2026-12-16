package dao

import (
	"context"

	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
)

// AdminUserLoginLog 提供登录日志数据访问，使用调用方上下文中的连接。
var AdminUserLoginLog = &adminUserLoginLog{}

type adminUserLoginLog struct{}

// Create 记录成功登录的账号与来源地址。
func (*adminUserLoginLog) Create(ctx context.Context, log *model.AdminUserLoginLog) error {
	if err := cli.Session(ctx).Create(log).Error; err != nil {
		return errors.Wrapf(err, "AdminUserLoginLog.create error")
	}
	return nil
}
