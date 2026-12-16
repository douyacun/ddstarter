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

var AdminMenu = &_adminMenu{}

type _adminMenu struct{}

func (m *_adminMenu) Search(ctx context.Context, query *entity.AdminMenuQuery) (res MenuList, err error) {
	res = make(MenuList, 0)
	db := cli.Session(ctx).Where("status >= 0")
	if query.Status != nil {
		db.Where("status = ?", *query.Status)
	}
	if len(query.Ids) > 0 {
		db.Where("id IN (?)", query.Ids)
	}
	if err = db.Find(&res).Error; err != nil {
		return nil, errors.Wrapf(err, "menu.all")
	}
	return res, nil
}

func (m *_adminMenu) FindByIds(ctx context.Context, ids ...int64) (res MenuList, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	res = make(MenuList, 0)
	db := cli.Session(ctx).Where("status >= 0").Where("id in ?", ids)
	if err = db.Find(&res).Error; err != nil {
		return nil, errors.Wrapf(err, "menu.all")
	}
	return res, nil
}

func (m *_adminMenu) GetById(ctx context.Context, id int64) (res *model.AdminMenu, err error) {
	res = new(model.AdminMenu)
	if err = cli.Session(ctx).Where("id = ?", id).First(res).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "menu.getById")
	}
	return res, nil
}

func (m *_adminMenu) Create(ctx context.Context, ety *entity.AdminMenu) error {
	data := m.FromEty(ety)
	if err := cli.Session(ctx).Create(data).Error; err != nil {
		return errors.Wrapf(err, "menu.create")
	}
	ety.ID = data.ID
	return nil
}

func (m *_adminMenu) Update(ctx context.Context, ety *entity.AdminMenu) error {
	data := m.FromEty(ety)
	if err := cli.Session(ctx).Select("code", "name", "description", "sequence", "path", "properties", "status").
		Where("id = ?", ety.ID).Updates(data).Error; err != nil {
		return errors.Wrapf(err, "menu.update")
	}
	return nil
}

func (m *_adminMenu) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminMenu{}).Where("id = ?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "menu.delete")
	}
	return nil
}

func (m *_adminMenu) FromEty(in *entity.AdminMenu) *model.AdminMenu {
	return &model.AdminMenu{
		ID:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Type:        in.Type,
		ParentID:    in.ParentID,
		Path:        in.Path,
		Status:      in.Status,
		ParentPath:  in.ParentPath,
	}
}

func (m *_adminMenu) ToEty(in *model.AdminMenu) *entity.AdminMenu {
	res := &entity.AdminMenu{
		ID:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Type:        in.Type,
		ParentID:    in.ParentID,
		Path:        in.Path,
		Status:      in.Status,
		ParentPath:  in.ParentPath,
		CreatedAt:   in.CreatedAt.Format(time.DateTime),
		UpdatedAt:   in.UpdatedAt.Format(time.DateTime),
	}

	return res
}

type MenuList []*model.AdminMenu

func (list MenuList) ToEtyList() entity.AdminMenuList {
	res := make(entity.AdminMenuList, 0)
	for _, v := range list {
		res = append(res, AdminMenu.ToEty(v))
	}
	return res
}

// EnabledForUser 按已启用角色合并菜单集合，隐藏停用项，不改变角色编辑时的原始绑定。
func (m *_adminMenu) EnabledForUser(ctx context.Context, userID int64) (MenuList, error) {
	db := cli.Session(ctx)
	grants := db.Table("admin_user_role ur").Joins("JOIN admin_role r ON r.id=ur.role_id AND r.status=1").
		Joins("JOIN admin_role_menu rm ON rm.role_id=r.id").Where("ur.user_id=?", userID).Select("rm.menu_id")
	var items MenuList
	err := db.Where("status=1 AND id IN (?)", grants).Find(&items).Error
	return items, err
}
