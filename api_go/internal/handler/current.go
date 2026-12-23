package handler

import (
	"context"
	"strings"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"
	"github.com/dchest/captcha"
)

type peerKey struct{}

// doLogin 验证一次性验证码与加密口令，成功后签发令牌并记录登录，失败返回 Unauthenticated。
func doLogin(ctx context.Context, q *pb.LoginRequest) (*pb.LoginResponse, error) {
	ip, _ := ctx.Value(peerKey{}).(string)
	actor, e := middleware.Authenticate(ctx, q, ip)
	if e != nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, e)
	}
	token, expiry, e := middleware.IssueSession(ctx, actor, ip)
	if e != nil {
		return nil, internalError()
	}
	if id, ok := ctx.Value(loginActorKey{}).(*int64); ok {
		*id = actor.Id
	}
	return &pb.LoginResponse{AccessToken: token, TokenType: "Bearer", ExpiresAt: expiry.Unix()}, nil
}

// doGetPublicKey 取得当前 API 实例的登录公钥。
func doGetPublicKey(context.Context, *pb.GetPublicKeyRequest) (*pb.GetPublicKeyResponse, error) {
	return &pb.GetPublicKeyResponse{PublicKey: sensitive.PublicKey()}, nil
}

// doGetCaptcha 分配验证码编号，图片通过专用 HTTP 路由读取。
func doGetCaptcha(context.Context, *pb.GetCaptchaRequest) (*pb.GetCaptchaResponse, error) {
	return &pb.GetCaptchaResponse{CaptchaId: captcha.NewLen(4)}, nil
}

// 退出仅撤销本次令牌，其他设备继续有效。
func (systemActions) Logout(ctx context.Context, _ *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	if cli.Session(ctx).Exec("DELETE FROM admin_session WHERE user_id=? AND digest=?", middleware.CtxUserId(ctx), middleware.SessionDigest(ctx)).Error != nil {
		return nil, internalError()
	}
	return &pb.LogoutResponse{}, nil
}

// GetCurrentUser 读取本人资料及当前可用的操作编码。
func (systemActions) GetCurrentUser(ctx context.Context, _ *pb.GetCurrentUserRequest) (*pb.GetCurrentUserResponse, error) {
	user, e := dao.AdminUser.GetByUserId(ctx, middleware.CtxUserId(ctx))
	if e != nil {
		return nil, internalError()
	}
	if user == nil || user.Status != 1 {
		return nil, forbidden()
	}
	permissions, err := middleware.EffectivePermissions(ctx)
	if err != nil {
		return nil, err
	}
	return &pb.GetCurrentUserResponse{Item: dao.AdminUser.Message(user), Permissions: permissions}, nil
}

// ListCurrentMenus 按本人启用的角色和菜单生成导航树。
func (systemActions) ListCurrentMenus(ctx context.Context, _ *pb.ListCurrentMenusRequest) (*pb.ListCurrentMenusResponse, error) {
	var list dao.MenuList
	var e error
	if middleware.CtxIsAdmin(ctx) {
		enabled := int32(1)
		list, e = dao.AdminMenu.Search(ctx, middleware.CtxUserId(ctx), true, &pb.ListMenusRequest{Status: &enabled})
	} else {
		list, e = dao.AdminMenu.EnabledForUser(ctx, middleware.CtxUserId(ctx))
	}
	if e != nil {
		return nil, internalError()
	}
	return &pb.ListCurrentMenusResponse{Items: tree(list.Messages())}, nil
}

// UpdateCurrentUser 修改本人资料，不改变登录名、状态或权限。
func (systemActions) UpdateCurrentUser(ctx context.Context, q *pb.UpdateCurrentUserRequest) (*pb.UpdateCurrentUserResponse, error) {
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return nil, e
	}
	defer middleware.RollbackWrite(ctx, tx)
	e = dao.AdminUser.Update(ctx, &pb.UpdateUserRequest{Id: middleware.CtxUserId(ctx), Name: q.Name, Email: q.Email, Phone: q.Phone, Remark: q.Remark}, []interface{}{"name", "email", "phone", "remark"})
	if e != nil || middleware.CommitWrite(ctx, tx) != nil {
		return nil, internalError()
	}
	return &pb.UpdateCurrentUserResponse{}, nil
}

// ChangePassword 校验原密码后只更新本人的密码摘要，原密码错误返回 InvalidArgument。
func (systemActions) ChangePassword(ctx context.Context, q *pb.ChangePasswordRequest) (*pb.ChangePasswordResponse, error) {
	old, e := sensitive.DecryptPassword(q.OldPassword)
	if e != nil {
		return nil, bad()
	}
	next, e := sensitive.DecryptPassword(q.NewPassword)
	if e != nil || len(next) < 8 || len(next) > 72 || strings.TrimSpace(next) == "" {
		return nil, bad()
	}
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return nil, e
	}
	defer middleware.RollbackWrite(ctx, tx)
	var user model.AdminUser
	if err := tx.Raw("SELECT id,password FROM admin_user WHERE id=? AND status=1 FOR UPDATE", middleware.CtxUserId(ctx)).Scan(&user).Error; err != nil {
		return nil, internalError()
	}
	if !sensitive.IPasswordImpl.Compare(user.Password, old) {
		return nil, connect.NewError(connect.CodeInvalidArgument, i18n.InvalidPassword)
	}
	// 只写密码列，避免空值覆盖资料及账号状态。
	hash, e := sensitive.IPasswordImpl.Encrypt(next)
	if e != nil || tx.Model(&user).Update("password", hash).Error != nil || tx.Exec("DELETE FROM admin_session WHERE user_id=? AND digest<>?", user.ID, middleware.SessionDigest(ctx)).Error != nil || middleware.CommitWrite(ctx, tx) != nil {
		return nil, internalError()
	}
	return &pb.ChangePasswordResponse{}, nil
}
