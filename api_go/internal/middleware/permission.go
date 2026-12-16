// Package middleware 核验请求身份、操作权限及兼容策略。
package middleware

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"ddstarter/api_go/config"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils"

	"connectrpc.com/connect"
	"github.com/casbin/casbin/v2"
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

// Mode 按权限编码选择模块覆盖或全局模式。启动时传空串校验整份配置。
func Mode(permission string) (string, error) {
	tokens := strings.Split(config.App.Authorization, ",")
	mode := tokens[0]
	valid := func(s string) bool { return s == "rbac" || s == "shadow" || s == "casbin" }
	if !valid(mode) {
		return "", errors.New("authorization 须为 rbac、shadow 或 casbin")
	}
	seen := map[string]bool{}
	for _, token := range tokens[1:] {
		k, v, ok := strings.Cut(token, "=")
		if !ok || seen[k] || (k != "role" && k != "menu" && k != "user") || !valid(v) {
			return "", fmt.Errorf("无效授权模块 %s", k)
		}
		seen[k] = true
		if strings.HasPrefix(permission, "system."+k+".") {
			mode = v
		}
	}
	return mode, nil
}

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
	return context.WithValue(ctx, actorKey{}, &model.AdminUser{ID: uid}), nil
}

type actionKey struct{}
type targetKey struct{}

// WithTarget 由入口传入已解码的目标编号，兼容旧库对具体资源路径的限制。
func WithTarget(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, targetKey{}, id)
}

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
	ctx = context.WithValue(context.WithValue(ctx, actorKey{}, &user), actionKey{}, procedure)
	if op.Permission == "" || user.IsAdmin == 1 {
		return ctx, nil
	}
	mode, e := Mode(op.Permission)
	if e != nil {
		return ctx, unavailable()
	}
	var old, next bool
	compare := func(tx *gorm.DB) error {
		if mode != "rbac" {
			legacy, err := legacySnapshot(tx, lock)
			if err != nil {
				return err
			}
			id, _ := ctx.Value(targetKey{}).(int64)
			old, err = legacy.Enforce(strconv.FormatInt(user.ID, 10), strings.Replace(op.Path, ":id", strconv.FormatInt(id, 10), 1), op.Method)
			if err != nil {
				return err
			}
		}
		if mode != "casbin" {
			var err error
			next, err = Allowed(tx, user.ID, op.Permission, lock)
			return err
		}
		return nil
	}
	// 影子比较只执行一次业务，两个判定必须看到同一份已提交的授权数据。
	if mode == "shadow" && !lock {
		e = db.Transaction(compare, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	} else {
		e = compare(db)
	}
	if e != nil {
		return ctx, unavailable()
	}
	if mode == "shadow" && old != next {
		slog.WarnContext(ctx, "权限差异", "user", user.ID, "permission", op.Permission, "casbin", old, "rbac", next)
	}
	if mode == "rbac" && !next || mode != "rbac" && !old {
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
		ctx, err := Authorize(WithTarget(ctx, cast.ToInt64(c.Param("id"))), op.Procedure, cli.Session(ctx), false)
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
	var legacy *casbin.Enforcer
	var out []string
	for _, op := range access.System.Methods {
		if op.Permission == "" {
			continue
		}
		mode, e := Mode(op.Permission)
		if e != nil {
			return nil, unavailable()
		}
		allow := CtxIsAdmin(ctx) || held[op.Permission]
		if !CtxIsAdmin(ctx) && mode != "rbac" {
			if legacy == nil {
				legacy, e = legacySnapshot(cli.Session(ctx), false)
				if e != nil {
					return nil, unavailable()
				}
			}
			allow, e = legacy.Enforce(strconv.FormatInt(actor, 10), strings.Replace(op.Path, ":id", "1", 1), op.Method)
			if e != nil {
				return nil, unavailable()
			}
		}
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
