package dao

import (
	"context"
	"time"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"

	"github.com/pkg/errors"
)

var AdminMenuResource = &_adminMenuResource{}

type _adminMenuResource struct{}

func (a *_adminMenuResource) FindByMenuIds(ctx context.Context, menuIds ...int64) (AdminMenuResourceList, error) {
	list := make(AdminMenuResourceList, 0)
	if err := cli.Session(ctx).Where("menu_id in ?", menuIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminMenuResource.FindByMenuIds")
	}
	return list, nil
}

func (a *_adminMenuResource) BatchCreate(ctx context.Context, list AdminMenuResourceList) error {
	if len(list) == 0 {
		return nil
	}
	if err := cli.Session(ctx).Model(&model.AdminMenuResource{}).Select("menu_id", "method", "path").Create(list).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.BatchCreate")
	}
	return nil
}

func (a *_adminMenuResource) DeleteByMenuId(ctx context.Context, menuId int64) error {
	if err := cli.Session(ctx).Where("menu_id = ?", menuId).Delete(&model.AdminMenuResource{}).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.DeleteByMenuId")
	}
	return nil
}

func (a *_adminMenuResource) DeleteByIds(ctx context.Context, ids ...int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := cli.Session(ctx).Where("id in ?", ids).Delete(&model.AdminMenuResource{}).Error; err != nil {
		return errors.Wrapf(err, "AdminMenuResource.DeleteByIds")
	}
	return nil
}

func (a *_adminMenuResource) ToEty(in *model.AdminMenuResource) *entity.AdminMenuResource {
	res := &entity.AdminMenuResource{
		ID:        in.ID,
		MenuID:    in.MenuID,
		Method:    in.Method,
		Path:      in.Path,
		CreatedAt: in.CreatedAt.Format(time.DateTime),
		UpdatedAt: in.UpdatedAt.Format(time.DateTime),
	}
	return res
}

func (a *_adminMenuResource) FromEty(in *entity.AdminMenuResource) *model.AdminMenuResource {
	return &model.AdminMenuResource{
		ID:     in.ID,
		MenuID: in.MenuID,
		Method: in.Method,
		Path:   in.Path,
	}
}

func (a *_adminMenuResource) FromEtyList(in entity.AdminMenuResourceList, menuId int64) AdminMenuResourceList {
	res := make(AdminMenuResourceList, 0, len(in))
	for _, item := range in {
		item.MenuID = menuId
		res = append(res, AdminMenuResource.FromEty(item))
	}
	return res
}

type AdminMenuResourceList []*model.AdminMenuResource

func (list AdminMenuResourceList) ToEty() entity.AdminMenuResourceList {
	res := make(entity.AdminMenuResourceList, 0, len(list))
	for _, item := range list {
		res = append(res, AdminMenuResource.ToEty(item))
	}
	return res
}

func (list AdminMenuResourceList) GetMethodPathMap() map[string]*model.AdminMenuResource {
	res := make(map[string]*model.AdminMenuResource)
	for _, item := range list {
		res[item.Method+item.Path] = item
	}
	return res
}

func (list AdminMenuResourceList) GetIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, item := range list {
		res = append(res, item.ID)
	}
	return res
}
