package dao

import (
	"context"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/pkg/errors"
)

var AdminUserLoginLog = &adminUserLoginLog{}

type adminUserLoginLog struct{}

func (*adminUserLoginLog) Create(ctx context.Context, log *model.AdminUserLoginLog) error {
	if err := cli.Session(ctx).Create(log).Error; err != nil {
		return errors.Wrapf(err, "AdminUserLoginLog.create error")
	}
	return nil
}
