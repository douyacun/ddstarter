package dao

import (
	"context"

	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
)

// AdminUserRole 提供账号角色数据访问，使用调用方上下文中的连接。
var AdminUserRole = &adminUserRole{}

type adminUserRole struct{}

// FindByUserIds 批量读取账号角色，用于分页结果合并和写入前的范围核验。
func (a *adminUserRole) FindByUserIds(ctx context.Context, userIds ...int64) (list AdminUserRoleList, err error) {
	list = make(AdminUserRoleList, 0)
	if err = cli.Session(ctx).Where("user_id in ?", userIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminUserRole.FindByUserId")
	}
	return list, nil
}

// DeleteByUserId 清空一个账号的角色绑定，调用方同步处理兼容分组。
func (a *adminUserRole) DeleteByUserId(ctx context.Context, userId int64) error {
	if err := cli.Session(ctx).Where("user_id = ?", userId).Delete(&model.AdminUserRole{}).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.DeleteByUserId")
	}
	return nil
}

// DeleteByRoleIds 移除指定账号的部分角色，保留其余绑定。
func (a *adminUserRole) DeleteByRoleIds(ctx context.Context, userId int64, RoleIds []int64) error {
	if err := cli.Session(ctx).Where("user_id = ? and role_id in ?", userId, RoleIds).Delete(&model.AdminUserRole{}).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.DeleteByUserId")
	}
	return nil
}

// BatchCreate 批量写入账号角色绑定，空集合不执行写入。
func (a *adminUserRole) BatchCreate(ctx context.Context, list AdminUserRoleList) error {
	if len(list) == 0 {
		return nil
	}
	if err := cli.Session(ctx).Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminUserRole.BatchCreate")
	}
	return nil
}

// Message 将账号角色转换为协议消息。
func (a *adminUserRole) Message(in *model.AdminUserRole) *pb.UserRole {
	return &pb.UserRole{
		UserId:   in.UserID,
		RoleId:   in.RoleID,
		RoleName: "",
	}
}

// AdminUserRoleList 保存同一次查询的账号角色记录。
type AdminUserRoleList []*model.AdminUserRole

// GetRoleIdList 提取关联角色编号，供批量查询使用。
func (list AdminUserRoleList) GetRoleIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.RoleID)
	}
	return res
}

// GetRoleIdMap 以角色编号索引单个账号的绑定。
func (list AdminUserRoleList) GetRoleIdMap() map[int64]*model.AdminUserRole {
	res := make(map[int64]*model.AdminUserRole)
	for _, v := range list {
		res[v.RoleID] = v
	}
	return res
}

// Message 将账号角色集合按原顺序转换为协议列表。
func (list AdminUserRoleList) Message() []*pb.UserRole {
	res := make([]*pb.UserRole, 0, len(list))
	for _, v := range list {
		res = append(res, AdminUserRole.Message(v))
	}
	return res
}

// GroupByUserId 按账号合并角色名称，角色资料缺失时保留绑定并留空名称。
func (list AdminUserRoleList) GroupByUserId(RoleList AdminRoleList) map[int64][]*pb.UserRole {
	res := make(map[int64][]*pb.UserRole)
	roleIdMap := RoleList.GetIdMap()
	for _, v := range list {
		if _, ok := res[v.UserID]; !ok {
			res[v.UserID] = make([]*pb.UserRole, 0)
		}
		roleName := ""
		if role, ok := roleIdMap[v.RoleID]; ok {
			roleName = role.Name
		}

		res[v.UserID] = append(res[v.UserID], &pb.UserRole{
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
