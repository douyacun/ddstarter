package handler

import (
	"context"
	"strconv"
	"strings"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"

	"gorm.io/gorm"
)

// doListUsers 分页查询未删除账号并合并各自角色。
func doListUsers(ctx context.Context, q *pb.ListUsersRequest) (*pb.ListUsersResponse, error) {
	q.Current, q.PageSize = page(q.Current, q.PageSize)
	total, users, err := dao.AdminUser.Search(ctx, q)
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

// doGetUser 读取账号及角色绑定，不返回密码摘要。
func doGetUser(ctx context.Context, q *pb.GetUserRequest) (*pb.GetUserResponse, error) {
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

// 写入账号、角色关系及回切用的 Casbin 分组必须共用一个事务。提交后只刷新当前实例，其他实例授权时读取已提交策略。
func saveUser(ctx context.Context, q *pb.UpdateUserRequest, create, remove bool) (bool, error) {
	if !create && q.Id <= 0 || create && (q.Password == "" || strings.TrimSpace(q.Username) == "") {
		return false, bad()
	}
	if q.Password != "" {
		plain, e := sensitive.DecryptPassword(q.Password)
		if e != nil || plain == "" {
			return false, bad()
		}
		q.Password = plain
		defer func() { q.Password = "" }()
	}
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if !create {
		var target model.AdminUser
		if e = tx.Raw("SELECT id,is_admin FROM admin_user WHERE id=? AND status>=0 FOR UPDATE", q.Id).Scan(&target).Error; e != nil {
			return false, internalError()
		}
		if target.ID == 0 {
			return false, bad()
		}
		if target.IsAdmin == 1 && !middleware.CtxIsAdmin(ctx) {
			return false, forbidden()
		}
		old, e := dao.AdminUserRole.FindByUserIds(ctx, q.Id)
		if e != nil {
			return false, internalError()
		}
		for _, binding := range old {
			if e = guardRole(ctx, tx, binding.RoleID, nil); e != nil {
				return false, e
			}
		}
	}
	seen := map[int64]bool{}
	for _, role := range q.Roles {
		if role == nil || role.RoleId < 1 || seen[role.RoleId] {
			return false, bad()
		}
		seen[role.RoleId] = true
		if e = guardRole(ctx, tx, role.RoleId, nil); e != nil {
			return false, e
		}
		var active int
		if e = tx.Raw("SELECT 1 FROM admin_role WHERE id=? AND status=1 FOR SHARE", role.RoleId).Scan(&active).Error; e != nil {
			return false, internalError()
		}
		if active != 1 {
			return false, bad()
		}
	}
	switch {
	case create:
		e = dao.AdminUser.Create(ctx, q)
		// 以数据库唯一键裁决并发创建，冲突时回滚且不写入角色分组。
		if duplicateKey(e) {
			return false, usernameExists.rpc()
		}
	case remove:
		e = dao.AdminUser.Delete(ctx, q.Id)
	default:
		e = dao.AdminUser.Update(ctx, q, nil)
	}
	if e != nil {
		return false, internalError()
	}
	if e = replaceGroups(tx, q.Id, q.Roles); e != nil {
		return false, internalError()
	}
	if tx.Commit().Error != nil {
		return false, internalError()
	}
	return middleware.ReloadPolicies() != nil, nil
}

// replaceGroups 在同一事务内替换账号角色和兼容分组，空集合撤销全部绑定。
func replaceGroups(tx *gorm.DB, id int64, roles []*pb.UserRole) error {
	uid := strconv.FormatInt(id, 10)
	if err := tx.Where("user_id=?", id).Delete(&model.AdminUserRole{}).Error; err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype='g' AND v0=?", uid).Error; err != nil {
		return err
	}
	for _, role := range roles {
		if err := tx.Create(&model.AdminUserRole{UserID: id, RoleID: role.RoleId}).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO casbin_rule(ptype,v0,v1,v2,v3,v4,v5) VALUES ('g',?,?,'','','','')", uid, strconv.FormatInt(role.RoleId, 10)).Error; err != nil {
			return err
		}
	}
	return nil
}

// doCreateUser 创建账号与角色分组，登录名冲突返回 AlreadyExists。
func doCreateUser(ctx context.Context, q *pb.CreateUserRequest) (*pb.CreateUserResponse, error) {
	pending, e := saveUser(ctx, &pb.UpdateUserRequest{Username: q.Username, Name: q.Name, Email: q.Email, Phone: q.Phone, Remark: q.Remark, Status: q.Status, Roles: q.Roles, Password: q.Password}, true, false)
	return &pb.CreateUserResponse{PolicyRefreshPending: pending}, e
}

// doUpdateUser 更新账号资料并替换角色，密码留空时保留原摘要。
func doUpdateUser(ctx context.Context, q *pb.UpdateUserRequest) (*pb.UpdateUserResponse, error) {
	pending, e := saveUser(ctx, q, false, false)
	return &pb.UpdateUserResponse{PolicyRefreshPending: pending}, e
}

// doDeleteUser 软删除账号并移除角色分组，保留登录名。
func doDeleteUser(ctx context.Context, q *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	pending, e := saveUser(ctx, &pb.UpdateUserRequest{Id: q.Id}, false, true)
	return &pb.DeleteUserResponse{PolicyRefreshPending: pending}, e
}
