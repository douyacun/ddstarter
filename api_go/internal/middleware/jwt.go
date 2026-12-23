package middleware

import (
	"context"
	"crypto/rand"
	"strconv"
	"strings"
	"time"

	"ddstarter/api_go/config"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"
	"github.com/dchest/captcha"
	"github.com/golang-jwt/jwt/v4"
	"gorm.io/gorm"
)

type actorKey struct{}

// sessionClaims 保留已签发令牌的账号字段，按整数解析避免大编号丢失精度。
type sessionClaims struct {
	UserID int64 `json:"admin_user_id"`
	jwt.RegisteredClaims
}

// AdminUser 携带令牌签发所需的账号编号，管理员身份须另行查库。
type AdminUser struct {
	Id           int64
	passwordHash string
}

// Authenticate 校验验证码、口令、账号状态和失败次数。
func Authenticate(ctx context.Context, loginVals *pb.LoginRequest, ip string) (*AdminUser, error) {
	// 所有环境共用真实验证码校验，避免模板保留固定通行码。
	if !captcha.VerifyString(loginVals.CaptchaId, loginVals.CaptchaCode) {
		return nil, i18n.InvalidCaptcha
	}

	username := strings.TrimSpace(loginVals.Username)
	password, err := sensitive.DecryptPassword(loginVals.Password)
	if err != nil {
		return nil, i18n.InvalidCredentials
	}
	accountLockKey := config.App.Redis.Key("login:account:" + strings.ToLower(username))
	ipLockKey := config.App.Redis.Key("login:ip:" + ip)

	// 两个计数器只记录失败，使用 Lua 保证首个失败和过期时间同时生效。
	counts, err := cli.RedisClient.MGet(ctx, accountLockKey, ipLockKey).Result()
	if err != nil {
		return nil, i18n.LoginUnavailable
	}
	for i := range counts {
		if counts[i] == nil {
			continue
		}
		value, _ := counts[i].(string)
		n, e := strconv.ParseInt(value, 10, 64)
		if e != nil {
			return nil, i18n.LoginUnavailable
		}
		if n >= []int64{5, 10}[i] {
			return nil, i18n.LoginRateLimited
		}
	}
	user, err := dao.AdminUser.GetByUserName(ctx, username)
	if err != nil {
		return nil, i18n.LoginUnavailable
	}
	if user == nil || !sensitive.IPasswordImpl.Compare(user.Password, password) {
		const record = "for i,k in ipairs(KEYS) do if redis.call('INCR',k)==1 then redis.call('EXPIRE',k,ARGV[i]) end end return 1"
		if err = cli.RedisClient.Eval(ctx, record, []string{accountLockKey, ipLockKey}, 1800, 3600).Err(); err != nil {
			return nil, i18n.LoginUnavailable
		}
		return nil, i18n.InvalidCredentials
	}
	cli.RedisClient.Del(ctx, accountLockKey)
	return &AdminUser{Id: user.ID, passwordHash: user.Password}, nil
}

// IssueSession 在账号锁内复核登录快照，防止重置口令与签发并发时产生未撤销的旧会话。
func IssueSession(ctx context.Context, actor *AdminUser, ip string) (string, time.Time, error) {
	expiry := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	claims := sessionClaims{UserID: actor.Id, RegisteredClaims: jwt.RegisteredClaims{ID: rand.Text(), ExpiresAt: jwt.NewNumericDate(expiry)}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.App.Middleware.Jwt.Key))
	if err != nil {
		return "", expiry, err
	}
	err = cli.Session(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.AdminUser
		if e := tx.Raw("SELECT id,password FROM admin_user WHERE id=? AND status=1 FOR UPDATE", actor.Id).Scan(&u).Error; e != nil {
			return e
		}
		if u.ID == 0 || u.Password != actor.passwordHash {
			return i18n.LoginChanged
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
