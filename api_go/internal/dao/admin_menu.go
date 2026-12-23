package dao

import (
	"context"
	"time"

	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// AdminMenu 提供菜单数据访问，使用调用方上下文中的连接。
var AdminMenu = &_adminMenu{}

type _adminMenu struct{}

// Search 按状态和编号筛选未删除菜单，返回平铺结果。
func (m *_adminMenu) Search(ctx context.Context, uid int64, admin bool, query *pb.ListMenusRequest) (res MenuList, err error) {
	res = make(MenuList, 0)
	db := cli.Session(ctx).Where("status >= 0")
	if !admin {
		db = db.Where("id IN ("+heldMenus+")", uid)
	}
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

// FindByIds 批量查询指定编号的未删除菜单，空集合不访问数据库。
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

// GetById 按主键读取单条记录，未找到返回 nil，调用方负责判断删除状态。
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

// Create 在当前事务插入菜单，成功后回填生成的主键。
func (m *_adminMenu) Create(ctx context.Context, ety *pb.UpdateMenuRequest) error {
	data := m.record(ety)
	if err := cli.Session(ctx).Create(data).Error; err != nil {
		return errors.Wrapf(err, "menu.create")
	}
	// GORM 对零值应用了表默认值，显式停用必须在当前事务内还原。
	if ety.Status == 0 && data.Status != 0 {
		if err := cli.Session(ctx).Model(data).UpdateColumn("status", 0).Error; err != nil {
			return err
		}
	}
	ety.Id = data.ID
	return nil
}

// Update 仅更新允许编辑的菜单字段，显式写入零值。
func (m *_adminMenu) Update(ctx context.Context, ety *pb.UpdateMenuRequest) error {
	data := m.record(ety)
	if err := cli.Session(ctx).Select("code", "name", "description", "sequence", "path", "properties", "status").
		Where("id = ?", ety.Id).Updates(data).Error; err != nil {
		return errors.Wrapf(err, "menu.update")
	}
	return nil
}

// Delete 将菜单标记为已删除，调用方同步处理关联授权。
func (m *_adminMenu) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminMenu{}).Where("id = ?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "menu.delete")
	}
	return nil
}

// record 将协议字段映射为可持久化的菜单记录。
func (m *_adminMenu) record(in *pb.UpdateMenuRequest) *model.AdminMenu {
	return &model.AdminMenu{
		ID:          in.Id,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Type:        in.Type,
		ParentID:    in.ParentId,
		Path:        in.Path,
		Status:      in.Status,
		ParentPath:  in.ParentPath,
	}
}

// Message 将菜单转换为协议消息。
func (m *_adminMenu) Message(in *model.AdminMenu) *pb.Menu {
	res := &pb.Menu{
		Id:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Type:        in.Type,
		ParentId:    in.ParentID,
		Path:        in.Path,
		Status:      in.Status,
		ParentPath:  in.ParentPath,
		CreatedAt:   in.CreatedAt.Format(time.DateTime),
		UpdatedAt:   in.UpdatedAt.Format(time.DateTime),
	}

	return res
}

// MenuList 保留菜单记录顺序，层级关系由应用层组装。
type MenuList []*model.AdminMenu

// Messages 转换为扁平菜单消息，尚未装配子节点和资源。
func (list MenuList) Messages() []*pb.Menu {
	res := make([]*pb.Menu, 0)
	for _, v := range list {
		res = append(res, AdminMenu.Message(v))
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
