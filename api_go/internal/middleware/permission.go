// Package middleware 核验请求身份与操作权限。
package middleware

import (
	"context"
	"os"
	"sort"
	"strings"

	"connectrpc.com/connect"
	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/model"
	"github.com/golang-jwt/jwt/v4"
	"gorm.io/gorm"
)

// grantsFrom 统一有效绑定条件，多角色和多菜单按并集授权。
const grantsFrom = ` FROM admin_user u
 JOIN admin_user_role ur ON ur.user_id=u.id
 JOIN admin_role r ON r.id=ur.role_id AND r.status=1
 JOIN admin_role_menu rm ON rm.role_id=r.id
 JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1
 JOIN admin_menu_resource mr ON mr.menu_id=m.id
 WHERE u.id=? AND u.status=1`
const granted = "SELECT 1" + grantsFrom + " AND mr.permission=? LIMIT 1"

// Allowed 查询有效授权是否存在，敏感写入传入事务并设置 lock，数据库错误必须拒绝操作。
func Allowed(db *gorm.DB, uid int64, permission string, lock bool) (bool, error) {
	sql := granted
	if lock {
		sql += " FOR SHARE"
	}
	var yes int
	e := db.Raw(sql, uid, permission).Scan(&yes).Error
	return yes == 1, e
}

// Identity 仅接受经现有签名算法和有效期校验的 Bearer 身份。账号状态在授权时查库。
func Identity(ctx context.Context, header string) (context.Context, error) {
	parts := strings.Fields(header)
	invalid := connect.NewError(connect.CodeUnauthenticated, i18n.LoginRequired)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ctx, invalid
	}
	var claims sessionClaims
	token, err := jwt.ParseWithClaims(parts[1], &claims, func(*jwt.Token) (any, error) {
		return []byte(config.App.Middleware.Jwt.Key), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid || claims.ExpiresAt == nil || claims.UserID <= 0 {
		return ctx, invalid
	}
	ctx = context.WithValue(ctx, sessionKey{}, dao.Fingerprint([]byte(parts[1])))
	return context.WithValue(ctx, actorKey{}, &model.AdminUser{ID: claims.UserID}), nil
}

type sessionKey struct{}

// SessionDigest 只供会话查询和撤销使用，内部委托没有浏览器会话。
func SessionDigest(ctx context.Context) string { v, _ := ctx.Value(sessionKey{}).(string); return v }

type actionKey struct{}

func denied() error {
	return connect.NewError(connect.CodePermissionDenied, i18n.PermissionDenied)
}
func unavailable() error {
	return connect.NewError(connect.CodeUnavailable, i18n.PermissionUnavailable)
}

// Authorize 在业务调用前及敏感写事务内复用同一判定，事务中的锁定读防止撤权与授权交错。
func Authorize(ctx context.Context, procedure string, db *gorm.DB, lock bool) (context.Context, error) {
	op, ok := access.System.Methods[procedure]
	if !ok {
		return ctx, denied()
	}
	if op.Public {
		return ctx, nil
	}
	actor, _ := ctx.Value(actorKey{}).(*model.AdminUser)
	if actor == nil {
		return ctx, connect.NewError(connect.CodeUnauthenticated, i18n.LoginRequired)
	}
	var user model.AdminUser
	statement := "SELECT id,status,is_admin FROM admin_user WHERE id=?"
	if lock {
		statement += " FOR SHARE"
	}
	if e := db.Raw(statement, actor.ID).Scan(&user).Error; e != nil {
		return ctx, unavailable()
	}
	if user.Status != 1 {
		return ctx, connect.NewError(connect.CodeUnauthenticated, i18n.AccountUnavailable)
	}
	if digest := SessionDigest(ctx); digest != "" {
		query := "SELECT id FROM admin_session WHERE digest=? AND user_id=? AND expires_at>UNIX_TIMESTAMP()"
		if lock {
			query += " FOR SHARE"
		}
		var sid int64
		if err := db.Raw(query, digest, user.ID).Scan(&sid).Error; err != nil {
			return ctx, unavailable()
		}
		if sid == 0 {
			return ctx, connect.NewError(connect.CodeUnauthenticated, i18n.SessionExpired)
		}
	}
	ctx = context.WithValue(context.WithValue(ctx, actorKey{}, &user), actionKey{}, procedure)
	if op.Permission == "" || user.IsAdmin == 1 {
		return ctx, nil
	}
	allow, err := Allowed(db, user.ID, op.Permission, lock)
	if err != nil {
		return ctx, unavailable()
	}
	if !allow {
		return ctx, denied()
	}
	return ctx, nil
}

// BeginWrite 只允许已通过服务鉴权的调用。事务内再查身份与操作，失败时不产生写入。
func BeginWrite(ctx context.Context) (context.Context, *gorm.DB, error) {
	name, _ := ctx.Value(actionKey{}).(string)
	if ctx.Value(approvalKey{}) == true {
		tx := cli.Session(ctx)
		ctx, e := Authorize(ctx, name, tx, true)
		return ctx, tx, e
	}
	ctx, tx := cli.Begin(ctx)
	if tx.Error != nil {
		return ctx, tx, unavailable()
	}
	ctx, e := Authorize(ctx, name, tx, true)
	if e != nil {
		tx.Rollback()
	}
	return ctx, tx, e
}

// EffectivePermissions 只在读取本人资料时计算。一次取出当前有效绑定，展示结果不得代替写入鉴权。
func EffectivePermissions(ctx context.Context) ([]string, error) {
	actor := CtxUserId(ctx)
	held := map[string]bool{}
	if !CtxIsAdmin(ctx) {
		var codes []string
		statement := "SELECT DISTINCT mr.permission" + grantsFrom
		if err := cli.Session(ctx).Raw(statement, actor).Scan(&codes).Error; err != nil {
			return nil, unavailable()
		}
		for _, code := range codes {
			held[code] = true
		}
	}
	var out []string
	for _, op := range access.System.Methods {
		if op.Permission == "" {
			continue
		}
		allow := CtxIsAdmin(ctx) || held[op.Permission]
		if allow {
			out = append(out, op.Permission)
		}
	}
	if AllowAgent(ctx, cli.Session(ctx), false) {
		out = append(out, "agent.assistant.use")
	} else if CtxIsAdmin(ctx) && os.Getenv("DDSTARTER_AGENT_SETUP") == "1" {
		// 本地未配置模型时只开放说明页，不注册助手接口或授予调用权限。
		out = append(out, "agent.assistant.setup")
	}
	sort.Strings(out)
	return out, nil
}

// AgentEnabled 缺少独立服务配置时不注册任何入口。
func AgentEnabled() bool {
	return os.Getenv("DDSTARTER_AGENT_URL") != "" && os.Getenv("DDSTARTER_AGENT_PROJECT") != "" && len(os.Getenv("DDSTARTER_AGENT_KEY")) >= 32
}

// DelegatedActor 只允许内部接口核验单次签名后调用。账号状态和操作权限仍由 Authorize 核验。
func DelegatedActor(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, actorKey{}, &model.AdminUser{ID: id})
}

