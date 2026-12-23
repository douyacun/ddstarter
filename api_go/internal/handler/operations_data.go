package handler

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/system/v1"
	"ddstarter/api_go/internal/cli"
	"ddstarter/api_go/internal/dao"
	"ddstarter/api_go/internal/i18n"
	"ddstarter/api_go/internal/middleware"
	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// managedAccounts 与账号管理共享数据范围，禁止通过会话页操作上级管理员。
func managedAccounts(ctx context.Context) *gorm.DB {
	return dao.ManagedAccounts(ctx, middleware.CtxUserId(ctx), middleware.CtxIsAdmin(ctx))
}

// Overview 未授权的指标不查询，前端按相同权限隐藏。
func (systemActions) Overview(ctx context.Context, _ *pb.OverviewRequest) (*pb.OverviewResponse, error) {
	db := cli.Session(ctx)
	out := &pb.OverviewResponse{}
	var options []model.AdminOption
	if db.Where("category='system' AND enabled=1").Find(&options).Error != nil {
		return nil, internalError()
	}
	for _, o := range options {
		switch o.Code {
		case "title":
			out.Title = o.Content
		case "notice":
			out.Notice = o.Content
		}
	}
	grants, e := middleware.EffectivePermissions(ctx)
	if e != nil {
		return nil, e
	}
	for _, code := range grants {
		var err error
		switch code {
		case "system.user.list":
			err = db.Table("admin_user").Where("id IN (?)", managedAccounts(ctx)).Count(&out.Users).Error
		case "system.members.list":
			err = db.Table("member_account").Where("status>=0").Count(&out.Members).Error
		case "system.sessions.list":
			err = sessionQuery(ctx).Count(&out.Sessions).Error
		case "system.audits.list":
			err = auditQuery(ctx).Where("t.created_at>=CURRENT_DATE()").Count(&out.Operations).Error
		}
		if err != nil {
			return nil, internalError()
		}
	}
	return out, nil
}

const displayTime = "DATE_FORMAT(t.created_at,'%Y-%m-%d %H:%i:%s') AS time"

func (systemActions) ListLogins(ctx context.Context, q *pb.ListLoginsRequest) (*pb.ListLoginsResponse, error) {
	db := cli.Session(ctx).Table("admin_user_login_log t").Joins("JOIN admin_user u ON u.id=t.user_id")
	if !middleware.CtxIsAdmin(ctx) {
		db = db.Where("t.user_id IN (?) OR t.user_id=?", managedAccounts(ctx), middleware.CtxUserId(ctx))
	}
	out := new(pb.ListLoginsResponse)
	total, e := dao.ReadPage(db, q.Page, q.Keyword, "t.id,u.username,t.ip,"+displayTime, "u.username,t.ip", &out.Items)
	if e != nil {
		return nil, internalError()
	}
	out.Total = total
	return out, nil
}

// auditQuery 管理员可查全部流水，普通操作者只能查自己及可管理账号。
func auditQuery(ctx context.Context) *gorm.DB {
	db := cli.Session(ctx).Table("admin_audit t").Joins("LEFT JOIN admin_user u ON u.id=t.actor")
	if !middleware.CtxIsAdmin(ctx) {
		db = db.Where("t.actor IN (?) OR t.actor=?", managedAccounts(ctx), middleware.CtxUserId(ctx))
	}
	return db
}

func (systemActions) ListAudits(ctx context.Context, q *pb.ListAuditsRequest) (*pb.ListAuditsResponse, error) {
	out := new(pb.ListAuditsResponse)
	total, e := dao.ReadPage(auditQuery(ctx), q.Page, q.Keyword, "t.id,u.username,t.operation,t.target,t.result,t.trace,t.request_id,t.ip,"+displayTime, "u.username,t.operation,t.trace,t.request_id,t.result,t.ip", &out.Items)
	if e != nil {
		return nil, internalError()
	}
	out.Total = total
	return out, nil
}

// sessionQuery 统计与列表共用未过期、账号启用及可管理范围条件。
func sessionQuery(ctx context.Context) *gorm.DB {
	return cli.Session(ctx).Table("admin_session t").Joins("JOIN admin_user u ON u.id=t.user_id AND u.status=1").Where("t.expires_at>UNIX_TIMESTAMP() AND t.user_id IN (?)", managedAccounts(ctx))
}

