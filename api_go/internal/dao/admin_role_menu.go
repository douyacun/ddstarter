package dao

import (
	"context"
	"time"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"

	"github.com/pkg/errors"
)

var AdminRoleMenu = &_adminRoleMenu{}

type _adminRoleMenu struct{}

func (a *_adminRoleMenu) FindByRoleIds(ctx context.Context, roleIds ...int64) (AdminRoleMenuList, error) {
	list := make(AdminRoleMenuList, 0)
	if err := cli.Session(ctx).Where("role_id in ?", roleIds).Find(&list).Error; err != nil {
		return list, errors.Wrapf(err, "AdminRoleMenu.FindByRoleIds")
	}
	return list, nil
}

func (a *_adminRoleMenu) FindByMenuIds(ctx context.Context, menuIds ...int64) (AdminRoleMenuList, error) {
	list := make(AdminRoleMenuList, 0)
	if err := cli.Session(ctx).Where("role_id > 0 and menu_id in ?", menuIds).Find(&list).Error; err != nil {
		return list, errors.Wrapf(err, "AdminRoleMenu.FindByMenuIds")
	}
	return list, nil
}

func (a *_adminRoleMenu) BatchCreate(ctx context.Context, list AdminRoleMenuList) error {
	if err := cli.Session(ctx).Model(&model.AdminRoleMenu{}).Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.BatchCreate")
	}
	return nil
}

func (a *_adminRoleMenu) DeleteByRoleId(ctx context.Context, roleId int64) error {
	if err := cli.Session(ctx).Where("role_id = ?", roleId).Delete(&model.AdminRoleMenu{}).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.DeleteByRoleId")
	}
	return nil
}

func (a *_adminRoleMenu) DeleteByRoleMenuIds(ctx context.Context, roleId int64, menuIDs ...int64) error {
	if err := cli.Session(ctx).Where("role_id = ? and menu_id in ?", roleId, menuIDs).Delete(&model.AdminRoleMenu{}).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.DeleteByRoleMenuIds")
	}
	return nil
}

func (a *_adminRoleMenu) ToEty(in *model.AdminRoleMenu) *entity.AdminRoleMenu {
	return &entity.AdminRoleMenu{
		RoleID:    in.RoleID,
		MenuID:    in.MenuID,
		CreatedAt: in.CreatedAt.Format(time.DateTime),
	}
}

func (a *_adminRoleMenu) FromEtyList(roleId int64, in entity.AdminRoleMenuList) AdminRoleMenuList {
	res := make(AdminRoleMenuList, 0, len(in))
	for _, v := range in {
		res = append(res, &model.AdminRoleMenu{
			RoleID: roleId,
			MenuID: v.MenuID,
		})
	}
	return res
}

type AdminRoleMenuList []*model.AdminRoleMenu

func (list AdminRoleMenuList) ToEty() entity.AdminRoleMenuList {
	res := make(entity.AdminRoleMenuList, 0, len(list))

	for _, v := range list {
		res = append(res, AdminRoleMenu.ToEty(v))
	}
	return res
}

func (list AdminRoleMenuList) GetMenuIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.MenuID)
	}
	return res
}

func (list AdminRoleMenuList) GetRoleIds() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.RoleID)
	}
	return res
}

func (list AdminRoleMenuList) GetMenuIdMap() map[int64]*model.AdminRoleMenu {
	res := map[int64]*model.AdminRoleMenu{}
	for _, v := range list {
		res[v.MenuID] = v
	}
	return res
}
