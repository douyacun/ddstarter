package handler

import (
	"context"

	"strings"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// doListMenus 按条件查询菜单树，角色编辑可请求写操作分类。
func doListMenus(ctx context.Context, query *pb.ListMenusRequest) (*pb.ListMenusResponse, error) {
	menuList, err := dao.AdminMenu.Search(ctx, query)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuList.err %v", err)
		return nil, bad()
	}
	etyList := menuList.Messages()

	// 角色编辑额外返回菜单资源分类，不影响普通导航。
	if query.ForRole {
		// 与角色策略使用同一份菜单资源；查询失败不能把未知权限展示成只读。
		ids := make([]int64, 0, len(etyList))
		for _, menu := range etyList {
			ids = append(ids, menu.Id)
		}
		resources, err := dao.AdminMenuResource.FindByMenuIds(ctx, ids...)
		if err != nil {
			cli.Logger.CtxErrorf(ctx, "查询角色菜单资源失败 %v", err)
			return nil, internalError()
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
			hasWrite := writes[menu.Id]
			menu.HasWrite = &hasWrite
		}
	}
	return &pb.ListMenusResponse{Items: tree(etyList)}, nil
}

// doGetMenu 读取菜单详情及其资源绑定。
func doGetMenu(ctx context.Context, req *pb.GetMenuRequest) (*pb.GetMenuResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	data, err := dao.AdminMenu.GetById(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err %v", err)
		return nil, internalError()
	}
	if data == nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err 菜单不存在")
		return nil, internalError()
	}
	ety := dao.AdminMenu.Message(data)

	// 关联api
	resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuInfo.err %v", err)
		return nil, internalError()
	}
	ety.Resources = resourceList.Message()

	return &pb.GetMenuResponse{Item: ety}, nil
}

// doCreateMenu 创建菜单并在同一事务保存资源。
func doCreateMenu(ctx context.Context, req *pb.CreateMenuRequest) (*pb.CreateMenuResponse, error) {
	ety := &pb.UpdateMenuRequest{Code: req.Code, Name: req.Name, Description: req.Description, Sequence: req.Sequence, Status: req.Status, Type: req.Type, ParentId: req.ParentId, Path: req.Path, ParentPath: req.ParentPath, Resources: req.Resources}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := guardMenu(ctx, tx, ety.Id, ety.Resources); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Create(ctx, ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
		return nil, internalError()
	}

	if ety.Resources != nil {
		data := make(dao.AdminMenuResourceList, 0, len(ety.Resources))
		for _, resource := range ety.Resources {
			data = append(data, &model.AdminMenuResource{
				MenuID: ety.Id,
				Method: resource.Method,
				Path:   resource.Path,
			})
		}
		if err := dao.AdminMenuResource.BatchCreate(ctx, data); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuAdd.err %v", err)
			return nil, internalError()
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, internalError()
	}

	return &pb.CreateMenuResponse{}, nil
}

// doUpdateMenu 更新菜单及资源绑定，重建受影响的角色策略。
func doUpdateMenu(ctx context.Context, ety *pb.UpdateMenuRequest) (*pb.UpdateMenuResponse, error) {

	if ety.Id <= 0 {
		return nil, bad()
	}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := guardMenu(ctx, tx, ety.Id, ety.Resources); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Update(ctx, ety); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		return nil, internalError()
	}

	// UPDATE 已持有菜单行的排他锁。此后再建立读快照，才能看见先提交的角色绑定。
	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, ety.Id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		return nil, internalError()
	}

	menuResource, err := dao.AdminMenuResource.FindByMenuIds(ctx, ety.Id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		return nil, internalError()
	}
	mPMap := menuResource.GetMethodPathMap()

	toAdd := make(dao.AdminMenuResourceList, 0)
	reserveId := make(map[int64]struct{})
	for _, v := range ety.Resources {
		if item, ok := mPMap[v.Method+v.Path]; !ok {
			toAdd = append(toAdd, &model.AdminMenuResource{
				MenuID: ety.Id,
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
			return nil, internalError()
		}
	}
	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminMenuResource.BatchCreate(ctx, toAdd); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.BatchCreate.err %v", err)
			return nil, internalError()
		}
	}

	pending, e := finishRolePolicies(ctx, tx, roleMenu.GetRoleIds()...)
	return &pb.UpdateMenuResponse{PolicyRefreshPending: pending}, e
}

