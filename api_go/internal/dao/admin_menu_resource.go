package dao

import (
	"context"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
)

// AdminMenuResource 提供菜单资源数据访问，使用调用方上下文中的连接。
var AdminMenuResource = &_adminMenuResource{}

type _adminMenuResource struct{}

// FindByMenuIds 按菜单编号批量读取绑定，使用调用方上下文中的事务。
func (a *_adminMenuResource) FindByMenuIds(ctx context.Context, menuIds ...int64) (AdminMenuResourceList, error) {
	list := make(AdminMenuResourceList, 0)
	if err := cli.Session(ctx).Where("menu_id in ?", menuIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminMenuResource.FindByMenuIds")
	}
	return list, nil
}

// BatchCreate 批量写入菜单资源绑定，空集合不执行写入，权限编码按服务端路由重新计算。
func (a *_adminMenuResource) BatchCreate(ctx context.Context, list AdminMenuResourceList) error {
	if len(list) == 0 {
		return nil
	}
	for _, resource := range list {
		resource.Permission = access.Permission(resource.Method, resource.Path)
	}
	if err := cli.Session(ctx).Model(&model.AdminMenuResource{}).Select("menu_id", "method", "path", "permission").Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.BatchCreate")
	}
	return nil
}

// DeleteByMenuId 在调用方事务中清除指定菜单的所有资源。
func (a *_adminMenuResource) DeleteByMenuId(ctx context.Context, menuId int64) error {
	if err := cli.Session(ctx).Where("menu_id = ?", menuId).Delete(&model.AdminMenuResource{}).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.DeleteByMenuId")
	}
	return nil
}

// DeleteByIds 仅移除指定资源行，保留其他菜单授予的同一操作。
func (a *_adminMenuResource) DeleteByIds(ctx context.Context, ids ...int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := cli.Session(ctx).Where("id in ?", ids).Delete(&model.AdminMenuResource{}).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.DeleteByIds")
	}
	return nil
}

// Message 将菜单资源转换为协议消息。
func (a *_adminMenuResource) Message(in *model.AdminMenuResource) *pb.MenuResource {
	res := &pb.MenuResource{
		Id:         in.ID,
		MenuId:     in.MenuID,
		Method:     in.Method,
		Permission: in.Permission,
		Path:       in.Path,
	}
	return res
}

// AdminMenuResourceList 保存同一次查询的菜单资源记录。
type AdminMenuResourceList []*model.AdminMenuResource

// Message 将菜单资源集合按原顺序转换为协议列表。
func (list AdminMenuResourceList) Message() []*pb.MenuResource {
	res := make([]*pb.MenuResource, 0, len(list))
	for _, item := range list {
		res = append(res, AdminMenuResource.Message(item))
	}
	return res
}

// GetMethodPathMap 按方法与路径索引同一菜单的既有资源，供保存时计算差集。
func (list AdminMenuResourceList) GetMethodPathMap() map[string]*model.AdminMenuResource {
	res := make(map[string]*model.AdminMenuResource)
	for _, item := range list {
		res[item.Method+item.Path] = item
	}
	return res
}

// GetIdList 提取主键供后续批量操作，保持原集合顺序。
func (list AdminMenuResourceList) GetIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, item := range list {
		res = append(res, item.ID)
	}
	return res
}
