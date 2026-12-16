package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"
	"github.com/go-sql-driver/mysql"
	"github.com/spf13/cast"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func AdminMenuList(ctx context.Context, c *app.RequestContext) {
	query := new(entity.AdminMenuQuery)
	if err := c.BindAndValidate(query); err != nil {
		utils.BadReq(c)
		return
	}
	menuList, err := dao.AdminMenu.Search(ctx, query)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuList.err %v", err)
		utils.BadReq(c)
		return
	}
	etyList := menuList.ToEtyList()

	// 角色编辑额外返回菜单资源分类，不影响普通导航。
	if c.Query("for_role") == "1" {
		// 与角色策略使用同一份菜单资源；查询失败不能把未知权限展示成只读。
		ids := make([]int64, 0, len(etyList))
		for _, menu := range etyList {
			ids = append(ids, menu.ID)
		}
		resources, err := dao.AdminMenuResource.FindByMenuIds(ctx, ids...)
		if err != nil {
			cli.Logger.CtxErrorf(ctx, "查询角色菜单资源失败 %v", err)
			utils.ErrorResp(c)
			return
		}
		writes := make(map[int64]bool)
		for _, resource := range resources {
			switch strings.ToUpper(resource.Method) {
			case "GET", "HEAD", "OPTIONS":
			default:
				writes[resource.MenuID] = true
			}
		}
		for _, menu := range etyList {
			hasWrite := writes[menu.ID]
			menu.HasWrite = &hasWrite
		}
	}
	utils.SuccessResp(c, etyList.ToTree())
}

func AdminMenuInfo(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	data, err := dao.AdminMenu.GetById(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}
	if data == nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err 菜单不存在")
		utils.ErrorResp(c)
		return
	}
	ety := dao.AdminMenu.ToEty(data)

	// 关联api
	resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}
	ety.Resources = resourceList.ToEty()

	utils.SuccessResp(c, ety)
}

func AdminMenuAdd(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminMenu{}
	if err := c.BindAndValidate(ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
		utils.BadReq(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)
	defer tx.Rollback()

	if err := dao.AdminMenu.Create(ctx, ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
		utils.ErrorResp(c)
		return
	}

	if ety.Resources != nil {
		data := make(dao.AdminMenuResourceList, 0, len(ety.Resources))
		for _, resource := range ety.Resources {
			data = append(data, &model.AdminMenuResource{
				MenuID: ety.ID,
				Method: resource.Method,
				Path:   resource.Path,
			})
		}
		if err := dao.AdminMenuResource.BatchCreate(ctx, data); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		utils.ErrorResp(c)
		return
	}

	utils.SuccessResp(c, nil)
}

func AdminMenuEdit(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminMenu{}
	if err := c.BindAndValidate(ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.err %v", err)
		utils.BadReq(c)
		return
	}

	ety.ID = cast.ToInt64(c.Param("id"))
	if ety.ID == 0 {
		utils.BadReq(c)
		return
	}
	ctx, tx := cli.Begin(ctx)
	defer tx.Rollback()
	if err := dao.AdminMenu.Update(ctx, ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		utils.ErrorResp(c)
		return
	}

	// UPDATE 已持有菜单行的排他锁。此后再建立读快照，才能看见先提交的角色绑定。
	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, ety.ID)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	menuResource, err := dao.AdminMenuResource.FindByMenuIds(ctx, ety.ID)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}
	mPMap := menuResource.GetMethodPathMap()

	toAdd := make(dao.AdminMenuResourceList, 0)
	reserveId := make(map[int64]struct{})
	for _, v := range ety.Resources {
		if item, ok := mPMap[v.Method+v.Path]; !ok {
			toAdd = append(toAdd, &model.AdminMenuResource{
				MenuID: ety.ID,
				Method: v.Method,
				Path:   v.Path,
			})
		} else {
			reserveId[item.ID] = struct{}{}
		}
	}
	toDel := make(dao.AdminMenuResourceList, 0)
	for _, v := range menuResource {
		if _, ok := reserveId[v.ID]; !ok {
			toDel = append(toDel, v)
		}
	}

	// 清理
	if len(toDel) > 0 {
		if err = dao.AdminMenuResource.DeleteByIds(ctx, toDel.GetIdList()...); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}
	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminMenuResource.BatchCreate(ctx, toAdd); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.BatchCreate.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	finishRolePolicies(ctx, c, tx, roleMenu.GetRoleIds()...)
}

