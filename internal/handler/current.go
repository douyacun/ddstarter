package handler

import (
	"context"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/middleware"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"

	"github.com/cloudwego/hertz/pkg/app"
	"net/http"
)

// CurrentUser
// @Summary 当前登录用户信息
// @Tags current
// @Accept application/json
// @Produce application/json
// @Success	200	{object}	utils.BaseResp{data=entity.AdminUser}	"ok"
// @Router /api/v1/current/user [get]
func CurrentUser(ctx context.Context, c *app.RequestContext) {
	userId := middleware.CtxUserId(ctx)
	user, err := dao.AdminUser.GetByUserId(ctx, userId)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "CurrentUser.GetByUserId err: %v", err)
		utils.ErrorResp(c)
		return
	}
	if user == nil || user.Status != 1 {
		utils.UnAuthResp(c, http.StatusUnauthorized, "请重新登录")
		return
	}

	utils.SuccessResp(c, dao.AdminUser.ToEty(user))
}

func CurrentMenu(ctx context.Context, c *app.RequestContext) {
	//if middleware.CtxIsAdmin(ctx) {
	//	AdminMenuList(ctx, c)
	//	return
	//}
	userRoleList, err := dao.AdminUserRole.FindByUserIds(ctx, middleware.CtxUserId(ctx))
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserRole.FindByUserIds err: %v", err)
		utils.ErrorResp(c)
		return
	}
	// 没有角色
	if len(userRoleList) == 0 {
		utils.SuccessResp(c, nil)
		return
	}
	roleMenuList, err := dao.AdminRoleMenu.FindByRoleIds(ctx, userRoleList.GetRoleIdList()...)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserRole.FindByUserIds err: %v", err)
		utils.ErrorResp(c)
		return
	}
	// 没有菜单
	if len(roleMenuList) == 0 {
		utils.SuccessResp(c, nil)
		return
	}

	menuList, err := dao.AdminMenu.FindByIds(ctx, roleMenuList.GetMenuIdList()...)
	if err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserRole.FindByUserIds err: %v", err)
		utils.ErrorResp(c)
		return
	}
	etyList := menuList.ToEtyList()

	utils.SuccessResp(c, etyList.ToTree())
}

func CurrentUserUpdate(ctx context.Context, c *app.RequestContext) {
	ety := &entity.AdminUser{}
	if err := c.BindAndValidate(ety); err != nil {
		utils.BadReq(c)
		return
	}
	ety.ID = middleware.CtxUserId(ctx)

	if err := dao.AdminUser.Update(ctx, ety, []interface{}{"name", "email", "phone", "remark"}); err != nil {
		cli.Logger.CtxErrorf(ctx, "AdminUserUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}
	utils.SuccessResp(c, nil)
}

func CurrentPasswordUpdate(ctx context.Context, c *app.RequestContext) {
	form := new(entity.UpdateLoginPassword)
	if err := c.BindAndValidate(form); err != nil {
		utils.BadReq(c)
		return
	}
	oldPassword, err := sensitive.DecryptPassword(form.OldPassword)
	if err != nil {
		utils.BadReq(c)
		return
	}
	newPassword, err := sensitive.DecryptPassword(form.NewPassword)
	if err != nil {
		utils.BadReq(c)
		return
	}
	user, err := dao.AdminUser.GetByUserId(ctx, middleware.CtxUserId(ctx))
	if err != nil || user == nil || !sensitive.IPasswordImpl.Compare(user.Password, oldPassword) {
		utils.UnAuthResp(c, http.StatusUnauthorized, "旧密码错误")
		return
	}
	if err = dao.AdminUser.Update(ctx, &entity.AdminUser{ID: user.ID, Password: newPassword}, nil); err != nil {
		cli.Logger.CtxErrorf(ctx, "CurrentPasswordUpdate.err %v", err)
		utils.ErrorResp(c)
		return
	}
	utils.SuccessResp(c, nil)
}
