package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "ddstarter/api_go/gen/member/v1"
	rpc "ddstarter/api_go/gen/member/v1/memberv1connect"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"
	"gorm.io/gorm"
)

// members 通过独立契约提供会员服务。微信只允许使用服务端验证后的应用内身份。
type members struct {
	exchange func(context.Context, string) (string, error)
}

var accountKey = regexp.MustCompile("^[a-z0-9_]{4,32}$")
var uploadKey = regexp.MustCompile("^[a-zA-Z0-9_-]{8,80}$")

// RegisterMembers 显式启用时注册，不改变既有系统服务的授权表。
func RegisterMembers(mux *http.ServeMux) {
	if os.Getenv("DDSTARTER_MEMBER_ENABLED") != "1" {
		return
	}
	path, h := rpc.NewMemberServiceHandler(members{exchange: wechatSubject}, connect.WithInterceptors(connect.UnaryInterceptorFunc(BaseResult)), connect.WithReadMaxBytes(2<<20))
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		h.ServeHTTP(w, r)
	}))
}

// inputError 将输入错误与未认证、权限拒绝区分。
func inputError(msg string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}

// memberCall 统一读取当前主体。写操作在核对身份后才进入业务逻辑，停用和退出与写入串行。
func memberCall[Q, R any](ctx context.Context, q *connect.Request[Q], write bool, fn func(*gorm.DB, *model.MemberAccount, string) (*R, error)) (*connect.Response[R], error) {
	var out *R
	run := func(db *gorm.DB) error {
		a, hash, e := dao.MemberActor(db, q.Header(), write)
		if e != nil {
			return e
		}
		out, e = fn(db, a, hash)
		return e
	}
	db := dao.MemberDB(ctx)
	var e error
	if write {
		e = db.Transaction(run)
	} else {
		e = run(db)
	}
	if e != nil {
		return nil, dao.MemberError(e)
	}
	return connect.NewResponse(out), nil
}

// Register 注册和登录态创建同事务提交，唯一索引处理并发注册。
func (m members) Register(ctx context.Context, q *connect.Request[pb.RegisterRequest]) (*connect.Response[pb.RegisterResponse], error) {
	account := strings.ToLower(strings.TrimSpace(q.Msg.Account))
	pw := q.Msg.Password
	if !accountKey.MatchString(account) || len(pw) < 8 || len(pw) > 72 || strings.TrimSpace(pw) == "" {
		return nil, inputError("账号需 4 至 32 位字母、数字或下划线，密码需 8 至 72 字节")
	}
	hash, e := sensitive.IPasswordImpl.Encrypt(pw)
	if e != nil {
		return nil, dao.MemberError(e)
	}
	out := new(pb.RegisterResponse)
	e = dao.MemberDB(ctx).Transaction(func(tx *gorm.DB) error {
		a := &model.MemberAccount{Account: account, Name: account, PasswordHash: hash, Status: 1}
		if err := tx.Create(a).Error; err != nil {
			return err
		}
		var err error
		out.Token, out.ExpiresAt, out.Profile, err = dao.IssueMember(tx, a.ID)
		return err
	})
	if e != nil {
		return nil, dao.MemberError(e)
	}
	return connect.NewResponse(out), nil
}

// Login 各设备独立登录，密码比较完成后在发放会话时重新检查停用状态。
func (m members) Login(ctx context.Context, q *connect.Request[pb.LoginRequest]) (*connect.Response[pb.LoginResponse], error) {
	db := dao.MemberDB(ctx)
	var a model.MemberAccount
	account := strings.ToLower(strings.TrimSpace(q.Msg.Account))
	if !accountKey.MatchString(account) || len(q.Msg.Password) > 72 {
		return nil, dao.MemberError(gorm.ErrRecordNotFound)
	}
	if e := db.Where("account=? AND status=1", account).Take(&a).Error; e != nil {
		return nil, dao.MemberError(e)
	}
	if !sensitive.IPasswordImpl.Compare(a.PasswordHash, q.Msg.Password) {
		return nil, dao.MemberError(gorm.ErrRecordNotFound)
	}
	out := new(pb.LoginResponse)
	e := db.Transaction(func(tx *gorm.DB) error {
		var err error
		out.Token, out.ExpiresAt, out.Profile, err = dao.IssueMember(tx, a.ID)
		return err
	})
	if e != nil {
		return nil, dao.MemberError(e)
	}
	return connect.NewResponse(out), nil
}

