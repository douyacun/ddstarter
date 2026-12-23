package dao

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/member/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/model"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// MemberDB 关闭参数日志，避免写入密码摘要、设备凭据和文件内容。
func MemberDB(ctx context.Context) *gorm.DB {
	return cli.Session(ctx).Session(&gorm.Session{Logger: logger.Discard})
}

// Fingerprint 只保存随机凭据与外部身份的单向摘要。
func Fingerprint(b []byte) string { return fmtHash(sha256.Sum256(b)) }

// fmtHash 输出可精确比较的十六进制字符串。
func fmtHash(sum [32]byte) string { return hex.EncodeToString(sum[:]) }

// MemberError 仅返回稳定的业务说明，禁止暴露底层数据库异常。
func MemberError(e error) error {
	if e == nil {
		return nil
	}
	var ce *connect.Error
	if errors.As(e, &ce) {
		return ce
	}
	var me *mysql.MySQLError
	if errors.As(e, &me) && me.Number == 1062 {
		return connect.NewError(connect.CodeAlreadyExists, i18n.MemberConflict)
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return connect.NewError(connect.CodeUnauthenticated, i18n.MemberUnauthorized)
	}
	return connect.NewError(connect.CodeUnavailable, i18n.MemberUnavailable)
}

// MemberActor 锁定当前会话与启用账号，所有写入在同一事务中重新检查。后台 JWT 不参与会员认证。
func MemberActor(db *gorm.DB, h http.Header, lock bool) (*model.MemberAccount, string, error) {
	token, ok := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, "m_") || len(token) != 54 {
		return nil, "", MemberError(gorm.ErrRecordNotFound)
	}
	hash := Fingerprint([]byte(token))
	q := db.Table("member_account a").Select("a.id,a.name,a.assistant").Joins("JOIN member_session s ON s.member_id=a.id").Where("s.digest=? AND s.expires_at>? AND a.status=1", hash, time.Now().Unix())
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var a model.MemberAccount
	e := q.Take(&a).Error
	return &a, hash, MemberError(e)
}

// MemberProfile 仅向本人公开本应用的绑定状态，不返回外部身份。
func MemberProfile(db *gorm.DB, a *model.MemberAccount) (*pb.Profile, error) {
	var n int64
	if e := db.Model(&model.MemberIdentity{}).Where("member_id=? AND app_id=? AND provider='weixin'", a.ID, os.Getenv("DDSTARTER_WECHAT_APP_ID")).Count(&n).Error; e != nil {
		return nil, e
	}
	return &pb.Profile{Id: a.ID, Name: a.Name, WechatBound: n > 0, Assistant: a.Assistant == 1 && os.Getenv("DDSTARTER_MEMBER_AI") == "1" && os.Getenv("DDSTARTER_AGENT_URL") != "" && len(os.Getenv("DDSTARTER_AGENT_KEY")) >= 32 && os.Getenv("DDSTARTER_AGENT_PROJECT") != ""}, nil
}

// IssueMember 重新核验账号状态，产生独立的七天设备会话。原令牌只随登录响应返回一次。
func IssueMember(db *gorm.DB, id int64) (string, int64, *pb.Profile, error) {
	var a model.MemberAccount
	if e := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND status=1", id).Take(&a).Error; e != nil {
		return "", 0, nil, e
	}
	p, e := MemberProfile(db, &a)
	if e != nil {
		return "", 0, nil, e
	}
	token := "m_" + rand.Text() + rand.Text()
	expires := time.Now().Add(7 * 24 * time.Hour).Unix()
	e = db.Create(&model.MemberSession{Digest: Fingerprint([]byte(token)), MemberID: id, ExpiresAt: expires}).Error
	return token, expires, p, e
}

// MemberFiles 仅查询归属范围内的元数据。列表不会加载全量文件内容。
func MemberFiles(db *gorm.DB, id int64) *gorm.DB {
	return db.Model(&model.MemberFile{}).Select("ordinal,id,name,sha256,created_at,OCTET_LENGTH(content) AS size").Where("member_id=?", id)
}
