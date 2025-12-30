package dao

import (
	"context"
	"time"

	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"

	"github.com/pkg/errors"
	"gorm.io/gorm"
)

var AdminRole = &_adminRole{}

type _adminRole struct{}

func (a *_adminRole) Search(ctx context.Context, query *entity.AdminRoleQuery) (total int64, list AdminRoleList, err error) {
	list = make(AdminRoleList, 0)
	db := cli.Session(ctx).Model(&model.AdminRole{}).Where("status >= 0")
	if query.Code != "" {
		db.Where("code like ?", "%"+query.Code+"%")
	}
	if query.Name != "" {
		db.Where("name like ?", "%"+query.Name+"%")
	}

	if err = db.Count(&total).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminRole.Search.count")
	}
	if total == 0 {
		return 0, nil, nil
	}

	if err = db.Offset((query.Current - 1) * query.PageSize).Limit(query.PageSize).Order("created_at desc").Find(&list).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminRole.Search.find")
	}
	return total, list, nil
}

func (a *_adminRole) FindByRoleIds(ctx context.Context, roleIds ...int64) (list AdminRoleList, err error) {
	list = make(AdminRoleList, 0)
	if err = cli.Session(ctx).Where("id in (?)", roleIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminRole.FindByRoleIds")
	}
	return list, nil
}

func (a *_adminRole) Create(ctx context.Context, role *entity.AdminRole) error {
	m := a.FromEty(role)
	if err := cli.Session(ctx).Create(m).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Create.create")
	}
	role.ID = m.ID
	return nil
}

func (a *_adminRole) Update(ctx context.Context, role *entity.AdminRole) error {
	m := a.FromEty(role)
	if err := cli.Session(ctx).Where("id=?", role.ID).Select("code", "name", "description", "sequence", "status").Updates(m).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Update")
	}
	return nil
}

func (a *_adminRole) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminRole{}).Where("id=?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Delete")
	}
	return nil
}

func (a *_adminRole) GetById(ctx context.Context, id int64) (data *model.AdminRole, err error) {
	data = &model.AdminRole{}
	if err = cli.Session(ctx).Where("id=?", id).First(data).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "AdminRole.GetById.err")
	}
	return data, nil
}

func (a *_adminRole) ToEty(in *model.AdminRole) *entity.AdminRole {
	return &entity.AdminRole{
		ID:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Status:      in.Status,
		CreatedAt:   in.CreatedAt.Format(time.DateTime),
		UpdatedAt:   in.UpdatedAt.Format(time.DateTime),
	}
}

func (a *_adminRole) FromEty(in *entity.AdminRole) *model.AdminRole {
	return &model.AdminRole{
		ID:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Status:      in.Status,
	}
}

type AdminRoleList []*model.AdminRole

func (list AdminRoleList) ToEty() entity.AdminRoleList {
	res := make(entity.AdminRoleList, 0, len(list))
	for _, role := range list {
		res = append(res, AdminRole.ToEty(role))
	}
	return res
}

func (list AdminRoleList) GetIdMap() map[int64]*model.AdminRole {
	res := map[int64]*model.AdminRole{}
	for _, role := range list {
		res[role.ID] = role
	}
	return res
}