// wechatSubject 只接受微信服务端用临时凭证换取的身份，不记录请求地址和会话密钥。
func wechatSubject(ctx context.Context, code string) (string, error) {
	app, key := os.Getenv("DDSTARTER_WECHAT_APP_ID"), os.Getenv("DDSTARTER_WECHAT_SECRET")
	if app == "" || key == "" {
		return "", connect.NewError(connect.CodeFailedPrecondition, errors.New("本项目未启用微信登录"))
	}
	if code == "" || len(code) > 512 {
		return "", inputError("请重新获取微信登录凭证")
	}
	params := url.Values{"appid": {app}, "secret": {key}, "js_code": {code}, "grant_type": {"authorization_code"}}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.weixin.qq.com/sns/jscode2session?"+params.Encode(), nil)
	if e != nil {
		return "", dao.MemberError(e)
	}
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return "", dao.MemberError(e)
	}
	defer res.Body.Close()
	var v struct {
		OpenID  string
		ErrCode int
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&v) != nil || v.ErrCode != 0 || v.OpenID == "" {
		return "", inputError("微信登录验证失败，请重新授权")
	}
	return dao.Fingerprint([]byte(v.OpenID)), nil
}

// BindWechat 先检查当前会话，再向微信换取应用身份，入库时重新加锁鉴权。
func (m members) BindWechat(ctx context.Context, q *connect.Request[pb.BindWechatRequest]) (*connect.Response[pb.BindWechatResponse], error) {
	if _, _, e := dao.MemberActor(dao.MemberDB(ctx), q.Header(), false); e != nil {
		return nil, e
	}
	sub, e := m.exchange(ctx, q.Msg.Code)
	if e != nil {
		return nil, e
	}
	return memberCall(ctx, q, true, func(tx *gorm.DB, a *model.MemberAccount, _ string) (*pb.BindWechatResponse, error) {
		v := model.MemberIdentity{Provider: "weixin", AppID: os.Getenv("DDSTARTER_WECHAT_APP_ID"), SubjectHash: sub, MemberID: a.ID}
		if e := tx.Where(&v).FirstOrCreate(&v).Error; e != nil {
			return nil, e
		}
		p, e := dao.MemberProfile(tx, a)
		return &pb.BindWechatResponse{Profile: p}, e
	})
}

// WechatLogin 未绑定身份不自动建号或合并账号。
func (m members) WechatLogin(ctx context.Context, q *connect.Request[pb.WechatLoginRequest]) (*connect.Response[pb.WechatLoginResponse], error) {
	sub, e := m.exchange(ctx, q.Msg.Code)
	if e != nil {
		return nil, e
	}
	var v model.MemberIdentity
	db := dao.MemberDB(ctx)
	e = db.Where("provider='weixin' AND app_id=? AND subject_hash=?", os.Getenv("DDSTARTER_WECHAT_APP_ID"), sub).Take(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("请先用账号登录并绑定微信"))
	}
	if e != nil {
		return nil, dao.MemberError(e)
	}
	out := new(pb.WechatLoginResponse)
	e = db.Transaction(func(tx *gorm.DB) error {
		var err error
		out.Token, out.ExpiresAt, out.Profile, err = dao.IssueMember(tx, v.MemberID)
		return err
	})
	if e != nil {
		return nil, dao.MemberError(e)
	}
	return connect.NewResponse(out), nil
}

// GetProfile 读取本人资料与有效权益。
func (m members) GetProfile(ctx context.Context, q *connect.Request[pb.GetProfileRequest]) (*connect.Response[pb.GetProfileResponse], error) {
	return memberCall(ctx, q, false, func(db *gorm.DB, a *model.MemberAccount, _ string) (*pb.GetProfileResponse, error) {
		p, e := dao.MemberProfile(db, a)
		return &pb.GetProfileResponse{Profile: p}, e
	})
}

// UpdateProfile 仅允许修改本人名称。
func (m members) UpdateProfile(ctx context.Context, q *connect.Request[pb.UpdateProfileRequest]) (*connect.Response[pb.UpdateProfileResponse], error) {
	return memberCall(ctx, q, true, func(tx *gorm.DB, a *model.MemberAccount, _ string) (*pb.UpdateProfileResponse, error) {
		a.Name = strings.TrimSpace(q.Msg.Name)
		if a.Name == "" || utf8.RuneCountInString(a.Name) > 48 {
			return nil, inputError("名称应为 1 至 48 个字符")
		}
		if e := tx.Model(a).UpdateColumn("name", a.Name).Error; e != nil {
			return nil, e
		}
		p, e := dao.MemberProfile(tx, a)
		return &pb.UpdateProfileResponse{Profile: p}, e
	})
}

