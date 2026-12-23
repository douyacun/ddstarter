package command

import (
	"connectrpc.com/connect"
	"crypto/rand"
	common "ddstarter/proto/gen/go/common/v1"
	pb "ddstarter/proto/gen/go/system/v1"
	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
	"net/http"
	"testing"
)

// checkOperations 用真实登录令牌经 Connect 验证读写权限、版本、会话撤销和审计关联。
func checkOperations(t *testing.T, client *http.Client, url, admin, ordinary, password string) {
	t.Helper()
	ctx := t.Context()
	op := rpc.NewOperationsServiceClient(client, url, connect.WithProtoJSON())
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	expect := func(err error, code connect.Code) {
		t.Helper()
		if connect.CodeOf(err) != code {
			t.Fatalf("期望 %v，实际 %v", code, err)
		}
	}
	users := rpc.NewUserServiceClient(client, url)
	_, e := users.UpdateUser(ctx, signed(&pb.UpdateUserRequest{Id: 1, Status: 0}, admin))
	expect(e, connect.CodePermissionDenied)
	_, e = users.DeleteUser(ctx, signed(&pb.DeleteUserRequest{Id: 1}, admin))
	expect(e, connect.CodePermissionDenied)
	_, e = op.ListMembers(ctx, signed(&pb.ListMembersRequest{}, ordinary))
	expect(e, connect.CodePermissionDenied)
	_, e = op.SaveSetting(ctx, signed(&pb.SaveSettingRequest{}, ordinary))
	expect(e, connect.CodePermissionDenied)
	visible, e := users.ListUsers(ctx, signed(&pb.ListUsersRequest{Page: &pb.Page{Number: 1, Size: 1}}, admin))
	must(e)
	if len(visible.Msg.Items) != 1 || visible.Msg.Total < 2 {
		t.Fatal("统一分页未生效")
	}
	summary, e := op.Overview(ctx, signed(&pb.OverviewRequest{}, admin))
	must(e)
	if summary.Msg.Users < 2 || summary.Msg.Operations < 1 || summary.Msg.Sessions < 2 {
		t.Fatal("工作台未读取实际数据", summary.Msg)
	}
	logins, e := op.ListLogins(ctx, signed(&pb.ListLoginsRequest{Keyword: "admin", Page: &pb.Page{Size: 1}}, admin))
	must(e)
	if len(logins.Msg.Items) != 1 {
		t.Fatal("登录记录缺失")
	}
	settings, e := op.ListSettings(ctx, signed(&pb.ListSettingsRequest{Keyword: "title"}, admin))
	must(e)
	if len(settings.Msg.Items) != 1 {
		t.Fatal("工作台配置缺失")
	}
	item := settings.Msg.Items[0]
	item.Content = "工作台" + rand.Text()
	rid := rand.Text()
	edit := signed(&pb.SaveSettingRequest{Item: item, BaseParam: &common.BaseParam{RequestId: rid}}, admin)
	res, e := op.SaveSetting(ctx, edit)
	must(e)
	if res.Msg.GetBaseResp().GetRequestId() != rid {
		t.Fatal("未返回请求编号")
	}
	_, e = op.SaveSetting(ctx, edit)
	expect(e, connect.CodeAborted)
	summary, e = op.Overview(ctx, signed(&pb.OverviewRequest{}, admin))
	must(e)
	if summary.Msg.Title != item.Content {
		t.Fatal("配置修改未生效")
	}
	audit, e := op.ListAudits(ctx, signed(&pb.ListAuditsRequest{Keyword: rid}, admin))
	must(e)
	if len(audit.Msg.Items) != 2 || audit.Msg.Items[0].Trace == "" || audit.Msg.Items[0].Result != "aborted" {
		t.Fatal("成功及过期更新审计不完整", audit.Msg)
	}
	_, e = op.SaveDictionary(ctx, signed(&pb.SaveDictionaryRequest{Item: item}, admin))
	expect(e, connect.CodeInvalidArgument)
	key := "entry" + rand.Text()
	entry := &pb.OptionItem{Category: "test", Code: key, Label: "选项", Content: "1", Enabled: true}
	_, e = op.SaveDictionary(ctx, signed(&pb.SaveDictionaryRequest{Item: entry}, admin))
	must(e)
	dict, e := op.ListDictionary(ctx, signed(&pb.ListDictionaryRequest{Keyword: key}, admin))
	must(e)
	if len(dict.Msg.Items) != 1 {
		t.Fatal("字典写入失败")
	}
	_, e = op.SaveDictionary(ctx, signed(&pb.SaveDictionaryRequest{Item: dict.Msg.Items[0], Remove: true}, admin))
	must(e)
	member := &pb.ManagedMember{Account: "demo" + rand.Text()[:8], Name: key, Enabled: true}
	_, e = op.SaveMember(ctx, signed(&pb.SaveMemberRequest{Item: member, Password: password}, admin))
	must(e)
	find := func() *pb.ListMembersResponse {
		r, e := op.ListMembers(ctx, signed(&pb.ListMembersRequest{Keyword: key}, admin))
		must(e)
		return r.Msg
	}
	rows := find()
	if len(rows.Items) != 1 {
		t.Fatal("会员新增失败")
	}
	member = rows.Items[0]
	member.Enabled = false
	_, e = op.SaveMember(ctx, signed(&pb.SaveMemberRequest{Item: member}, admin))
	must(e)
	_, e = op.DeleteMember(ctx, signed(&pb.DeleteMemberRequest{Id: member.Id, Version: member.Version}, admin))
	expect(e, connect.CodeAborted)
	member = find().Items[0]
	if member.Enabled {
		t.Fatal("会员停用未生效")
	}
	_, e = op.DeleteMember(ctx, signed(&pb.DeleteMemberRequest{Id: member.Id, Version: member.Version}, admin))
	must(e)
	if find().Total != 0 {
		t.Fatal("注销会员仍在列表")
	}
	sessions, e := op.ListSessions(ctx, signed(&pb.ListSessionsRequest{}, admin))
	must(e)
	for _, s := range sessions.Msg.Items {
		if s.Current {
			_, e = op.RevokeSession(ctx, signed(&pb.RevokeSessionRequest{Id: s.Id}, admin))
			expect(e, connect.CodePermissionDenied)
		}
		if s.Username != "admin" {
			_, e = op.RevokeSession(ctx, signed(&pb.RevokeSessionRequest{Id: s.Id}, admin))
			must(e)
			_, e = op.Overview(ctx, signed(&pb.OverviewRequest{}, ordinary))
			expect(e, connect.CodeUnauthenticated)
			return
		}
	}
	t.Fatal("未找到普通账号会话")
}
