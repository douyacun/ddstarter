package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/dchest/captcha"
	"github.com/go-admin-prime/go_admin_prime/config"
	"github.com/go-admin-prime/go_admin_prime/internal/cli"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/entity"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"github.com/go-admin-prime/go_admin_prime/internal/utils"
	"github.com/go-admin-prime/go_admin_prime/internal/utils/sensitive"
	"github.com/hertz-contrib/jwt"
	"github.com/pkg/errors"
	"github.com/spf13/cast"
	"log"
	"net/http"
	"strings"
	"time"
)

var (
	identityKey    = "admin_user_id"
	adminUserKey   = "admin_user"
	AuthMiddleware *jwt.HertzJWTMiddleware
)

type AdminUser struct {
	Id int64
}

func NewJwtMiddleware() {
	// the jwt middleware
	var err error
	AuthMiddleware, err = jwt.New(&jwt.HertzJWTMiddleware{
		Realm:       "go-admin-prime",
		Key:         []byte(config.App.Middleware.Jwt.Key),
		Timeout:     24 * time.Hour,
		MaxRefresh:  24 * time.Hour,
		IdentityKey: identityKey,
		// 可以在get请求中使用token来鉴权或者在请求头中 Authorization
		TokenLookup: "query:token,header:Authorization",
		PayloadFunc: func(data interface{}) jwt.MapClaims {
			if v, ok := data.(*AdminUser); ok {
				return jwt.MapClaims{
					identityKey: v.Id,
				}
			}
			return jwt.MapClaims{}
		},
		IdentityHandler: func(ctx context.Context, c *app.RequestContext) interface{} {
			claims := jwt.ExtractClaims(ctx, c)
			return &AdminUser{
				Id: cast.ToInt64(claims[identityKey]),
			}
		},
		Authenticator: func(ctx context.Context, c *app.RequestContext) (interface{}, error) {
			var loginVals entity.LoginForm
			if err = c.BindAndValidate(&loginVals); err != nil {
				return "", jwt.ErrMissingLoginValues
			}
			cli.Logger.CtxDebugf(ctx, "login: %+v", loginVals)

			if config.App.Env != "prod" {
				if loginVals.CaptchaCode != "6666" && !captcha.VerifyString(loginVals.CaptchaId, loginVals.CaptchaCode) {
					return "", errors.New("验证码错误")
				}
			} else {
				if !captcha.VerifyString(loginVals.CaptchaId, loginVals.CaptchaCode) {
					return "", errors.New("验证码错误")
				}
			}

			username := loginVals.Username
			password, err := sensitive.DecryptPassword(loginVals.Password)
			if err != nil {
				return "", jwt.ErrFailedAuthentication
			}
			accountLockKey := fmt.Sprintf("login:account:%s", username)
			ipLockKey := fmt.Sprintf("login:ip:%s", c.ClientIP())

			//- 失败限制：同一用户名连续失败5次后锁定30分钟
			accountErrCount := int64(0)
			if accountErrCount, err = cli.RedisClient.Incr(ctx, accountLockKey).Result(); err != nil {
				cli.Logger.CtxErrorf(ctx, "jwt.Authenticator account.lock.incr err %v", err)
			} else if accountErrCount == 1 {
				_, _ = cli.RedisClient.Expire(ctx, accountLockKey, 30*time.Minute).Result()
			} else if accountErrCount > 5 {
				return nil, errors.New("重试次数过多，请30分钟后再试")
			}

			//- IP限制：同一IP连续失败10次后锁定1小时
			if ipErrCount, _ := cli.RedisClient.Get(ctx, ipLockKey).Int64(); ipErrCount > 10 {
				return nil, errors.New("重试次数过多，请1小时后再试")
			}

			adminUser, err := dao.AdminUser.GetByUserName(ctx, username)
			if err != nil || adminUser == nil {
				cli.Logger.CtxErrorf(ctx, "jwt.Authenticator.err username %s err %v", username, err)
				return nil, jwt.ErrFailedAuthentication
			}

			if sensitive.IPasswordImpl.Compare(adminUser.Password, password) {
				// 登录成功，释放锁
				_, _ = cli.RedisClient.Del(ctx, accountLockKey).Result()
				loginLog := &model.AdminUserLoginLog{
					UserID: adminUser.ID,
					IP:     c.ClientIP(),
				}
				// 记录登录日志ip
				_ = dao.AdminUserLoginLog.Create(ctx, loginLog)

				return &AdminUser{
					Id: adminUser.ID,
				}, nil
			}
			_, _ = cli.RedisClient.Incr(ctx, ipLockKey).Result()

			// 密码错误
			if accountErrCount >= 5 {
				return nil, errors.Errorf("密码错误，请30分钟后再试")
			} else {
				return nil, errors.Errorf("密码错误,还可以输入%d次", 5-accountErrCount)
			}
		},
		LoginResponse: func(ctx context.Context, c *app.RequestContext, code int, token string, time time.Time) {
			utils.SuccessResp(c, utils.H{"access_token": token, "expires_at": time, "token_type": "Bearer"})
			return
		},
		Authorizator: func(data interface{}, ctx context.Context, c *app.RequestContext) bool {
			if v, ok := data.(*AdminUser); ok && v.Id > 0 {
				return true
			}

			return false
		},
		Unauthorized: func(ctx context.Context, c *app.RequestContext, code int, message string) {
			c.Abort()
			utils.UnAuthResp(c, code, message)
		},
	})
	if err != nil {
		log.Fatal("JWT Error:" + err.Error())
	}
}

