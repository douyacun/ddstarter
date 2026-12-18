// Package middleware 核验请求身份与操作权限。
package middleware

import (
	"context"
	"ddstarter/api_go/internal/dao"
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils"

	"connectrpc.com/connect"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/spf13/cast"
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
	c := app.NewContext(0)
	c.Request.Header.Set("Authorization", header)
	claims, err := AuthMiddleware.GetClaimsFromJWT(ctx, c)
	uid := cast.ToInt64(claims[identityKey])
	if err != nil || uid <= 0 || cast.ToInt64(claims["exp"]) <= time.Now().Unix() {
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("请重新登录"))
	}
	parts := strings.Fields(header)
	if len(parts) != 2 {
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("请重新登录"))
	}
	ctx = context.WithValue(ctx, sessionKey{}, dao.Fingerprint([]byte(parts[1])))
	return context.WithValue(ctx, actorKey{}, &model.AdminUser{ID: uid}), nil
}

type sessionKey struct{}

// SessionDigest 只供会话查询和撤销使用，内部委托没有浏览器会话。
func SessionDigest(ctx context.Context) string { v, _ := ctx.Value(sessionKey{}).(string); return v }

type actionKey struct{}

func denied() error {
	return connect.NewError(connect.CodePermissionDenied, errors.New("无操作权限"))
}
func unavailable() error {
	return connect.NewError(connect.CodeUnavailable, errors.New("无法核对权限"))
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
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("请重新登录"))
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
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("账号不可用"))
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
			return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("会话已失效，请重新登录"))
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

// Auth 对扩展入口使用与系统服务一致的授权检查。管理操作在两个入口共用的服务内按固定方法授权。
func Auth() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		path := string(c.Request.Path())
		if path == "/api/v1/captcha/image" && string(c.Request.Method()) == "GET" {
			c.Next(ctx)
			return
		}
		op, ok := access.System.Routes[string(c.Request.Method())+" "+c.FullPath()]
		if !ok {
			utils.UnAuthResp(c, 403, "未声明的接口")
			c.Abort()
			return
		}
		if !op.Public {
			var e error
			ctx, e = Identity(ctx, string(c.GetHeader("Authorization")))
			if e != nil {
				utils.UnAuthResp(c, 401, "请重新登录")
				c.Abort()
				return
			}
		}
		ctx, err := Authorize(ctx, op.Procedure, cli.Session(ctx), false)
		if err != nil {
			utils.UnAuthResp(c, 403, "无法授权")
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

// BeginWrite 只允许已通过服务鉴权的调用。事务内再查身份与操作，失败时不产生写入。
func BeginWrite(ctx context.Context) (context.Context, *gorm.DB, error) {
	name, _ := ctx.Value(actionKey{}).(string)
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