// AllowAgent 工具权限独立检查，此处只授予对话能力。可选模块不可用时隐藏入口。
func AllowAgent(ctx context.Context, db *gorm.DB, lock bool) bool {
	if !AgentEnabled() {
		return false
	}
	if CtxIsAdmin(ctx) {
		return true
	}
	query := "SELECT 1 FROM admin_user_role ur JOIN admin_role r ON ur.role_id=r.id AND r.status=1 JOIN admin_agent_role ar ON ar.role_id=r.id WHERE ur.user_id=? LIMIT 1"
	if lock {
		query += " FOR SHARE"
	}
	var yes int
	return db.Raw(query, CtxUserId(ctx)).Scan(&yes).Error == nil && yes == 1
}

type approvalKey struct{}

// ApprovalTransaction 只从已验证的审批凭证恢复会话，事务由决议入口统一管理。
func ApprovalTransaction(ctx context.Context, digest string) context.Context {
	return context.WithValue(context.WithValue(ctx, sessionKey{}, digest), approvalKey{}, true)
}

// CommitWrite 审批操作必须与回执和审计同时提交。
func CommitWrite(ctx context.Context, tx *gorm.DB) error {
	if ctx.Value(approvalKey{}) == true {
		return nil
	}
	return tx.Commit().Error
}

// RollbackWrite 只回滚本层创建的事务。
func RollbackWrite(ctx context.Context, tx *gorm.DB) {
	if ctx.Value(approvalKey{}) != true {
		tx.Rollback()
	}
}