func (systemActions) ListSessions(ctx context.Context, q *pb.ListSessionsRequest) (*pb.ListSessionsResponse, error) {
	out := new(pb.ListSessionsResponse)
	var current int64
	if cli.Session(ctx).Raw("SELECT id FROM admin_session WHERE digest=?", middleware.SessionDigest(ctx)).Scan(&current).Error != nil {
		return nil, internalError()
	}
	total, e := dao.ReadPage(sessionQuery(ctx), q.Page, q.Keyword, "t.id,u.username,t.ip,t.expires_at,"+displayTime, "u.username,t.ip", &out.Items)
	if e != nil {
		return nil, internalError()
	}
	out.Total = total
	for _, item := range out.Items {
		item.Current = item.Id == current
	}
	return out, nil
}

// RevokeSession 目标须在可管理范围，当前设备走退出流程。
func (systemActions) RevokeSession(ctx context.Context, q *pb.RevokeSessionRequest) (*pb.RevokeSessionResponse, error) {
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return nil, e
	}
	defer middleware.RollbackWrite(ctx, tx)
	result := tx.Exec("DELETE FROM admin_session WHERE id=? AND digest<>? AND user_id IN (?)", q.Id, middleware.SessionDigest(ctx), managedAccounts(ctx))
	if result.Error != nil {
		return nil, internalError()
	}
	if result.RowsAffected != 1 {
		return nil, forbidden()
	}
	if middleware.CommitWrite(ctx, tx) != nil {
		return nil, internalError()
	}
	return &pb.RevokeSessionResponse{}, nil
}

func (systemActions) ListMembers(ctx context.Context, q *pb.ListMembersRequest) (*pb.ListMembersResponse, error) {
	out := new(pb.ListMembersResponse)
	total, e := dao.ReadPage(cli.Session(ctx).Table("member_account t").Where("t.status>=0"), q.Page, q.Keyword, "t.id,t.account,t.name,t.status AS enabled,t.assistant,EXISTS(SELECT 1 FROM member_identity i WHERE i.member_id=t.id) AS wechat,"+displayTime, "t.account,t.name", &out.Items)
	if e != nil {
		return nil, internalError()
	}
	out.Total = total
	for _, item := range out.Items {
		item.Version = memberVersion(item)
	}
	return out, nil
}

// memberVersion 只比较可编辑字段，客户端不能通过省略字段绕过旧版本检查。
func memberVersion(item *pb.ManagedMember) string {
	b, _ := proto.Marshal(&pb.ManagedMember{Id: item.Id, Name: item.Name, Account: item.Account, Enabled: item.Enabled, Assistant: item.Assistant})
	return dao.Fingerprint(b)
}

func (systemActions) SaveMember(ctx context.Context, q *pb.SaveMemberRequest) (*pb.SaveMemberResponse, error) {
	if q.Item == nil || q.Item.Id < 0 || strings.TrimSpace(q.Item.Name) == "" || utf8.RuneCountInString(q.Item.Name) > 48 {
		return nil, bad()
	}
	return &pb.SaveMemberResponse{}, writeMember(ctx, q.Item, q.Password, false)
}

func (systemActions) DeleteMember(ctx context.Context, q *pb.DeleteMemberRequest) (*pb.DeleteMemberResponse, error) {
	if q.Id <= 0 {
		return nil, bad()
	}
	return &pb.DeleteMemberResponse{}, writeMember(ctx, &pb.ManagedMember{Id: q.Id, Version: q.Version}, "", true)
}

func stale() error {
	return connect.NewError(connect.CodeAborted, i18n.RecordChanged)
}

// writeMember 账号不可重命名。注销保留原账号及历史资料，禁止凭旧设备继续访问。
func writeMember(ctx context.Context, m *pb.ManagedMember, password string, remove bool) error {
	values := map[string]any{"name": m.Name, "assistant": m.Assistant, "status": m.Enabled}
	if password != "" || m.Id == 0 {
		plain, e := sensitive.DecryptPassword(password)
		if e != nil || len(plain) < 8 || len(plain) > 72 || strings.TrimSpace(plain) == "" {
			return inputError(i18n.PasswordLength)
		}
		hash, e := sensitive.IPasswordImpl.Encrypt(plain)
		if e != nil {
			return internalError()
		}
		values["password_hash"] = hash
	}
	ctx, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return e
	}
	defer middleware.RollbackWrite(ctx, tx)
	if m.Id == 0 {
		account := strings.ToLower(strings.TrimSpace(m.Account))
		if !accountKey.MatchString(account) {
			return inputError(i18n.UsernameFormat)
		}
		values["account"] = account
		e = tx.Table("member_account").Create(values).Error
		if duplicateKey(e) {
			return usernameExists.rpc()
		}
	} else {
		var a model.MemberAccount
		if tx.Raw("SELECT id,account,name,status,assistant FROM member_account WHERE id=? AND status>=0 FOR UPDATE", m.Id).Scan(&a).Error != nil {
			return internalError()
		}
		if a.ID != 0 && !remove && a.Account != m.Account {
			return bad()
		}
		if a.ID == 0 || m.Version != memberVersion(&pb.ManagedMember{Id: a.ID, Account: a.Account, Name: a.Name, Enabled: a.Status == 1, Assistant: a.Assistant == 1}) {
			return stale()
		}
		if remove {
			values = map[string]any{"status": -1, "assistant": 0}
		}
		e = tx.Table("member_account").Where("id=?", m.Id).Updates(values).Error
		if e == nil && (remove || !m.Enabled || password != "") {
			e = tx.Exec("DELETE FROM member_session WHERE member_id=?", m.Id).Error
		}
	}
	if e != nil || middleware.CommitWrite(ctx, tx) != nil {
		return internalError()
	}
	return nil
}

