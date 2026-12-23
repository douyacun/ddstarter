package handler

import (
	"context"
	"log/slog"

	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ListMenus 按条件查询菜单树，角色编辑可请求写操作分类。
func (systemActions) ListMenus(ctx context.Context, query *pb.ListMenusRequest) (*pb.ListMenusResponse, error) {
	menuList, err := dao.AdminMenu.Search(ctx, middleware.CtxUserId(ctx), middleware.CtxIsAdmin(ctx), query)
	if err != nil {
		slog.ErrorContext(ctx, "AdminMenuList.err", "error", err)
		return nil, bad()
	}
	etyList := menuList.Messages()

	// 角色编辑额外返回菜单资源分类，不影响普通导航。
	if query.ForRole {
		// 与角色授权使用同一份菜单资源；查询失败不能把未知权限展示成只读。
		ids := make([]int64, 0, len(etyList))
		for _, menu := range etyList {
			ids = append(ids, menu.Id)
		}
		resources, err := dao.AdminMenuResource.FindByMenuIds(ctx, ids...)
		if err != nil {
			slog.ErrorContext(ctx, "查询角色菜单资源失败", "error", err)
			return nil, internalError()
		}
		writes := make(map[int64]bool)
		for _, resource := range resources {
			if !access.System.Methods[resource.Path].ReadOnly {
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

// GetMenu 读取菜单详情及其资源绑定。
func (systemActions) GetMenu(ctx context.Context, req *pb.GetMenuRequest) (*pb.GetMenuResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	if !middleware.CtxIsAdmin(ctx) {
		list, e := dao.AdminMenu.Search(ctx, middleware.CtxUserId(ctx), false, &pb.ListMenusRequest{Ids: []int64{id}})
		if e != nil || len(list) == 0 {
			return nil, forbidden()
		}
	}
	data, err := dao.AdminMenu.GetById(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "AdminMenuInfo.err", "error", err)
		return nil, internalError()
	}
	if data == nil {
		slog.ErrorContext(ctx, "AdminMenuInfo.err 菜单不存在")
		return nil, internalError()
	}
	ety := dao.AdminMenu.Message(data)

	// 关联api
	resourceList, err := dao.AdminMenuResource.FindByMenuIds(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "AdminMenuInfo.err", "error", err)
		return nil, internalError()
	}
	ety.Resources = resourceList.Message()

	return &pb.GetMenuResponse{Item: ety}, nil
}

// CreateMenu 创建菜单并在同一事务保存资源。
func (systemActions) CreateMenu(ctx context.Context, req *pb.CreateMenuRequest) (*pb.CreateMenuResponse, error) {
	ety := &pb.UpdateMenuRequest{Code: req.Code, Name: req.Name, Description: req.Description, Sequence: req.Sequence, Status: req.Status, Type: req.Type, ParentId: req.ParentId, Path: req.Path, ParentPath: req.ParentPath, Resources: req.Resources}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer middleware.RollbackWrite(ctx, tx)
	if err := guardMenu(ctx, tx, ety.Id, ety.Resources); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Create(ctx, ety); err != nil {
		slog.ErrorContext(ctx, "AdminMenuAdd.err", "error", err)
		return nil, internalError()
	}

	if ety.Resources != nil {
		data := make(dao.AdminMenuResourceList, 0, len(ety.Resources))
		for _, resource := range ety.Resources {
			data = append(data, &model.AdminMenuResource{
				MenuID: ety.Id,
				Path:   resource.Path,
			})
		}
		if err := dao.AdminMenuResource.BatchCreate(ctx, data); err != nil {
			slog.ErrorContext(ctx, "AdminMenuAdd.err", "error", err)
			return nil, internalError()
		}
	}

	if err := middleware.CommitWrite(ctx, tx); err != nil {
		return nil, internalError()
	}

	return &pb.CreateMenuResponse{}, nil
}

// UpdateMenu 更新菜单及资源绑定。
func (systemActions) UpdateMenu(ctx context.Context, ety *pb.UpdateMenuRequest) (*pb.UpdateMenuResponse, error) {

	if ety.Id <= 0 {
		return nil, bad()
	}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer middleware.RollbackWrite(ctx, tx)
	if err := guardMenu(ctx, tx, ety.Id, ety.Resources); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Update(ctx, ety); err != nil {
		slog.ErrorContext(ctx, "AdminMenuEdit.deleteByMenuId.err", "error", err)
		return nil, internalError()
	}

	menuResource, err := dao.AdminMenuResource.FindByMenuIds(ctx, ety.Id)
	if err != nil {
		slog.ErrorContext(ctx, "AdminMenuEdit.FindByMenuIds.err", "error", err)
		return nil, internalError()
	}
	byProcedure := menuResource.ByProcedure()

	toAdd := make(dao.AdminMenuResourceList, 0)
	reserveId := make(map[int64]struct{})
	for _, v := range ety.Resources {
		if item, ok := byProcedure[v.Path]; !ok {
			toAdd = append(toAdd, &model.AdminMenuResource{
				MenuID: ety.Id,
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
			slog.ErrorContext(ctx, "AdminMenuEdit.deleteByMenuId.err", "error", err)
			return nil, internalError()
		}
	}
	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminMenuResource.BatchCreate(ctx, toAdd); err != nil {
			slog.ErrorContext(ctx, "AdminMenuEdit.BatchCreate.err", "error", err)
			return nil, internalError()
		}
	}

	return &pb.UpdateMenuResponse{}, commitBindings(ctx, tx)
}

// DeleteMenu 软删除菜单并移除资源。
func (systemActions) DeleteMenu(ctx context.Context, req *pb.DeleteMenuRequest) (*pb.DeleteMenuResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer middleware.RollbackWrite(ctx, tx)
	if err := guardMenu(ctx, tx, req.Id, nil); err != nil {
		return nil, err
	}

	if err := dao.AdminMenu.Delete(ctx, id); err != nil {
		slog.ErrorContext(ctx, "AdminMenuEdit.deleteByMenuId.err", "error", err)
		return nil, internalError()
	}

	if err := dao.AdminMenuResource.DeleteByMenuId(ctx, id); err != nil {
		slog.ErrorContext(ctx, "删除菜单资源失败", "error", err)
		return nil, internalError()
	}
	return &pb.DeleteMenuResponse{}, commitBindings(ctx, tx)
}

// ListRoles 分页查询未删除角色，返回摘要和符合条件的总数。
func (systemActions) ListRoles(ctx context.Context, query *pb.ListRolesRequest) (*pb.ListRolesResponse, error) {
	total, list, err := dao.AdminRole.Search(ctx, middleware.CtxUserId(ctx), middleware.CtxIsAdmin(ctx), query)
	if err != nil {
		slog.ErrorContext(ctx, "AdminRoleList.err", "error", err)
		return nil, internalError()
	}

	return &pb.ListRolesResponse{Items: list.Message(), Total: total}, nil
}

// GetRole 读取角色绑定、关联账号数及编辑版本。
func (systemActions) GetRole(ctx context.Context, req *pb.GetRoleRequest) (*pb.GetRoleResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}
	if !middleware.CtxIsAdmin(ctx) {
		var n int64
		if dao.VisibleRoles(cli.Session(ctx).Table("admin_role").Where("id=?", id), middleware.CtxUserId(ctx), false).Count(&n).Error != nil || n == 0 {
			return nil, forbidden()
		}
	}
	info, err := dao.AdminRole.GetById(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "AdminRoleUpdate.err", "error", err)
		return nil, internalError()
	}
	if info == nil || info.Status < 0 {
		return nil, bad()
	}
	ety := dao.AdminRole.Message(info)

	rmList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "AdminRoleInfo.err", "error", err)
		return nil, internalError()
	}
	ety.Menus = rmList.Message()
	ety.Version = roleVersion(info, rmList)
	count, err := dao.AdminUserRole.CountAccounts(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "统计角色关联账号失败", "error", err)
		return nil, internalError()
	}
	ety.AccountCount = &count

	return &pb.GetRoleResponse{Item: ety}, nil
}

