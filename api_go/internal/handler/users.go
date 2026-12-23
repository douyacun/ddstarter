package handler

import (
	"context"
	"strings"

	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"

	"gorm.io/gorm"
)

// ListUsers 分页查询未删除账号并合并各自角色。
func (systemActions) ListUsers(ctx context.Context, q *pb.ListUsersRequest) (*pb.ListUsersResponse, error) {
	total, users, err := dao.AdminUser.Search(ctx, middleware.CtxUserId(ctx), middleware.CtxIsAdmin(ctx), q)
	if err != nil {
		return nil, internalError()
	}
	out := &pb.ListUsersResponse{Items: users.Message(), Total: total}
	if len(users) == 0 {
		return out, nil
	}
	links, err := dao.AdminUserRole.FindByUserIds(ctx, users.GetIdList()...)
	if err != nil {
		return nil, internalError()
	}
	roles, err := dao.AdminRole.FindByRoleIds(ctx, links.GetRoleIdList()...)
	if err != nil {
		return nil, internalError()
	}
	grouped := links.GroupByUserId(roles)
	for _, u := range out.Items {
		u.Roles = grouped[u.Id]
	}
	return out, nil
}

// GetUser 读取账号及角色绑定，不返回密码摘要。
func (systemActions) GetUser(ctx context.Context, q *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	var n int64
	if managedAccounts(ctx).Where("id=?", q.Id).Count(&n).Error != nil {
		return nil, internalError()
	}
	if n == 0 {
		return nil, forbidden()
	}
	user, e := dao.AdminUser.GetByUserId(ctx, q.Id)
	if e != nil {
		return nil, internalError()
	}
	if user == nil || user.Status < 0 {
		return nil, bad()
	}
	links, e := dao.AdminUserRole.FindByUserIds(ctx, user.ID)
	if e != nil {
		return nil, internalError()
	}
	item := dao.AdminUser.Message(user)
	item.Roles = links.Message()
	return &pb.GetUserResponse{Item: item}, nil
}

// saveUser 在同一事务内校验授权范围并更新账号与角色绑定，提交即生效。
func saveUser(ctx context.Context, q *pb.UpdateUserRequest, create, remove bool) error {
	if q.Status != 0 && q.Status != 1 {
		return bad()
	}
	if !create && q.Id <= 0 || create && (q.Password == "" || strings.TrimSpace(q.Username) == "") {
		return bad()
	}
	if q.Password != "" {
		plain, e := sensitive.DecryptPassword(q.Password)
		if e != nil || len(plain) < 8 || len(plain) > 72 || strings.TrimSpace(plain) == "" {
			return bad()
		}
		q.Password = plain
		defer func() { q.Password = "" }()
	}
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return e
	}
	defer middleware.RollbackWrite(ctx, tx)
	if !create {
		var target model.AdminUser
		if e = tx.Raw("SELECT id,is_admin FROM admin_user WHERE id=? AND status>=0 FOR UPDATE", q.Id).Scan(&target).Error; e != nil {
			return internalError()
		}
		if target.ID == 0 {
			return bad()
		}
		// 禁止通过账号管理停用自身或超级管理员。普通操作者不能替换管理员口令或角色。
		protected := target.IsAdmin == 1 || target.ID == middleware.CtxUserId(ctx)
		if (target.IsAdmin == 1 && !middleware.CtxIsAdmin(ctx)) || (protected && (remove || q.Status != 1)) {
			return forbidden()
		}
		old, e := dao.AdminUserRole.FindByUserIds(ctx, q.Id)
		if e != nil {
			return internalError()
		}
		for _, binding := range old {
			if e = guardRole(ctx, tx, binding.RoleID, nil); e != nil {
				return e
			}
		}
	}
	seen := map[int64]bool{}
	for _, role := range q.Roles {
		if role == nil || role.RoleId < 1 || seen[role.RoleId] {
			return bad()
		}
		seen[role.RoleId] = true
		if e = guardRole(ctx, tx, role.RoleId, nil); e != nil {
			return e
		}
		var active int
		if e = tx.Raw("SELECT 1 FROM admin_role WHERE id=? AND status=1 FOR SHARE", role.RoleId).Scan(&active).Error; e != nil {
			return internalError()
		}
		if active != 1 {
			return bad()
		}
	}
	switch {
	case create:
		e = dao.AdminUser.Create(ctx, q)
		// 以数据库唯一键裁决并发创建，冲突时回滚且不写入角色分组。
		if duplicateKey(e) {
			return usernameExists.rpc()
		}
	case remove:
		e = dao.AdminUser.Delete(ctx, q.Id)
	default:
		e = dao.AdminUser.Update(ctx, q, nil)
	}
	if e != nil {
		return internalError()
	}
	if !create && (remove || q.Password != "" || q.Status != 1) {
		if tx.Exec("DELETE FROM admin_session WHERE user_id=?", q.Id).Error != nil {
			return internalError()
		}
	}
	if e = replaceGroups(tx, q.Id, q.Roles); e != nil {
		return internalError()
	}
	if middleware.CommitWrite(ctx, tx) != nil {
		return internalError()
	}
	return nil
}

// replaceGroups 在同一事务内替换账号角色，空集合撤销全部绑定。
func replaceGroups(tx *gorm.DB, id int64, roles []*pb.UserRole) error {
	if err := tx.Where("user_id=?", id).Delete(&model.AdminUserRole{}).Error; err != nil {
		return err
	}
	for _, role := range roles {
		if err := tx.Create(&model.AdminUserRole{UserID: id, RoleID: role.RoleId}).Error; err != nil {
			return err
		}
	}
	return nil
}

// CreateUser 创建账号与角色分组，登录名冲突返回 AlreadyExists。
func (systemActions) CreateUser(ctx context.Context, q *pb.CreateUserRequest) (*pb.CreateUserResponse, error) {
	e := saveUser(ctx, &pb.UpdateUserRequest{Username: q.Username, Name: q.Name, Email: q.Email, Phone: q.Phone, Remark: q.Remark, Status: q.Status, Roles: q.Roles, Password: q.Password}, true, false)
	return &pb.CreateUserResponse{}, e
}

// UpdateUser 更新账号资料并替换角色，密码留空时保留原摘要。
func (systemActions) UpdateUser(ctx context.Context, q *pb.UpdateUserRequest) (*pb.UpdateUserResponse, error) {
	e := saveUser(ctx, q, false, false)
	return &pb.UpdateUserResponse{}, e
}

// DeleteUser 软删除账号并移除角色分组，保留登录名。
func (systemActions) DeleteUser(ctx context.Context, q *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	e := saveUser(ctx, &pb.UpdateUserRequest{Id: q.Id}, false, true)
	return &pb.DeleteUserResponse{}, e
}