func AdminMenuDelete(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	ctx, tx := cli.Begin(ctx)
	defer tx.Rollback()
	if err := dao.AdminMenu.Delete(ctx, id); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		utils.ErrorResp(c)
		return
	}

	// UPDATE 已持有菜单行的排他锁。此后再建立读快照，才能看见先提交的角色绑定。
	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	if err := dao.AdminMenuResource.DeleteByMenuId(ctx, id); err != nil {
		cli.Logger.CtxErrorf(ctx, "删除菜单资源失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	finishRolePolicies(ctx, c, tx, roleMenu.GetRoleIds()...)
}

func AdminRoleList(ctx context.Context, c *app.RequestContext) {
	query := &entity.AdminRoleQuery{}
	if err := c.BindAndValidate(query); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleList.err %v", err)
		utils.BadReq(c)
		return
	}

	total, list, err := dao.AdminRole.Search(ctx, query)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleList.err %v", err)
		utils.ErrorResp(c)
		return
	}

	utils.ListResp(c, list.ToEty(), total)
}

func AdminRoleAdd(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminRole{}
	if err := c.Bind(ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
		utils.BadReq(c)
		return
	}

	ctx, tx := cli.Begin(ctx)
	defer tx.Rollback()
	if err := lockRoleMenus(tx, ety.Menus); err != nil {
		cli.Logger.CtxErrorf(ctx, "锁定菜单失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	if err := dao.AdminRole.Create(ctx, ety); err != nil {
		if duplicateRoleCode(c, err) {
			return
		}
		cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
		utils.ErrorResp(c)
		return
	}

	if len(ety.Menus) > 0 {
		menus := make(dao.AdminRoleMenuList, 0, len(ety.Menus))
		for _, menu := range ety.Menus {
			menus = append(menus, &model.AdminRoleMenu{
				RoleID: ety.ID,
				MenuID: menu.MenuID,
			})
		}
		if err := dao.AdminRoleMenu.BatchCreate(ctx, menus); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	finishRolePolicies(ctx, c, tx, ety.ID)
}

func AdminRoleUpdate(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminRole{}
	if err := c.Bind(ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		utils.BadReq(c)
		return
	}

	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	ety.ID = id

	// 同一角色先锁行，再读取绑定并比较详情快照。等待锁的请求必须看到前一个提交，
	// 不能在事务外计算增删差异。仅比较更新时间还会漏掉纯菜单变更和同秒更新。
	ctx, tx := cli.Begin(ctx)
	defer tx.Rollback()
	if err := lockRoleMenus(tx, ety.Menus); err != nil {
		cli.Logger.CtxErrorf(ctx, "锁定菜单失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	var current model.AdminRole
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status >= 0", id).First(&current).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		cli.Logger.CtxErrorf(ctx, "锁定角色失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	conflict := utils.H{"success": false, "errorCode": http.StatusConflict, "errorName": "ROLE_VERSION_CONFLICT", "errorMessage": "角色已变更或失效，请重新加载后再编辑"}
	if err == gorm.ErrRecordNotFound || ety.Version == "" {
		c.JSON(http.StatusConflict, conflict)
		return
	}
	roleMenuList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "读取角色权限失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	if ety.Version != roleVersion(&current, roleMenuList) {
		c.JSON(http.StatusConflict, conflict)
		return
	}
	midMap := roleMenuList.GetMenuIdMap()

	if err = dao.AdminRole.Update(ctx, ety); err != nil {
		if duplicateRoleCode(c, err) {
			return
		}
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}

	toAdd := make(dao.AdminRoleMenuList, 0)
	idMap := make(map[int64]struct{})
	for _, v := range ety.Menus {
		if _, ok := midMap[v.MenuID]; !ok {
			toAdd = append(toAdd, &model.AdminRoleMenu{RoleID: ety.ID, MenuID: v.MenuID})
		} else {
			idMap[v.MenuID] = struct{}{}
		}
	}

	toDel := make([]int64, 0)
	for _, v := range roleMenuList {
		if _, ok := idMap[v.MenuID]; !ok {
			toDel = append(toDel, v.MenuID)
		}
	}

	// 删除
	if len(toDel) > 0 {
		if err = dao.AdminRoleMenu.DeleteByRoleMenuIds(ctx, ety.ID, toDel...); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminRoleMenu.BatchCreate(ctx, toAdd); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	finishRolePolicies(ctx, c, tx, ety.ID)
}

func AdminRoleDelete(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)

	if err := dao.AdminRole.Delete(ctx, id); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminRoleDelete.err %v", err)
		utils.ErrorResp(c)
		return
	}
	if err := dao.AdminRoleMenu.DeleteByRoleId(ctx, id); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminRoleDelete.err %v", err)
		utils.ErrorResp(c)
		return
	}
	finishRolePolicies(ctx, c, tx, id)
}

func AdminRoleInfo(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	info, err := dao.AdminRole.GetById(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}
	if info == nil || info.Status < 0 {
		utils.BadReq(c)
		return
	}
	ety := dao.AdminRole.ToEty(info)

	rmList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}
	ety.Menus = rmList.ToEty()
	ety.Version = roleVersion(info, rmList)
	count, err := dao.AdminUserRole.CountAccounts(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "统计角色关联账号失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	ety.AccountCount = &count

	utils.SuccessResp(c, ety)
}

func AdminUserList(ctx context.Context, c *app.RequestContext) {
	query := &entity.AdminUserQuery{}
	if err := c.BindAndValidate(query); err != nil {
		utils.BadReq(c)
		return
	}
	total, list, err := dao.AdminUser.Search(ctx, query)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserList.err %v", err)
		return
	}
	userIdList := list.GetIdList()
	if len(userIdList) == 0 {
		utils.ListResp(c, list, total)
		return
	}

	userRoleList, err := dao.AdminUserRole.FindByUserIds(ctx, userIdList...)
	if err != nil {
		utils.ErrorResp(c)
		return
	}

	roleIdList := userRoleList.GetRoleIdList()
	roleList, err := dao.AdminRole.FindByRoleIds(ctx, roleIdList...)
	if err != nil {
		utils.ErrorResp(c)
		return
	}
	userRoles := userRoleList.GroupByUserId(roleList)

	res := list.ToEty()
	for _, v := range res {
		if roles, ok := userRoles[v.ID]; ok {
			v.Roles = roles
		}
	}

	utils.ListResp(c, res, total)
}

