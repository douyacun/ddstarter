package handler

import (
	"context"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"
	"github.com/spf13/cast"
	"gorm.io/gorm"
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

	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, ety.ID)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)

	if err := dao.AdminMenu.Create(ctx, ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
		tx.Rollback()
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
		if err = dao.AdminMenuResource.BatchCreate(ctx, data); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
			tx.Rollback()
			utils.ErrorResp(c)
			return
		}
		for _, role := range roleMenu {
			for _, resource := range ety.Resources {
				cli.Logger.CtxDebugf(ctx, "AdminMenuAdd.AddPolicy %d %s %v", role.RoleID, resource.Path, resource.Method)
				if ok, err := middleware.Enforcer.AddPolicy(cast.ToString(role.RoleID), resource.Path, resource.Method); !ok || err != nil {
					tx.Rollback()
					cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.AddPolicy.err %v", err)
					utils.ErrorResp(c)
					return
				}
			}
		}
	}

	tx.Commit()

	utils.SuccessResp(c, nil)
}

func AdminMenuEdit(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminMenu{}
	if err := c.BindAndValidate(ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.err %v", err)
		utils.BadReq(c)
		return
	}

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

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)
	if err = dao.AdminMenu.Update(ctx, ety); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		utils.ErrorResp(c)
		return
	}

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
		//cli.Logger.CtxDebugf(ctx, "AdminMenuEdit.toDel %v roleMenu %v", toDel[0])

		if err = dao.AdminMenuResource.DeleteByIds(ctx, toDel.GetIdList()...); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
			utils.ErrorResp(c)
			return
		}

		for _, role := range roleMenu {
			for _, resource := range toDel {
				cli.Logger.CtxDebugf(ctx, "AdminMenuEdit.RemovePolicy %d %s %v", role.RoleID, resource.Path, resource.Method)
				if ok, err := middleware.Enforcer.RemovePolicy(cast.ToString(role.RoleID), resource.Path, resource.Method); !ok || err != nil {
					tx.Rollback()
					cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.RemovePolicy.err %v", err)
					utils.ErrorResp(c)
					return
				}
			}
		}
	}
	// 新增
	if len(toAdd) > 0 {
		cli.Logger.CtxDebugf(ctx, "AdminMenuEdit.toAdd %v", toAdd)

		if err = dao.AdminMenuResource.BatchCreate(ctx, toAdd); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.BatchCreate.err %v", err)
			tx.Rollback()
			utils.ErrorResp(c)
			return
		}
		for _, role := range roleMenu {
			for _, resource := range toAdd {
				cli.Logger.CtxDebugf(ctx, "AdminMenuEdit.AddPolicy %d %s %v", role.RoleID, resource.Path, resource.Method)
				if ok, err := middleware.Enforcer.AddPolicy(cast.ToString(role.RoleID), resource.Path, resource.Method); !ok || err != nil {
					tx.Rollback()
					cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.AddPolicy.err %v", err)
					utils.ErrorResp(c)
					return
				}
			}
		}
	}

	tx.Commit()
	utils.SuccessResp(c, nil)
}

func AdminMenuDelete(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}
	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	menuResource, err := dao.AdminMenuResource.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)
	if err := dao.AdminMenu.Delete(ctx, id); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		utils.ErrorResp(c)
		return
	}

	// 清理
	if len(menuResource) > 0 {
		if err = dao.AdminMenuResource.DeleteByMenuId(ctx, id); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
			utils.ErrorResp(c)
			return
		}
		for _, role := range roleMenu {
			for _, resource := range menuResource {
				_, _ = middleware.Enforcer.RemovePolicy(cast.ToString(role.RoleID), resource.Path, resource.Method)
			}
		}
	}

	tx.Commit()
	utils.SuccessResp(c, nil)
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

	resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, ety.Menus.GetMenuIdList()...)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err %v", err)
		utils.ErrorResp(c)
		return
	}

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)

	if err = dao.AdminRole.Create(ctx, ety); err != nil {
		tx.Rollback()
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
		if err = dao.AdminRoleMenu.BatchCreate(ctx, menus); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
			utils.ErrorResp(c)
			return
		}
		for _, resource := range resourceList {
			_, _ = middleware.Enforcer.AddPolicy(cast.ToString(ety.ID), resource.Path, resource.Method)
		}
	}

	tx.Commit()

	utils.SuccessResp(c, nil)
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

	roleMenuList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}
	midMap := roleMenuList.GetMenuIdMap()

	var tx *gorm.DB
	ctx, tx = cli.Begin(ctx)

	if err = dao.AdminRole.Update(ctx, ety); err != nil {
		tx.Rollback()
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
		resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, toDel...)
		if err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		if err = dao.AdminRoleMenu.DeleteByRoleMenuIds(ctx, ety.ID, toDel...); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		// 删除权限
		for _, resource := range resourceList {
			if _, err = middleware.Enforcer.RemovePolicy(cast.ToString(ety.ID), resource.Path, resource.Method); err != nil {
				tx.Rollback()
				cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
				utils.ErrorResp(c)
				return
			}
		}
	}

	// 新增
	if len(toAdd) > 0 {
		resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, toAdd.GetMenuIdList()...)
		if err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		if err = dao.AdminRoleMenu.BatchCreate(ctx, toAdd); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			utils.ErrorResp(c)
			return
		}
		// 增加权限
		for _, resource := range resourceList {
			if _, err = middleware.Enforcer.AddPolicy(cast.ToString(ety.ID), resource.Path, resource.Method); err != nil {
				tx.Rollback()
				cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
				utils.ErrorResp(c)
				return
			}
		}
	}

	tx.Commit()

	utils.SuccessResp(c, nil)
}

func AdminRoleDelete(ctx context.Context, c *app.RequestContext) {
	id := cast.ToInt64(c.Param("id"))
	if id == 0 {
		utils.BadReq(c)
		return
	}

	roleMenu, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
		return
	}

	menuResource, err := dao.AdminMenuResource.FindByMenuIds(ctx, roleMenu.GetMenuIdList()...)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		utils.ErrorResp(c)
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
	// 删除角色权限
	for _, resource := range menuResource {
		if _, err = middleware.Enforcer.RemovePolicy(cast.ToString(id), resource.Path, resource.Method); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleDelete.err %v", err)
			utils.ErrorResp(c)
			return
		}
	}

	tx.Commit()

	utils.SuccessResp(c, nil)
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
	if info == nil {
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
