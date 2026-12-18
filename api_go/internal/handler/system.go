// Package handler 为 Connect 与兼容 REST 提供统一的系统业务入口。
package handler

import (
	"context"
	common "ddstarter/api_go/gen/common/v1"

	"ddstarter/api_go/internal/model"
	"log/slog"
	"net"
	"strings"
	"time"

	pb "ddstarter/api_go/gen/system/v1"
	rpc "ddstarter/api_go/gen/system/v1/systemv1connect"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/middleware"

	"connectrpc.com/connect"
	"github.com/cloudwego/hertz/pkg/route"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// System 串联身份校验、授权和应用逻辑，调用方必须传入原请求头。
// 各方法由 invoke 按 Proto 声明统一授权，兼容入口约定见 M2 使用与迁移说明。
type System struct{}
type traceKey struct{}
type loginActorKey struct{}

// WithTrace 仅接收网关生成的本次追踪编号，不把凭据或请求体写入日志。
func WithTrace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceKey{}, id)
}

// invoke 是两种入口共用的授权边界。操作由方法常量指定，不接受客户端提供的权限。
func invoke[Q, R any](ctx context.Context, method string, req *connect.Request[Q], fn func(context.Context, *Q) (*R, error)) (resp *connect.Response[R], err error) {
	op, ok := access.System.Methods[method]
	if !ok {
		return nil, forbidden()
	}
	source := "rpc"
	if ctx.Value(peerKey{}) != nil {
		source = "rest"
	} else {
		ip, _, _ := net.SplitHostPort(req.Peer().Addr)
		ctx = context.WithValue(ctx, peerKey{}, ip)
	}
	var actor, target int64
	if method == rpc.AccountServiceLoginProcedure {
		ctx = context.WithValue(ctx, loginActorKey{}, &actor)
	}
	if q, ok := any(req.Msg).(interface{ GetId() int64 }); ok {
		target = q.GetId()
	}
	requestID := any(req.Msg).(interface{ GetBaseParam() *common.BaseParam }).GetBaseParam().GetRequestId()
	if len(requestID) > 128 {
		requestID = ""
	}
	switch m := any(req.Msg).(type) {
	case *pb.SaveMemberRequest:
		target = m.Item.GetId()
	case *pb.SaveSettingRequest:
		target = m.Item.GetId()
	case *pb.SaveDictionaryRequest:
		target = m.Item.GetId()
	}
	defer func() {
		result := "ok"
		if err != nil {
			result = connect.CodeOf(err).String()
		}
		// 读操作只在失败时审计，避免权限刷新、列表查询不断写入审计表。
		trace, _ := ctx.Value(traceKey{}).(string)
		write := op.Method != "GET" && !strings.HasSuffix(op.Permission, ".list") && method != rpc.OperationsServiceOverviewProcedure
		if method == rpc.AccountServiceLoginProcedure || (!op.Public && actor != 0 && (err != nil || write)) {
			ip, _ := ctx.Value(peerKey{}).(string)
			auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if cli.CfDb.WithContext(auditCtx).Create(&model.AdminAudit{Actor: actor, Target: target, Operation: method, Result: result, IP: ip, Trace: trace, RequestID: requestID}).Error != nil {
				slog.ErrorContext(ctx, "审计写入失败", "trace", trace, "procedure", method)
			}
		}
		slog.InfoContext(ctx, "系统操作", "request_id", requestID, "trace", ctx.Value(traceKey{}), "entry", source, "actor", actor, "procedure", method, "permission", op.Permission, "target", target, "result", result)
	}()
	if !op.Public {
		ctx, err = middleware.Identity(ctx, req.Header().Get("Authorization"))
		if err != nil {
			return nil, err
		}
		actor = middleware.CtxUserId(ctx)
	}
	ctx, err = middleware.Authorize(ctx, method, cli.CfDb.WithContext(ctx), false)
	if err != nil {
		return nil, err
	}
	out, err := fn(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

// RPCGuard 在进入业务前校验注册方法和描述符，未知方法拒绝。
func RPCGuard(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		spec := req.Spec()
		m, ok := spec.Schema.(protoreflect.MethodDescriptor)
		if _, found := access.System.Methods[spec.Procedure]; !found || !ok || spec.Procedure != "/"+string(m.Parent().FullName())+"/"+string(m.Name()) {
			return nil, forbidden()
		}
		return next(ctx, req)
	}
}

// ListRoles 分页查询未删除角色，返回摘要和符合条件的总数。
func (System) ListRoles(ctx context.Context, req *connect.Request[pb.ListRolesRequest]) (*connect.Response[pb.ListRolesResponse], error) {
	return invoke(ctx, rpc.RoleServiceListRolesProcedure, req, doListRoles)
}

// GetRole 读取角色绑定、关联账号数及编辑版本。
func (System) GetRole(ctx context.Context, req *connect.Request[pb.GetRoleRequest]) (*connect.Response[pb.GetRoleResponse], error) {
	return invoke(ctx, rpc.RoleServiceGetRoleProcedure, req, doGetRole)
}

// CreateRole 创建角色与菜单绑定，编码冲突返回 AlreadyExists。
func (System) CreateRole(ctx context.Context, req *connect.Request[pb.CreateRoleRequest]) (*connect.Response[pb.CreateRoleResponse], error) {
	return invoke(ctx, rpc.RoleServiceCreateRoleProcedure, req, doCreateRole)
}

// UpdateRole 按版本替换角色与菜单绑定，版本失效返回 Aborted，编码重复返回 AlreadyExists。
func (System) UpdateRole(ctx context.Context, req *connect.Request[pb.UpdateRoleRequest]) (*connect.Response[pb.UpdateRoleResponse], error) {
	return invoke(ctx, rpc.RoleServiceUpdateRoleProcedure, req, doUpdateRole)
}

// DeleteRole 软删除角色并撤销其菜单绑定。
func (System) DeleteRole(ctx context.Context, req *connect.Request[pb.DeleteRoleRequest]) (*connect.Response[pb.DeleteRoleResponse], error) {
	return invoke(ctx, rpc.RoleServiceDeleteRoleProcedure, req, doDeleteRole)
}

// ListMenus 按条件查询菜单树，角色编辑可请求写操作分类。
func (System) ListMenus(ctx context.Context, req *connect.Request[pb.ListMenusRequest]) (*connect.Response[pb.ListMenusResponse], error) {
	return invoke(ctx, rpc.MenuServiceListMenusProcedure, req, doListMenus)
}

// GetMenu 读取菜单详情及其资源绑定。
func (System) GetMenu(ctx context.Context, req *connect.Request[pb.GetMenuRequest]) (*connect.Response[pb.GetMenuResponse], error) {
	return invoke(ctx, rpc.MenuServiceGetMenuProcedure, req, doGetMenu)
}

// CreateMenu 创建菜单并在同一事务保存资源。
func (System) CreateMenu(ctx context.Context, req *connect.Request[pb.CreateMenuRequest]) (*connect.Response[pb.CreateMenuResponse], error) {
	return invoke(ctx, rpc.MenuServiceCreateMenuProcedure, req, doCreateMenu)
}

// UpdateMenu 更新菜单及资源绑定。
func (System) UpdateMenu(ctx context.Context, req *connect.Request[pb.UpdateMenuRequest]) (*connect.Response[pb.UpdateMenuResponse], error) {
	return invoke(ctx, rpc.MenuServiceUpdateMenuProcedure, req, doUpdateMenu)
}

// DeleteMenu 软删除菜单并移除资源。
func (System) DeleteMenu(ctx context.Context, req *connect.Request[pb.DeleteMenuRequest]) (*connect.Response[pb.DeleteMenuResponse], error) {
	return invoke(ctx, rpc.MenuServiceDeleteMenuProcedure, req, doDeleteMenu)
}

// ListUsers 分页查询未删除账号并合并各自角色。
func (System) ListUsers(ctx context.Context, req *connect.Request[pb.ListUsersRequest]) (*connect.Response[pb.ListUsersResponse], error) {
	return invoke(ctx, rpc.UserServiceListUsersProcedure, req, doListUsers)
}

// GetUser 读取账号及角色绑定，不返回密码摘要。
func (System) GetUser(ctx context.Context, req *connect.Request[pb.GetUserRequest]) (*connect.Response[pb.GetUserResponse], error) {
	return invoke(ctx, rpc.UserServiceGetUserProcedure, req, doGetUser)
}

// CreateUser 创建账号与角色分组，登录名冲突返回 AlreadyExists。
func (System) CreateUser(ctx context.Context, req *connect.Request[pb.CreateUserRequest]) (*connect.Response[pb.CreateUserResponse], error) {
	return invoke(ctx, rpc.UserServiceCreateUserProcedure, req, doCreateUser)
}

// UpdateUser 更新账号资料并替换角色，密码留空时保留原摘要。
func (System) UpdateUser(ctx context.Context, req *connect.Request[pb.UpdateUserRequest]) (*connect.Response[pb.UpdateUserResponse], error) {
	return invoke(ctx, rpc.UserServiceUpdateUserProcedure, req, doUpdateUser)
}

// DeleteUser 软删除账号并移除角色分组，保留登录名。
func (System) DeleteUser(ctx context.Context, req *connect.Request[pb.DeleteUserRequest]) (*connect.Response[pb.DeleteUserResponse], error) {
	return invoke(ctx, rpc.UserServiceDeleteUserProcedure, req, doDeleteUser)
}

// Login 验证一次性验证码与加密口令，成功后签发令牌并记录登录，失败返回 Unauthenticated。
func (System) Login(ctx context.Context, req *connect.Request[pb.LoginRequest]) (*connect.Response[pb.LoginResponse], error) {
	return invoke(ctx, rpc.AccountServiceLoginProcedure, req, doLogin)
}

// GetPublicKey 取得当前 API 实例的登录公钥。
func (System) GetPublicKey(ctx context.Context, req *connect.Request[pb.GetPublicKeyRequest]) (*connect.Response[pb.GetPublicKeyResponse], error) {
	return invoke(ctx, rpc.AccountServiceGetPublicKeyProcedure, req, doGetPublicKey)
}

// GetCaptcha 分配验证码编号，图片通过兼容 HTTP 路由读取。
func (System) GetCaptcha(ctx context.Context, req *connect.Request[pb.GetCaptchaRequest]) (*connect.Response[pb.GetCaptchaResponse], error) {
	return invoke(ctx, rpc.AccountServiceGetCaptchaProcedure, req, doGetCaptcha)
}

// GetCurrentUser 读取本人资料及当前可用的操作编码。
func (System) GetCurrentUser(ctx context.Context, req *connect.Request[pb.GetCurrentUserRequest]) (*connect.Response[pb.GetCurrentUserResponse], error) {
	return invoke(ctx, rpc.AccountServiceGetCurrentUserProcedure, req, doGetCurrentUser)
}

// ListCurrentMenus 按本人启用的角色和菜单生成导航树。
func (System) ListCurrentMenus(ctx context.Context, req *connect.Request[pb.ListCurrentMenusRequest]) (*connect.Response[pb.ListCurrentMenusResponse], error) {
	return invoke(ctx, rpc.AccountServiceListCurrentMenusProcedure, req, doListCurrentMenus)
}

// UpdateCurrentUser 修改本人资料，不改变登录名、状态或权限。
func (System) UpdateCurrentUser(ctx context.Context, req *connect.Request[pb.UpdateCurrentUserRequest]) (*connect.Response[pb.UpdateCurrentUserResponse], error) {
	return invoke(ctx, rpc.AccountServiceUpdateCurrentUserProcedure, req, doUpdateCurrentUser)
}

// ChangePassword 校验原密码后只更新本人的密码摘要，原密码错误返回 InvalidArgument。
func (System) ChangePassword(ctx context.Context, req *connect.Request[pb.ChangePasswordRequest]) (*connect.Response[pb.ChangePasswordResponse], error) {
	return invoke(ctx, rpc.AccountServiceChangePasswordProcedure, req, doChangePassword)
}

// Logout 撤销当前会话，客户端清除本地令牌。
func (System) Logout(ctx context.Context, req *connect.Request[pb.LogoutRequest]) (*connect.Response[pb.LogoutResponse], error) {
	return invoke(ctx, rpc.AccountServiceLogoutProcedure, req, doLogout)
}

// RegisterREST 将旧路由绑定到同一组已授权的系统方法，保留历史响应格式。
func RegisterREST(group *route.RouterGroup) {
	s := System{}
	register(group, rpc.RoleServiceListRolesProcedure, s.ListRoles)
	register(group, rpc.RoleServiceGetRoleProcedure, s.GetRole)
	register(group, rpc.RoleServiceCreateRoleProcedure, s.CreateRole)
	register(group, rpc.RoleServiceUpdateRoleProcedure, s.UpdateRole)
	register(group, rpc.RoleServiceDeleteRoleProcedure, s.DeleteRole)
	register(group, rpc.MenuServiceListMenusProcedure, s.ListMenus)
	register(group, rpc.MenuServiceGetMenuProcedure, s.GetMenu)
	register(group, rpc.MenuServiceCreateMenuProcedure, s.CreateMenu)
	register(group, rpc.MenuServiceUpdateMenuProcedure, s.UpdateMenu)
	register(group, rpc.MenuServiceDeleteMenuProcedure, s.DeleteMenu)
	register(group, rpc.UserServiceListUsersProcedure, s.ListUsers)
	register(group, rpc.UserServiceGetUserProcedure, s.GetUser)
	register(group, rpc.UserServiceCreateUserProcedure, s.CreateUser)
	register(group, rpc.UserServiceUpdateUserProcedure, s.UpdateUser)
	register(group, rpc.UserServiceDeleteUserProcedure, s.DeleteUser)
	register(group, rpc.AccountServiceLoginProcedure, s.Login)
	register(group, rpc.AccountServiceGetPublicKeyProcedure, s.GetPublicKey)
	register(group, rpc.AccountServiceGetCaptchaProcedure, s.GetCaptcha)
	register(group, rpc.AccountServiceGetCurrentUserProcedure, s.GetCurrentUser)
	register(group, rpc.AccountServiceListCurrentMenusProcedure, s.ListCurrentMenus)
	register(group, rpc.AccountServiceUpdateCurrentUserProcedure, s.UpdateCurrentUser)
	register(group, rpc.AccountServiceChangePasswordProcedure, s.ChangePassword)
	register(group, rpc.AccountServiceLogoutProcedure, s.Logout)
}