func Auth() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		obj := string(c.Request.Path())
		act := string(c.Request.Method())

		//cli.Logger.CtxDebugf(ctx, "request.path %s, skipPaths: %v", c.Request.Path(), config.App.Middleware.Auth.SkipPaths)
		if SkipPath(obj, config.App.Middleware.Jwt.SkipPaths) {
			c.Next(ctx)
			return
		}
		claims, err := AuthMiddleware.GetClaimsFromJWT(ctx, c)
		if err != nil {
			AuthMiddleware.Unauthorized(ctx, c, http.StatusUnauthorized, AuthMiddleware.HTTPStatusMessageFunc(err, ctx, c))
			return
		}

		switch v := claims["exp"].(type) {
		case nil:
			AuthMiddleware.Unauthorized(ctx, c, http.StatusBadRequest, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrMissingExpField, ctx, c))
			return
		case float64:
			if int64(v) < AuthMiddleware.TimeFunc().Unix() {
				AuthMiddleware.Unauthorized(ctx, c, http.StatusUnauthorized, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrExpiredToken, ctx, c))
				return
			}
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				AuthMiddleware.Unauthorized(ctx, c, http.StatusBadRequest, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrWrongFormatOfExp, ctx, c))
				return
			}
			if n < AuthMiddleware.TimeFunc().Unix() {
				AuthMiddleware.Unauthorized(ctx, c, http.StatusUnauthorized, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrExpiredToken, ctx, c))
				return
			}
		default:
			AuthMiddleware.Unauthorized(ctx, c, http.StatusBadRequest, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrWrongFormatOfExp, ctx, c))
		}

		identity := cast.ToInt64(claims[identityKey])
		if identity <= 0 {
			AuthMiddleware.Unauthorized(ctx, c, http.StatusForbidden, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrForbidden, ctx, c))
			return
		}
		// 登录账号
		adminUser, err := dao.AdminUser.GetByUserId(ctx, identity)
		if err != nil || adminUser == nil {
			AuthMiddleware.Unauthorized(ctx, c, http.StatusForbidden, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrForbidden, ctx, c))
			return
		}
		// 确保有效账号
		if adminUser.Status != 1 {
			AuthMiddleware.Unauthorized(ctx, c, http.StatusForbidden, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrForbidden, ctx, c))
			return
		}
		c.Set(adminUserKey, adminUser)
		ctx = context.WithValue(ctx, adminUserKey, adminUser)
		if adminUser.IsAdmin == 1 {
			c.Next(ctx)
			return
		}

		// Casbin 鉴权
		if SkipPath(obj, config.App.Middleware.Casbin.SkipPaths) {
			c.Next(ctx)
			return
		}
		ok, err := Enforcer.Enforce(cast.ToString(identity), obj, act)
		cli.Logger.CtxDebugf(ctx, "权限验证:%v, path: %s act: %s", err, obj, act)
		if err != nil {
			cli.Logger.CtxErrorf(ctx, "权限验证.error:%v, path: %s act: %s", err, obj, act)
			utils.ErrorResp(c)
			c.Abort()
			return
		}
		if !ok {
			AuthMiddleware.Unauthorized(ctx, c, http.StatusForbidden, AuthMiddleware.HTTPStatusMessageFunc(jwt.ErrForbidden, ctx, c))
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

func CtxUserId(ctx context.Context) int64 {
	v := ctx.Value(adminUserKey).(*model.AdminUser)
	return v.ID
}

func CtxIsAdmin(ctx context.Context) bool {
	v := ctx.Value(adminUserKey).(*model.AdminUser)
	return v.IsAdmin == 1
}

// SkipPath 检查路径是否在白名单内
func SkipPath(path string, pathList []string) bool {
	for _, pattern := range pathList {
		// 处理单级泛匹配 (如 /api/*)
		if strings.HasSuffix(pattern, "/*") {
			prefix := strings.TrimSuffix(pattern, "/*")
			if strings.HasPrefix(path, prefix) && strings.Contains(strings.TrimPrefix(path, prefix), "/") {
				return true
			}
		}
		// 精确匹配
		if path == pattern {
			return true
		}
	}
	return false
}
