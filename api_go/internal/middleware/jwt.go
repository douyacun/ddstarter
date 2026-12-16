package middleware

import (
	"context"
	"log"
	"time"

	"ddstarter/api_go/config"
	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"

	"github.com/dchest/captcha"
	"github.com/hertz-contrib/jwt"
	"github.com/pkg/errors"
)

type actorKey struct{}

var (
	identityKey = "admin_user_id"

	// AuthMiddleware 供登录签发与两种入口的身份解析共用。
	AuthMiddleware *jwt.HertzJWTMiddleware
)

// AdminUser 携带令牌签发所需的账号编号，管理员身份须另行查库。
type AdminUser struct {
	Id int64
}

// NewJwtMiddleware 配置共享签发器和请求头解析器，不从查询参数读取凭据。
func NewJwtMiddleware() {
	// 两种入口共用令牌签发和解析，登录校验在 Authenticate 中完成。
	var err error
	AuthMiddleware, err = jwt.New(&jwt.HertzJWTMiddleware{
		Realm:       "ddstarter",
		Key:         []byte(config.App.Middleware.Jwt.Key),
		Timeout:     24 * time.Hour,
		MaxRefresh:  24 * time.Hour,
		IdentityKey: identityKey,
		TokenLookup: "header:Authorization",
		PayloadFunc: func(data interface{}) jwt.MapClaims {
			if v, ok := data.(*AdminUser); ok {
				return jwt.MapClaims{
					identityKey: v.Id,
				}
			}
			return jwt.MapClaims{}
		},
	})
	if err != nil {
		log.Fatal("令牌组件初始化失败：" + err.Error())
	}
}

// Authenticate 供两个入口共用验证码、解密、账号状态和失败限制。
func Authenticate(ctx context.Context, loginVals *pb.LoginRequest, ip string) (interface{}, error) {
	// 所有环境共用真实验证码校验，避免模板保留固定通行码。
	if !captcha.VerifyString(loginVals.CaptchaId, loginVals.CaptchaCode) {
		return "", errors.New("验证码错误")
	}

	username := loginVals.Username
	password, err := sensitive.DecryptPassword(loginVals.Password)
	if err != nil {
		return "", errors.New("账号或密码错误")
	}
	accountLockKey := config.App.Redis.Key("login:account:" + username)
	ipLockKey := config.App.Redis.Key("login:ip:" + ip)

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
	if ipErrCount, _ := cli.RedisClient.Get(ctx, ipLockKey).Int64(); ipErrCount >= 10 {
		return nil, errors.New("重试次数过多，请1小时后再试")
	}

	adminUser, err := dao.AdminUser.GetByUserName(ctx, username)
	if err != nil || adminUser == nil {
		if err != nil {
			cli.Logger.CtxErrorf(ctx, "查询登录账号失败 %v", err)
		}
		return nil, errors.New("账号或密码错误")
	}

	if sensitive.IPasswordImpl.Compare(adminUser.Password, password) {
		// 登录成功，释放锁
		_, _ = cli.RedisClient.Del(ctx, accountLockKey).Result()
		loginLog := &model.AdminUserLoginLog{
			UserID: adminUser.ID,
			IP:     ip,
		}
		// 记录登录日志ip
		_ = dao.AdminUserLoginLog.Create(ctx, loginLog)

		return &AdminUser{
			Id: adminUser.ID,
		}, nil
	}
	// IP 失败计数与账号计数分别过期，避免首次触发后永久阻止同一来源登录。
	if count, err := cli.RedisClient.Incr(ctx, ipLockKey).Result(); err == nil && count == 1 {
		_, _ = cli.RedisClient.Expire(ctx, ipLockKey, time.Hour).Result()
	}

	// 密码错误
	if accountErrCount >= 5 {
		return nil, errors.Errorf("密码错误，请30分钟后再试")
	} else {
		return nil, errors.Errorf("密码错误,还可以输入%d次", 5-accountErrCount)
	}
}

// CtxUserId 读取已验证的账号编号，仅在身份校验成功后调用。
func CtxUserId(ctx context.Context) int64 {
	v := ctx.Value(actorKey{}).(*model.AdminUser)
	return v.ID
}

// CtxIsAdmin 读取本次查库确认的管理员标记，仅在授权检查后调用。
func CtxIsAdmin(ctx context.Context) bool {
	v := ctx.Value(actorKey{}).(*model.AdminUser)
	return v.IsAdmin == 1
}