// CreateRole 创建角色与菜单绑定，编码冲突返回 AlreadyExists。
func (systemActions) CreateRole(ctx context.Context, req *pb.CreateRoleRequest) (*pb.CreateRoleResponse, error) {
	ety := &pb.UpdateRoleRequest{Code: req.Code, Name: req.Name, Description: req.Description, Sequence: req.Sequence, Status: req.Status, Menus: req.Menus}
	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer middleware.RollbackWrite(ctx, tx)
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
		slog.ErrorContext(ctx, "AdminRoleAdd.err", "error", err)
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
			middleware.RollbackWrite(ctx, tx)
			slog.ErrorContext(ctx, "AdminRoleAdd.err", "error", err)
			return nil, internalError()
		}
	}

	return &pb.CreateRoleResponse{}, commitBindings(ctx, tx)
}

// UpdateRole 按版本替换角色与菜单绑定，版本失效返回 Aborted，编码重复返回 AlreadyExists。
func (systemActions) UpdateRole(ctx context.Context, ety *pb.UpdateRoleRequest) (*pb.UpdateRoleResponse, error) {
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
	defer middleware.RollbackWrite(ctx, tx)
	if err := applyRoleUpdate(ctx, tx, ety); err != nil {
		return nil, err
	}
	return &pb.UpdateRoleResponse{}, commitBindings(ctx, tx)
}

