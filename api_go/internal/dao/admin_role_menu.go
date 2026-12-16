package dao

import (
	"context"
	"time"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
)

// AdminRoleMenu 提供角色菜单数据访问，使用调用方上下文中的连接。
var AdminRoleMenu = &_adminRoleMenu{}

type _adminRoleMenu struct{}

// FindByRoleIds 按角色编号批量读取关联数据，查询失败不应视为无绑定。
func (a *_adminRoleMenu) FindByRoleIds(ctx context.Context, roleIds ...int64) (AdminRoleMenuList, error) {
	list := make(AdminRoleMenuList, 0)
	if err := cli.Session(ctx).Where("role_id in ?", roleIds).Find(&list).Error; err != nil {
		return list, errors.Wrapf(err, "AdminRoleMenu.FindByRoleIds")
	}
	return list, nil
}

// FindByMenuIds 按菜单编号批量读取绑定，使用调用方上下文中的事务。
func (a *_adminRoleMenu) FindByMenuIds(ctx context.Context, menuIds ...int64) (AdminRoleMenuList, error) {
	list := make(AdminRoleMenuList, 0)
	if err := cli.Session(ctx).Where("role_id > 0 and menu_id in ?", menuIds).Find(&list).Error; err != nil {
		return list, errors.Wrapf(err, "AdminRoleMenu.FindByMenuIds")
	}
	return list, nil
}

// BatchCreate 批量写入角色菜单绑定，空集合不执行写入。
func (a *_adminRoleMenu) BatchCreate(ctx context.Context, list AdminRoleMenuList) error {
	if err := cli.Session(ctx).Model(&model.AdminRoleMenu{}).Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.BatchCreate")
	}
	return nil
}

// DeleteByRoleId 在角色删除事务中清理该角色的菜单绑定。
func (a *_adminRoleMenu) DeleteByRoleId(ctx context.Context, roleId int64) error {
	if err := cli.Session(ctx).Where("role_id = ?", roleId).Delete(&model.AdminRoleMenu{}).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.DeleteByRoleId")
	}
	return nil
}

// DeleteByRoleMenuIds 仅删除目标角色与指定菜单之间的关系。
func (a *_adminRoleMenu) DeleteByRoleMenuIds(ctx context.Context, roleId int64, menuIDs ...int64) error {
	if err := cli.Session(ctx).Where("role_id = ? and menu_id in ?", roleId, menuIDs).Delete(&model.AdminRoleMenu{}).Error; err != nil {
		return errors.Wrapf(err, "AdminRoleMenu.DeleteByRoleMenuIds")
	}
	return nil
}

// Message 将角色菜单转换为协议消息。
func (a *_adminRoleMenu) Message(in *model.AdminRoleMenu) *pb.RoleMenu {
	return &pb.RoleMenu{
		RoleId:    in.RoleID,
		MenuId:    in.MenuID,
		CreatedAt: in.CreatedAt.Format(time.DateTime),
	}
}

// AdminRoleMenuList 保存同一次查询的角色菜单记录。
type AdminRoleMenuList []*model.AdminRoleMenu

// Message 将角色菜单集合按原顺序转换为协议列表。
func (list AdminRoleMenuList) Message() []*pb.RoleMenu {
	res := make([]*pb.RoleMenu, 0, len(list))

	for _, v := range list {
		res = append(res, AdminRoleMenu.Message(v))
	}
	return res
}

// GetMenuIdList 返回全部绑定的菜单编号，供版本计算和授权比较。
func (list AdminRoleMenuList) GetMenuIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.MenuID)
	}
	return res
}

// GetRoleIds 提取需要重建兼容策略的角色编号。
func (list AdminRoleMenuList) GetRoleIds() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.RoleID)
	}
	return res
}

// GetMenuIdMap 以菜单编号索引同一角色的绑定，供增量更新使用。
func (list AdminRoleMenuList) GetMenuIdMap() map[int64]*model.AdminRoleMenu {
	res := map[int64]*model.AdminRoleMenu{}
	for _, v := range list {
		res[v.MenuID] = v
	}
	return res
}