func AdminUserAdd(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminUser{}
	if err := c.BindAndValidate(ety); err != nil {
		utils.BadReq(c)
		return
	}
	password, err := sensitive.DecryptPassword(ety.Password)
	if err != nil {
		utils.BadReq(c)
		return
	}
	ety.Password = password

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)
	if err := dao.AdminUser.Create(ctx, ety); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminUserAdd.err %v", err)
		utils.ErrorResp(c)
		return
	}
	roles := make(dao.AdminUserRoleList, 0)
	for _, v := range ety.Roles {
		roles = append(roles, &model.AdminUserRole{
			UserID: ety.ID,
			RoleID: v.RoleId,
		})
	}
	if err := dao.AdminUserRole.BatchCreate(ctx, roles); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminUserAdd.err %v", err)
		utils.ErrorResp(c)
		return
	}

	for _, role := range roles {
		if _, err := middleware.Enforcer.AddGroupingPolicy(cast.ToString(ety.ID), cast.ToString(role.RoleID)); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminUserAdd.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	tx.Commit()
	utils.SuccessResp(c, nil)
}

func AdminUserUpdate(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminUser{}
	if err := c.BindAndValidate(ety); err != nil {
		utils.BadReq(c)
		return
	}
	if ety.Password != "" {
		password, err := sensitive.DecryptPassword(ety.Password)
		if err != nil {
			utils.BadReq(c)
			return
		}
		ety.Password = password
	}
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}

	userRoleList, err := dao.AdminUserRole.FindByUserIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserDelete.err %v", err)
		utils.ErrorResp(c)
		return
	}
	roleIdMap := userRoleList.GetRoleIdMap()

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)

	ety.ID = id
	if err = dao.AdminUser.Update(ctx, ety, nil); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}

	// 新增角色
	toAdd := make(dao.AdminUserRoleList, 0)
	eRoleIdMap := make(map[int64]struct{})
	for _, role := range ety.Roles {
		if _, ok := roleIdMap[role.RoleId]; !ok {
			toAdd = append(toAdd, &model.AdminUserRole{
				UserID: id,
				RoleID: role.RoleId,
			})
		} else {
			eRoleIdMap[role.RoleId] = struct{}{}
		}
	}

	// 删除角色
	toDel := make([]int64, 0)
	for _, v := range userRoleList {
		if _, ok := eRoleIdMap[v.RoleID]; !ok {
			toDel = append(toDel, v.RoleID)
		}
	}

	if len(toDel) > 0 {
		if err = dao.AdminUserRole.DeleteByRoleIds(ctx, id, toDel); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		for _, roleId := range toDel {
			if _, err = middleware.Enforcer.RemoveGroupingPolicy(cast.ToString(id), cast.ToString(roleId)); err != nil {
				tx.Rollback()
				cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
				utils.ErrorResp(c)
				return
			}
		}
	}

	if len(toAdd) > 0 {
		if err = dao.AdminUserRole.BatchCreate(ctx, toAdd); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		for _, role := range toAdd {
			if _, err = middleware.Enforcer.AddGroupingPolicy(cast.ToString(id), cast.ToString(role.RoleID)); err != nil {
				tx.Rollback()
				cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
				utils.ErrorResp(c)
				return
			}
		}
	}

	tx.Commit()
	utils.SuccessResp(c, nil)
}