// applyRoleUpdate 共享手工和已确认的角色更新。调用方负责同事务提交角色绑定与回执。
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
		slog.ErrorContext(ctx, "锁定角色失败", "error", err)
		return internalError()
	}

	if err == gorm.ErrRecordNotFound || ety.Version == "" {
		return roleChanged.rpc()
	}
	roleMenuList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "读取角色权限失败", "error", err)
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
		slog.ErrorContext(ctx, "AdminRoleUpdate.err", "error", err)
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
			slog.ErrorContext(ctx, "AdminRoleUpdate.err", "error", err)
			return internalError()
		}
	}

	// 新增
	if len(toAdd) > 0 {
		if err = dao.AdminRoleMenu.BatchCreate(ctx, toAdd); err != nil {
			slog.ErrorContext(ctx, "AdminRoleUpdate.err", "error", err)
			return internalError()
		}
	}

	return nil
}

// DeleteRole 软删除角色并撤销其菜单绑定。
func (systemActions) DeleteRole(ctx context.Context, req *pb.DeleteRoleRequest) (*pb.DeleteRoleResponse, error) {
	id := req.Id
	if id <= 0 {
		return nil, bad()
	}

	ctx, tx, authErr := middleware.BeginWrite(ctx)
	if authErr != nil {
		return nil, authErr
	}
	defer middleware.RollbackWrite(ctx, tx)
	if err := guardRole(ctx, tx, req.Id, nil); err != nil {
		return nil, err
	}

	if err := dao.AdminRole.Delete(ctx, id); err != nil {
		middleware.RollbackWrite(ctx, tx)
		slog.ErrorContext(ctx, "AdminRoleDelete.err", "error", err)
		return nil, internalError()
	}
	if err := dao.AdminRoleMenu.DeleteByRoleId(ctx, id); err != nil {
		middleware.RollbackWrite(ctx, tx)
		slog.ErrorContext(ctx, "AdminRoleDelete.err", "error", err)
		return nil, internalError()
	}
	return &pb.DeleteRoleResponse{}, commitBindings(ctx, tx)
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

// commitBindings 提交授权变更与同一事务内的业务数据，失败时不返回成功回执。
func commitBindings(ctx context.Context, tx *gorm.DB) error {
	if err := middleware.CommitWrite(ctx, tx); err != nil {
		slog.ErrorContext(ctx, "提交授权变更失败", "error", err)
		return internalError()
	}
	return nil
}
