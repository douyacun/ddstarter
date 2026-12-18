package middleware

import (
	"context"
	"crypto/rand"
	"gorm.io/gorm"
	"log"
	"strconv"
	"strings"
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
	Id           int64
	passwordHash string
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
					identityKey: v.Id, "jti": rand.Text(),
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
func Authenticate(ctx context.Context, loginVals *pb.LoginRequest, ip string) (*AdminUser, error) {
	// 所有环境共用真实验证码校验，避免模板保留固定通行码。
	if !captcha.VerifyString(loginVals.CaptchaId, loginVals.CaptchaCode) {
		return nil, errors.New("验证码错误")
	}

	username := strings.TrimSpace(loginVals.Username)
	password, err := sensitive.DecryptPassword(loginVals.Password)
	if err != nil {
		return nil, errors.New("账号或密码错误")
	}
	accountLockKey := config.App.Redis.Key("login:account:" + strings.ToLower(username))
	ipLockKey := config.App.Redis.Key("login:ip:" + ip)

	// 两个计数器只记录失败，使用 Lua 保证首个失败和过期时间同时生效。
	counts, err := cli.RedisClient.MGet(ctx, accountLockKey, ipLockKey).Result()
	if err != nil {
		return nil, errors.New("登录服务暂不可用")
	}
	for i := range counts {
		if counts[i] == nil {
			continue
		}
		value, _ := counts[i].(string)
		n, e := strconv.ParseInt(value, 10, 64)
		if e != nil {
			return nil, errors.New("登录服务暂不可用")
		}
		if n >= []int64{5, 10}[i] {
			return nil, errors.New("失败次数过多，请稍后再试")
		}
	}
	user, err := dao.AdminUser.GetByUserName(ctx, username)
	if err != nil {
		return nil, errors.New("登录服务暂不可用")
	}
	if user == nil || !sensitive.IPasswordImpl.Compare(user.Password, password) {
		const record = "for i,k in ipairs(KEYS) do if redis.call('INCR',k)==1 then redis.call('EXPIRE',k,ARGV[i]) end end return 1"
		if err = cli.RedisClient.Eval(ctx, record, []string{accountLockKey, ipLockKey}, 1800, 3600).Err(); err != nil {
			return nil, errors.New("登录服务暂不可用")
		}
		return nil, errors.New("账号或密码错误")
	}
	cli.RedisClient.Del(ctx, accountLockKey)
	return &AdminUser{Id: user.ID, passwordHash: user.Password}, nil
}

// IssueSession 在账号锁内复核登录快照，防止重置口令与签发并发时产生未撤销的旧会话。
func IssueSession(ctx context.Context, actor *AdminUser, ip string) (string, time.Time, error) {
	token, expiry, err := AuthMiddleware.TokenGenerator(actor)
	if err != nil {
		return "", expiry, err
	}
	err = cli.Session(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.AdminUser
		if e := tx.Raw("SELECT id,password FROM admin_user WHERE id=? AND status=1 FOR UPDATE", actor.Id).Scan(&u).Error; e != nil {
			return e
		}
		if u.ID == 0 || u.Password != actor.passwordHash {
			return errors.New("登录状态已改变")
		}
		if e := tx.Exec("DELETE FROM admin_session WHERE expires_at<=UNIX_TIMESTAMP() LIMIT 100").Error; e != nil {
			return e
		}
		if e := tx.Create(&model.AdminSession{UserID: u.ID, Digest: dao.Fingerprint([]byte(token)), IP: ip, ExpiresAt: expiry.Unix()}).Error; e != nil {
			return e
		}
		return tx.Create(&model.AdminUserLoginLog{UserID: u.ID, IP: ip}).Error
	})
	return token, expiry, err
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