func AdminUserDelete(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	userRoleList, err := dao.AdminUserRole.FindByUserIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserDelete.err %v", err)
		utils.ErrorResp(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)
	if err = dao.AdminUser.Delete(ctx, id); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminUserDelete.err %v", err)
		utils.ErrorResp(c)
		return
	}

	if len(userRoleList) > 0 {
		if err = dao.AdminUserRole.DeleteByUserId(ctx, id); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminUserDelete.err %v", err)
			utils.ErrorResp(c)
			return
		}
		for _, ur := range userRoleList {
			if _, err = middleware.Enforcer.RemoveGroupingPolicy(cast.ToString(id), cast.ToString(ur.RoleID)); err != nil {
				tx.Rollback()
				cli.Logger.CtxErrorf(ctx, "AdminUserDelete.err %v", err)
				utils.ErrorResp(c)
				return
			}
		}
	}

	tx.Commit()
}

func AdminUserInfo(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	info, err := dao.AdminUser.GetByUserId(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}
	if info == nil {
		utils.ErrorResp(c)
		return
	}
	userRoles, err := dao.AdminUserRole.FindByUserIds(ctx, info.ID)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}
	res := dao.AdminUser.ToEty(info)
	res.Roles = userRoles.ToEty()
	utils.SuccessResp(c, res)
}

// 写入绑定之前按主键顺序取得共享锁，与菜单更新和删除互斥。
// 已停用的历史绑定仍可保留。锁定读不提前创建一致性读快照。
func lockRoleMenus(tx *gorm.DB, menus entity.AdminRoleMenuList) error {
	if len(menus) == 0 {
		return nil
	}
	var ids []int64
	return tx.Model(&model.AdminMenu{}).Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id IN ?", menus.GetMenuIdList()).Order("id").Pluck("id", &ids).Error
}

func duplicateRoleCode(c *app.RequestContext, err error) bool {
	var dbErr *mysql.MySQLError
	if !errors.As(err, &dbErr) || dbErr.Number != 1062 || !strings.Contains(dbErr.Message, "uk_admin_role_active_code") {
		return false
	}
	c.JSON(http.StatusConflict, utils.H{"success": false, "errorName": "ROLE_CODE_EXISTS", "errorMessage": "角色编码已存在，请核对角色列表或更换编码"})
	return true
}

func finishRolePolicies(ctx context.Context, c *app.RequestContext, tx *gorm.DB, roles ...int64) {
	if err := commitRolePolicies(tx, roles...); err != nil {
		cli.Logger.CtxErrorf(ctx, "提交角色策略失败 %v", err)
		utils.ErrorResp(c)
		return
	}
	// 已提交时不能让客户端重试创建。单独告知策略刷新状态。
	if len(roles) > 0 {
		if err := middleware.ReloadPolicies(); err != nil {
			if cli.Logger != nil {
				cli.Logger.CtxErrorf(ctx, "数据已提交，策略刷新失败 %v", err)
			}
			utils.SuccessResp(c, utils.H{"policy_refresh_pending": true})
			return
		}
	}
	utils.SuccessResp(c, nil)
}

// commitRolePolicies 同一事务按有效绑定重建受影响角色的资源，保留其他启用菜单提供的相同授权。
func commitRolePolicies(tx *gorm.DB, roles ...int64) error {
	for _, role := range roles {
		sub := cast.ToString(role)
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype='p' AND v0=?", sub).Error; err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Exec(`INSERT INTO casbin_rule(ptype,v0,v1,v2,v3,v4,v5)
 SELECT DISTINCT 'p',?,mr.path,mr.method,'','','' FROM admin_role_menu rm
 JOIN admin_role r ON r.id=rm.role_id AND r.status=1
 JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1
 JOIN admin_menu_resource mr ON mr.menu_id=m.id WHERE rm.role_id=?`, sub, role).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}
