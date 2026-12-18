// Package dao 封装管理表读写和协议投影，事务由应用层控制。
package dao

import (
	"context"
	"time"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"

	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// AdminUser 提供账号数据访问，使用调用方上下文中的连接。
var AdminUser = &adminUser{}

type adminUser model.AdminUser

// Search 按相同条件统计并分页读取未删除账号，无匹配时总数为零。
func (*adminUser) Search(ctx context.Context, uid int64, admin bool, query *pb.ListUsersRequest) (total int64, list AdminUserList, err error) {
	db := cli.Session(ctx).Model(&model.AdminUser{}).Where("status >= 0")
	db = VisibleUsers(db, uid, admin)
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

	offset, limit := pageWindow(query.Page, query.Current, query.PageSize, accountPageLimit)
	if err = db.Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return 0, nil, errors.Wrapf(err, "AdminUser.search.find")
	}
	return total, list, nil
}

// GetByUserName 登录时只查启用账号，查无结果返回 nil。
func (a *adminUser) GetByUserName(ctx context.Context, userName string) (admin *model.AdminUser, err error) {
	if err = cli.Session(ctx).Where("username=? and status = 1", userName).First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "adminUser.GetByUserName")
	}
	return admin, nil
}

// GetByUserId 按主键读取账号，调用方检查状态并使用 Message 过滤敏感字段。
func (a *adminUser) GetByUserId(ctx context.Context, userId int64) (admin *model.AdminUser, err error) {
	if err = cli.Session(ctx).Where("id = ?", userId).First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "adminUser.GetByUserId")
	}
	return admin, nil
}

// Create 在当前事务插入账号，成功后回填生成的主键。
func (a *adminUser) Create(ctx context.Context, ety *pb.UpdateUserRequest) error {
	data, err := a.record(ety)
	if err != nil {
		return err
	}
	if err := cli.Session(ctx).Create(data).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Create")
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

// Update 仅更新允许编辑的账号字段，显式写入零值。
func (a *adminUser) Update(ctx context.Context, ety *pb.UpdateUserRequest, fields []interface{}) error {
	if ety.Id == 0 {
		return nil
	}
	data, err := a.record(ety)
	if err != nil {
		return err
	}
	if len(fields) == 0 {
		fields = []interface{}{"name", "email", "phone", "status", "remark"}
	}
	if ety.Password != "" {
		fields = append(fields, "password")
	}
	if err := cli.Session(ctx).Select("id", fields...).Where("id = ?", ety.Id).Updates(data).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Update")
	}
	return nil
}

// Delete 将账号标记为已删除，调用方同步处理关联授权。
func (a *adminUser) Delete(ctx context.Context, id int64) error {
	if err := cli.Session(ctx).Model(&model.AdminUser{}).Where("id = ?", id).UpdateColumn("status", -1).Error; err != nil {
		return errors.Wrapf(err, "adminUser.Delete")
	}
	return nil
}

// record 将协议字段映射为可持久化的账号记录，非空密码先计算摘要。
func (a *adminUser) record(in *pb.UpdateUserRequest) (*model.AdminUser, error) {
	password := in.Password
	if password != "" {
		var err error
		password, err = sensitive.IPasswordImpl.Encrypt(password)
		if err != nil {
			return nil, err
		}
	}
	return &model.AdminUser{
		ID:       in.Id,
		Username: in.Username,
		Name:     in.Name,
		Password: password,
		Email:    in.Email,
		Phone:    in.Phone,
		Status:   in.Status,
		Remark:   in.Remark,
	}, nil
}

// Message 将账号转换为协议消息，不包含密码摘要。
func (a *adminUser) Message(in *model.AdminUser) *pb.User {
	return &pb.User{
		Id:        in.ID,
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

// AdminUserList 保存同一次查询的账号记录。
type AdminUserList []*model.AdminUser

// GetIdList 提取主键供后续批量操作，保持原集合顺序。
func (list AdminUserList) GetIdList() []int64 {
	res := make([]int64, 0, len(list))
	for _, v := range list {
		res = append(res, v.ID)
	}
	return res
}

// Message 将账号集合按原顺序转换为协议列表，不包含密码摘要。
func (list AdminUserList) Message() []*pb.User {
	res := make([]*pb.User, 0)
	for _, v := range list {
		res = append(res, AdminUser.Message(v))
	}
	return res
}