// doDeleteMenu 软删除菜单并移除资源，刷新关联角色策略。
func doDeleteMenu(ctx context.Context, req *pb.DeleteMenuRequest) (*pb.DeleteMenuResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := guardMenu(ctx, tx, req.Id, nil); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Delete(ctx, id); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.deleteByMenuId.err %v", err)
		return nil, internalError()
	}

	// UPDATE 已持有菜单行的排他锁。此后再建立读快照，才能看见先提交的角色绑定。
	roleMenu, err := dao.AdminRoleMenu.FindByMenuIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminMenuEdit.FindByMenuIds.err %v", err)
		return nil, internalError()
	}

	if err := dao.AdminMenuResource.DeleteByMenuId(ctx, id); err != nil {
		cli.Logger.CtxErrorf(ctx, "删除菜单资源失败 %v", err)
		return nil, internalError()
	}
	pending, e := finishRolePolicies(ctx, tx, roleMenu.GetRoleIds()...)
	return &pb.DeleteMenuResponse{PolicyRefreshPending: pending}, e
}

// doListRoles 分页查询未删除角色，返回摘要和符合条件的总数。
func doListRoles(ctx context.Context, query *pb.ListRolesRequest) (*pb.ListRolesResponse, error) {
	query.Current, query.PageSize = page(query.Current, query.PageSize)
	total, list, err := dao.AdminRole.Search(ctx, query)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleList.err %v", err)
		return nil, internalError()
	}

	return &pb.ListRolesResponse{Items: list.Message(), Total: total}, nil
}

// doGetRole 读取角色绑定、关联账号数及编辑版本。
func doGetRole(ctx context.Context, req *pb.GetRoleRequest) (*pb.GetRoleResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	info, err := dao.AdminRole.GetById(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		return nil, internalError()
	}
	if info == nil || info.Status < 0 {
		return nil, bad()
	}
	ety := dao.AdminRole.Message(info)

	rmList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminRoleInfo.err %v", err)
		return nil, internalError()
	}
	ety.Menus = rmList.Message()
	ety.Version = roleVersion(info, rmList)
	count, err := dao.AdminUserRole.CountAccounts(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "统计角色关联账号失败 %v", err)
		return nil, internalError()
	}
	ety.AccountCount = &count

	return &pb.GetRoleResponse{Item: ety}, nil
}

// doCreateRole 创建角色与菜单绑定，编码冲突返回 AlreadyExists。
func doCreateRole(ctx context.Context, req *pb.CreateRoleRequest) (*pb.CreateRoleResponse, error) {
	ety := &pb.UpdateRoleRequest{Code: req.Code, Name: req.Name, Description: req.Description, Sequence: req.Sequence, Status: req.Status, Menus: req.Menus}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := guardRole(ctx, tx, ety.Id, ety.Menus); err != nil {
		return nil, err
	}

	if err := lockRoleMenus(tx, ety.Menus); err != nil {
		return nil, err
	}
	if err := dao.AdminRole.Create(ctx, ety); err != nil {
		if duplicateKey(err) {
			return nil, roleCodeExists.rpc()
		}
		cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
		return nil, internalError()
	}

	if len(ety.Menus) > 0 {
		menus := make(dao.AdminRoleMenuList, 0, len(ety.Menus))
		for _, menu := range ety.Menus {
			menus = append(menus, &model.AdminRoleMenu{
				RoleID: ety.Id,
				MenuID: menu.MenuId,
			})
		}
		if err := dao.AdminRoleMenu.BatchCreate(ctx, menus); err != nil {
			tx.Rollback()
			cli.Logger.CtxErrorf(ctx, "AdminRoleAdd.err %v", err)
			return nil, internalError()
		}
	}

	pending, e := finishRolePolicies(ctx, tx, ety.Id)
	return &pb.CreateRoleResponse{PolicyRefreshPending: pending}, e
}

// doUpdateRole 按版本替换角色与菜单绑定，版本失效返回 Aborted，编码重复返回 AlreadyExists。
func doUpdateRole(ctx context.Context, ety *pb.UpdateRoleRequest) (*pb.UpdateRoleResponse, error) {
	id := ety.Id
	if id <= 0 {
		return nil, bad()
	}

	// 同一角色先锁行，再读取绑定并比较详情快照。等待锁的请求必须看到前一个提交，
	// 不能在事务外计算增删差异。仅比较更新时间还会漏掉纯菜单变更和同秒更新。
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := applyRoleUpdate(ctx, tx, ety); err != nil {
		return nil, err
	}
	pending, e := finishRolePolicies(ctx, tx, ety.Id)
	return &pb.UpdateRoleResponse{PolicyRefreshPending: pending}, e
}

