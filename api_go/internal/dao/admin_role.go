package dao

import (
	"context"
	"strconv"
	"time"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"

	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// AdminRole 提供角色数据访问，使用调用方上下文中的连接。
var AdminRole = &_adminRole{}

type _adminRole struct{}

// Search 按相同条件统计并分页读取未删除角色，无匹配时总数为零。
func (a *_adminRole) Search(ctx context.Context, query *pb.ListRolesRequest) (total int64, list AdminRoleList, err error) {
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

	if err = db.Offset(int(query.Current-1) * int(query.PageSize)).Limit(int(query.PageSize)).Order("created_at desc").Find(&list).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminRole.Search.find")
	}
	return total, list, nil
}

// FindByRoleIds 按角色编号批量读取关联数据，查询失败不应视为无绑定。
func (a *_adminRole) FindByRoleIds(ctx context.Context, roleIds ...int64) (list AdminRoleList, err error) {
	list = make(AdminRoleList, 0)
	if err = cli.Session(ctx).Where("id in (?)", roleIds).Find(&list).Error; err != nil {
		return nil, errors.Wrapf(err, "AdminRole.FindByRoleIds")
	}
	return list, nil
}

// Create 在当前事务插入角色，成功后回填生成的主键。
func (a *_adminRole) Create(ctx context.Context, role *pb.UpdateRoleRequest) error {
	m := a.record(role)
	if err := cli.Session(ctx).Create(m).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Create.create")
	}
	role.Id = m.ID
	return nil
}

// Update 仅更新允许编辑的角色字段，显式写入零值。
func (a *_adminRole) Update(ctx context.Context, role *pb.UpdateRoleRequest) error {
	m := a.record(role)
	if err := cli.Session(ctx).Where("id=?", role.Id).Select("code", "name", "description", "sequence", "status").Updates(m).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Update")
	}
	return nil
}

// Delete 将角色标记为已删除，调用方同步处理关联授权。
func (a *_adminRole) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminRole{}).Where("id=?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "AdminRole.Delete")
	}
	return nil
}

// GetById 按主键读取单条记录，未找到返回 nil，调用方负责判断删除状态。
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

// Message 将角色转换为协议消息。
func (a *_adminRole) Message(in *model.AdminRole) *pb.Role {
	return &pb.Role{
		Id:          in.ID,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Status:      in.Status,
		CreatedAt:   in.CreatedAt.Format(time.DateTime),
		UpdatedAt:   in.UpdatedAt.Format(time.DateTime),
	}
}

// record 将协议字段映射为可持久化的角色记录。
func (a *_adminRole) record(in *pb.UpdateRoleRequest) *model.AdminRole {
	return &model.AdminRole{
		ID:          in.Id,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		Sequence:    in.Sequence,
		Status:      in.Status,
	}
}

// AdminRoleList 保存同一次查询的角色记录。
type AdminRoleList []*model.AdminRole

// Message 将角色集合按原顺序转换为协议列表。
func (list AdminRoleList) Message() []*pb.RoleSummary {
	res := make([]*pb.RoleSummary, 0, len(list))
	for _, role := range list {
		res = append(res, &pb.RoleSummary{Id: role.ID, Code: role.Code, Name: role.Name, Description: role.Description, Status: role.Status, Sequence: role.Sequence, CreatedAt: role.CreatedAt.Format(time.DateTime), UpdatedAt: role.UpdatedAt.Format(time.DateTime)})
	}
	return res
}

// GetIdMap 按主键索引已读取的角色，避免逐账号重复查询。
func (list AdminRoleList) GetIdMap() map[int64]*model.AdminRole {
	res := map[int64]*model.AdminRole{}
	for _, role := range list {
		res[role.ID] = role
	}
	return res
}

// RebuildRolePolicies 从有效菜单和资源重建指定角色的策略，初始化和角色编辑共用。
// 调用方负责提交或回滚事务，确保菜单绑定与授权同时生效。
func RebuildRolePolicies(tx *gorm.DB, roles ...int64) error {
	for _, role := range roles {
		sub := strconv.FormatInt(role, 10)
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype='p' AND v0=?", sub).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO casbin_rule(ptype,v0,v1,v2,v3,v4,v5)
 SELECT DISTINCT 'p',?,mr.path,mr.method,'','','' FROM admin_role_menu rm
 JOIN admin_role r ON r.id=rm.role_id AND r.status=1
 JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1
 JOIN admin_menu_resource mr ON mr.menu_id=m.id WHERE rm.role_id=?`, sub, role).Error; err != nil {
			return err
		}
	}
	return nil
}