// optionsPage 由方法决定查询分区，忽略客户端对其他分区的选择。
func optionsPage(ctx context.Context, system bool, p *pb.Page, key string) ([]*pb.OptionItem, int64, error) {
	db := cli.Session(ctx).Table("admin_option t").Where("(t.category='system')=?", system)
	var items []*pb.OptionItem
	total, e := dao.ReadPage(db, p, key, "t.id,t.category,t.code,t.label,t.content,t.enabled,t.revision", "t.category,t.code,t.label,t.content", &items)
	if e != nil {
		return nil, 0, internalError()
	}
	return items, total, nil
}
func (systemActions) ListSettings(ctx context.Context, q *pb.ListSettingsRequest) (*pb.ListSettingsResponse, error) {
	items, total, e := optionsPage(ctx, true, q.Page, q.Keyword)
	return &pb.ListSettingsResponse{Items: items, Total: total}, e
}
func (systemActions) ListDictionary(ctx context.Context, q *pb.ListDictionaryRequest) (*pb.ListDictionaryResponse, error) {
	items, total, e := optionsPage(ctx, false, q.Page, q.Keyword)
	return &pb.ListDictionaryResponse{Items: items, Total: total}, e
}
func (systemActions) SaveSetting(ctx context.Context, q *pb.SaveSettingRequest) (*pb.SaveSettingResponse, error) {
	return &pb.SaveSettingResponse{}, writeOption(ctx, q.Item, true, q.Remove)
}
func (systemActions) SaveDictionary(ctx context.Context, q *pb.SaveDictionaryRequest) (*pb.SaveDictionaryResponse, error) {
	return &pb.SaveDictionaryResponse{}, writeOption(ctx, q.Item, false, q.Remove)
}

var optionKey = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_.-]*$")

// writeOption 分区写入，禁止用字典权限改系统设置。系统配置仅开放工作台标题和公告。
func writeOption(ctx context.Context, m *pb.OptionItem, system, remove bool) error {
	if m == nil || m.Id < 0 || system != (m.Category == "system") || len(m.Category) > 48 || len(m.Code) > 64 || !optionKey.MatchString(m.Category) || !optionKey.MatchString(m.Code) || strings.TrimSpace(m.Label) == "" || utf8.RuneCountInString(m.Label) > 128 || utf8.RuneCountInString(m.Content) > 1024 {
		return bad()
	}
	if system && (remove || m.Id == 0 || m.Code != "title" && m.Code != "notice") {
		return bad()
	}
	_, tx, e := middleware.BeginWrite(ctx)
	if e != nil {
		return e
	}
	defer middleware.RollbackWrite(ctx, tx)
	values := map[string]any{"label": m.Label, "content": m.Content, "enabled": m.Enabled}
	if m.Id == 0 {
		if remove {
			return bad()
		}
		values["category"] = m.Category
		values["code"] = m.Code
		e = tx.Table("admin_option").Create(values).Error
		if duplicateKey(e) {
			return connect.NewError(connect.CodeAlreadyExists, i18n.DuplicateGroupCode)
		}
	} else {
		db := tx.Table("admin_option").Where("id=? AND revision=? AND category=? AND code=?", m.Id, m.Revision, m.Category, m.Code)
		var result *gorm.DB
		if remove {
			result = db.Delete(&model.AdminOption{})
		} else {
			values["revision"] = gorm.Expr("revision+1")
			result = db.Updates(values)
		}
		e = result.Error
		if e == nil && result.RowsAffected != 1 {
			return stale()
		}
	}
	if e != nil || middleware.CommitWrite(ctx, tx) != nil {
		return internalError()
	}
	return nil
}
