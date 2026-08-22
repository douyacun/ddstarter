package dao

import (
	"context"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"
	"github.com/pkg/errors"
	"gorm.io/gorm"
	"time"
)

//var Admin = &model.Admin{}

var AdminUser = &adminUser{}

type adminUser model.AdminUser

func (*adminUser) Search(ctx context.Context, query *entity.AdminUserQuery) (total int64, list AdminUserList, err error) {
	db := cli.Session(ctx).Model(&model.AdminUser{}).Where("status >= 0")
	if query.Status != nil {
		db.Where("status = ?", *query.Status)
	}
	if query.Username != "" {
		db.Where("username like ?", "%"+query.Username+"%")
	}
	if query.Name != "" {
		db.Where("name like ?", "%"+query.Name+"%")
	}
	if err = db.Count(&total).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminUser.Search.count")
	}

	if total == 0 {
		return 0, nil, nil
	}

	if err = db.Offset((query.Current - 1) * query.PageSize).Limit(query.PageSize).Find(&list).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminUser.search.find")
	}
	return total, list, nil
}

func (a *adminUser) GetByUserName(ctx context.Context, userName string) (admin *model.AdminUser, err error) {
	if err = cli.Session(ctx).Where("username=? and status = 1", userName).First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "adminUser.GetByUserName")
	}
	return admin, nil
}

func (a *adminUser) GetByUserId(ctx context.Context, userId int64) (admin *model.AdminUser, err error) {
	if err = cli.Session(ctx).Where("id = ?", userId).First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "adminUser.GetByUserId")
	}
	return admin, nil
}

func (a *adminUser) Create(ctx context.Context, ety *entity.AdminUser) error {
	data, err := a.FromEty(ety)
	if err != nil {
		return err
	}
	if err := cli.Session(ctx).Create(data).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Create")
	}
	ety.ID = data.ID
	return nil
}

func (a *adminUser) Update(ctx context.Context, ety *entity.AdminUser, fields []interface{}) error {
	if ety.ID == 0 {
		return nil
	}
	data, err := a.FromEty(ety)
	if err != nil {
		return err
	}
	if len(fields) == 0 {
		fields = []interface{}{"name", "email", "phone", "status", "remark"}
	}
	if ety.Password != "" {
		fields = append(fields, "password")
	}
	if err := cli.Session(ctx).Select("id", fields...).Where("id = ?", ety.ID).Updates(data).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Update")
	}
	return nil
}

func (a *adminUser) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminUser{}).Where("id = ?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Delete")
	}
	return nil
}

func (a *adminUser) FromEty(in *entity.AdminUser) (*model.AdminUser, error) {
	password := in.Password
	if password != "" {
		var err error
		password, err = sensitive.IPasswordImpl.Encrypt(password)
		if err != nil {
			return nil, err
		}
	}
	return &model.AdminUser{
		ID:       in.ID,
		Username: in.Username,
		Name:     in.Name,
		Password: password,
		Email:    in.Email,
		Phone:    in.Phone,
		Status:   in.Status,
		Remark:   in.Remark,
	}, nil
}

func (a *adminUser) ToEty(in *model.AdminUser) *entity.AdminUser {
	return &entity.AdminUser{
		ID:        in.ID,
		Username:  in.Username,
		Name:      in.Name,
		Email:     in.Email,
		Phone:     in.Phone,
		Status:    in.Status,
		Remark:    in.Remark,
		CreatedAt: in.CreatedAt.Format(time.DateTime),
		UpdatedAt: in.UpdatedAt.Format(time.DateTime),
	}
}

type AdminUserList []*model.AdminUser

func (list AdminUserList) GetIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.ID)
	}
	return res
}

func (list AdminUserList) ToEty() entity.AdminUserList {
	res := make(entity.AdminUserList, 0)
	for _, v := range list {
		res = append(res, AdminUser.ToEty(v))
	}
	return res
}
