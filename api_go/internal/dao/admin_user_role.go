package dao

import (
	"context"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"

	"github.com/pkg/errors"
)

var AdminUserRole = &adminUserRole{}

type adminUserRole struct{}

func (a *adminUserRole) FindByUserIds(ctx context.Context, userIds ...int64) (list AdminUserRoleList, err error) {
	list = make(AdminUserRoleList, 0)
	if err = cli.Session(ctx).Where("user_id in ?", userIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminUserRole.FindByUserId")
	}
	return list, nil
}

func (a *adminUserRole) DeleteByUserId(ctx context.Context, userId int64) error {
	if err := cli.Session(ctx).Where("user_id = ?", userId).Delete(&model.AdminUserRole{}).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.DeleteByUserId")
	}
	return nil
}

func (a *adminUserRole) DeleteByRoleIds(ctx context.Context, userId int64, RoleIds []int64) error {
	if err := cli.Session(ctx).Where("user_id = ? and role_id in ?", userId, RoleIds).Delete(&model.AdminUserRole{}).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.DeleteByUserId")
	}
	return nil
}

func (a *adminUserRole) BatchCreate(ctx context.Context, list AdminUserRoleList) error {
	if len(list) == 0 {
		return nil
	}
	if err := cli.Session(ctx).Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.BatchCreate")
	}
	return nil
}

func (a *adminUserRole) FromEtyList(userId int64, in entity.AdminUserRoleList) AdminUserRoleList {
	res := make(AdminUserRoleList, 0, len(in))
	for _, v := range in {
		res = append(res, &model.AdminUserRole{
			RoleID: v.RoleId,
			UserID: userId,
		})
	}
	return res
}

func (a *adminUserRole) ToEty(in *model.AdminUserRole) *entity.AdminUserRole {
	return &entity.AdminUserRole{
		UserId:   in.UserID,
		RoleId:   in.RoleID,
		RoleName: "",
	}
}

type AdminUserRoleList []*model.AdminUserRole

func (list AdminUserRoleList) GetRoleIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.RoleID)
	}
	return res
}

func (list AdminUserRoleList) GetRoleIdMap() map[int64]*model.AdminUserRole {
	res := make(map[int64]*model.AdminUserRole)
	for _, v := range list {
		res[v.RoleID] = v
	}
	return res
}

func (list AdminUserRoleList) ToEty() entity.AdminUserRoleList {
	res := make(entity.AdminUserRoleList, 0, len(list))
	for _, v := range list {
		res = append(res, AdminUserRole.ToEty(v))
	}
	return res
}

func (list AdminUserRoleList) GroupByUserId(RoleList AdminRoleList) map[int64]entity.AdminUserRoleList {
	res := make(map[int64]entity.AdminUserRoleList)
	roleIdMap := RoleList.GetIdMap()
	for _, v := range list {
		if _, ok := res[v.UserID]; !ok {
			res[v.UserID] = make(entity.AdminUserRoleList, 0)
		}
		roleName := ""
		if role, ok := roleIdMap[v.RoleID]; ok {
			roleName = role.Name
		}

		res[v.UserID] = append(res[v.UserID], &entity.AdminUserRole{
			UserId:   v.UserID,
			RoleId:   v.RoleID,
			RoleName: roleName,
		})
	}
	return res
}

// CountAccounts 按角色编号统计未删除的关联账号，含停用账号；多角色账号在本角色只算一次。
// 返回查询错误时调用方不得将结果解释为无人受影响。这里只统计绑定关系，不推断最终权限。
func (a *adminUserRole) CountAccounts(ctx context.Context, roleID int64) (int64, error) {
	var count int64
	err := cli.Session(ctx).Table("admin_user_role AS ur").
		Joins("JOIN admin_user AS u ON u.id = ur.user_id").
		Where("ur.role_id = ? AND u.status >= 0", roleID).
		Distinct("ur.user_id").Count(&count).Error
	return count, errors.Wrap(err, "统计角色关联账号")
}