// applyRoleUpdate 共享手工和已确认的角色更新。调用方负责同事务提交策略与回执。
func applyRoleUpdate(ctx context.Context, tx *gorm.DB, ety *pb.UpdateRoleRequest) error {
	id := ety.Id
	if err := guardRole(ctx, tx, ety.Id, ety.Menus); err != nil {
		return err
	}

	if err := lockRoleMenus(tx, ety.Menus); err != nil {
		return err
	}
	var current model.AdminRole
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status >= 0", id).First(&current).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		cli.Logger.CtxErrorf(ctx, "锁定角色失败 %v", err)
		return internalError()
	}

	if err == gorm.ErrRecordNotFound || ety.Version == "" {
		return roleChanged.rpc()
	}
	roleMenuList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "读取角色权限失败 %v", err)
		return internalError()
	}
	if ety.Version != roleVersion(&current, roleMenuList) {
		return roleChanged.rpc()
	}
	midMap := roleMenuList.GetMenuIdMap()

	if err = dao.AdminRole.Update(ctx, ety); err != nil {
		if duplicateKey(err) {
			return roleCodeExists.rpc()
		}
		cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
		return internalError()
	}

	toAdd := make(dao.AdminRoleMenuList, 0)
	idMap := make(map[int64]struct{})
	for _, v := range ety.Menus {
		if _, ok := midMap[v.MenuId]; !ok {
			toAdd = append(toAdd, &model.AdminRoleMenu{RoleID: ety.Id, MenuID: v.MenuId})
		} else {
			idMap[v.MenuId] = struct{}{}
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
		if err = dao.AdminRoleMenu.DeleteByRoleMenuIds(ctx, ety.Id, toDel...); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			return internalError()
		}
	}

	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminRoleMenu.BatchCreate(ctx, toAdd); err != nil {
			cli.Logger.CtxErrorf(ctx, "AdminRoleUpdate.err %v", err)
			return internalError()
		}
	}

	return nil
}

// doDeleteRole 软删除角色并撤销其菜单策略。
func doDeleteRole(ctx context.Context, req *pb.DeleteRoleRequest) (*pb.DeleteRoleResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}

	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer tx.Rollback()
	if err := guardRole(ctx, tx, req.Id, nil); err != nil {
		return nil, err
	}

	if err := dao.AdminRole.Delete(ctx, id); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminRoleDelete.err %v", err)
		return nil, internalError()
	}
	if err := dao.AdminRoleMenu.DeleteByRoleId(ctx, id); err != nil {
		tx.Rollback()
		cli.Logger.CtxErrorf(ctx, "AdminRoleDelete.err %v", err)
		return nil, internalError()
	}
	pending, e := finishRolePolicies(ctx, tx, id)
	return &pb.DeleteRoleResponse{PolicyRefreshPending: pending}, e
}

// 写入绑定之前按主键顺序取得共享锁，与菜单更新和删除互斥。
// 已停用的历史绑定仍可保留。锁定读不提前创建一致性读快照。
func lockRoleMenus(tx *gorm.DB, menus []*pb.RoleMenu) error {
	if len(menus) == 0 {
		return nil
	}
	var ids, want []int64
	for _, m := range menus {
		want = append(want, m.MenuId)
	}
	if err := tx.Model(&model.AdminMenu{}).Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id IN ? AND status>=0", want).Order("id").Pluck("id", &ids).Error; err != nil {
		return internalError()
	}
	// 拒绝不存在或重复的节点，避免留下孤立或重复授权。
	if len(ids) != len(want) {
		return bad()
	}
	return nil
}

// finishRolePolicies 提交策略后刷新本地执行器，返回 true 表示已落库但刷新待恢复。
func finishRolePolicies(ctx context.Context, tx *gorm.DB, roles ...int64) (bool, error) {
	if err := commitRolePolicies(tx, roles...); err != nil {
		cli.Logger.CtxErrorf(ctx, "提交角色策略失败 %v", err)
		return false, internalError()
	}
	// 已提交时不能让客户端重试创建。单独告知策略刷新状态。
	if len(roles) > 0 {
		if err := middleware.ReloadPolicies(); err != nil {
			if cli.Logger != nil {
				cli.Logger.CtxErrorf(ctx, "数据已提交，策略刷新失败 %v", err)
			}
			return true, nil
		}
	}
	return false, nil
}

// commitRolePolicies 同一事务按有效绑定重建受影响角色的资源，保留其他启用菜单提供的相同授权。
func commitRolePolicies(tx *gorm.DB, roles ...int64) error {
	if err := dao.RebuildRolePolicies(tx, roles...); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}