// Logout 默认撤销当前设备，显式全端退出才撤销其他设备。
func (m members) Logout(ctx context.Context, q *connect.Request[pb.LogoutRequest]) (*connect.Response[pb.LogoutResponse], error) {
	return memberCall(ctx, q, true, func(tx *gorm.DB, a *model.MemberAccount, hash string) (*pb.LogoutResponse, error) {
		s := tx.Where("member_id=?", a.ID)
		if !q.Msg.AllDevices {
			s = s.Where("digest=?", hash)
		}
		return &pb.LogoutResponse{}, s.Delete(&model.MemberSession{}).Error
	})
}

// ListFiles 使用单调游标翻页，不返回文件正文。
func (m members) ListFiles(ctx context.Context, q *connect.Request[pb.ListFilesRequest]) (*connect.Response[pb.ListFilesResponse], error) {
	return memberCall(ctx, q, false, func(db *gorm.DB, a *model.MemberAccount, _ string) (*pb.ListFilesResponse, error) {
		query := dao.MemberFiles(db, a.ID)
		if q.Msg.Before < 0 {
			return nil, inputError("文件游标无效")
		}
		if q.Msg.Before > 0 {
			query = query.Where("ordinal<?", q.Msg.Before)
		}
		rows, e := query.Order("ordinal DESC").Limit(21).Rows()
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		out := new(pb.ListFilesResponse)
		var pos int64
		for rows.Next() {
			if len(out.Files) == 20 {
				out.Next = pos
				break
			}
			f := new(pb.FileInfo)
			if e = rows.Scan(&pos, &f.Id, &f.Name, &f.Sha256, &f.CreatedAt, &f.Size); e != nil {
				return nil, e
			}
			out.Files = append(out.Files, f)
		}
		return out, rows.Err()
	})
}

// fileInfo 转换单个不可变文本文件。
func fileInfo(f *model.MemberFile) *pb.FileInfo {
	return &pb.FileInfo{Id: f.ID, Name: f.Name, Size: int64(len(f.Content)), Sha256: f.Sha256, CreatedAt: f.CreatedAt}
}

// UploadFile 约束文本和请求键，网络重试只返回同一份内容。
func (m members) UploadFile(ctx context.Context, q *connect.Request[pb.UploadFileRequest]) (*connect.Response[pb.UploadFileResponse], error) {
	return memberCall(ctx, q, true, func(tx *gorm.DB, a *model.MemberAccount, _ string) (*pb.UploadFileResponse, error) {
		v := q.Msg
		ext := strings.ToLower(filepath.Ext(v.Name))
		if !uploadKey.MatchString(v.RequestId) || len(v.Name) > 128 || strings.ContainsAny(v.Name, "/\\\r\n\x00") || (ext != ".txt" && ext != ".md") || len(v.Content) == 0 || len(v.Content) > 1<<20 || !utf8.Valid(v.Content) {
			return nil, inputError("请选择不超过 1 MiB 的 UTF-8 文本或 Markdown 文件")
		}
		hash := dao.Fingerprint(v.Content)
		var f model.MemberFile
		e := tx.Where("member_id=? AND request_id=?", a.ID, v.RequestId).Take(&f).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			f = model.MemberFile{ID: rand.Text(), MemberID: a.ID, RequestID: v.RequestId, Name: v.Name, Content: v.Content, Sha256: hash, CreatedAt: time.Now().UnixMilli()}
			e = tx.Create(&f).Error
		}
		if e != nil {
			return nil, e
		}
		if f.Name != v.Name || hash != f.Sha256 {
			return nil, connect.NewError(connect.CodeAlreadyExists, errors.New("同一上传编号的文件发生变化"))
		}
		return &pb.UploadFileResponse{File: fileInfo(&f)}, nil
	})
}

// DownloadFile 对不存在和不属于本人的文件返回相同结果，读取后复核摘要。
func (m members) DownloadFile(ctx context.Context, q *connect.Request[pb.DownloadFileRequest]) (*connect.Response[pb.DownloadFileResponse], error) {
	return memberCall(ctx, q, false, func(db *gorm.DB, a *model.MemberAccount, _ string) (*pb.DownloadFileResponse, error) {
		var f model.MemberFile
		e := db.Where("member_id=? AND id=?", a.ID, q.Msg.Id).Take(&f).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("文件不可用"))
		}
		if e != nil {
			return nil, e
		}
		if dao.Fingerprint(f.Content) != f.Sha256 {
			return nil, connect.NewError(connect.CodeDataLoss, errors.New("文件校验失败"))
		}
		return &pb.DownloadFileResponse{File: fileInfo(&f), Content: f.Content}, nil
	})
}
