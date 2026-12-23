package handler

import (
	"connectrpc.com/connect"
	"context"
	"crypto/rand"
	pb "ddstarter/proto/gen/go/member/v1"
	"ddstarter/api_go/internal/dao"
	"testing"
)

// memberRequest 各设备只提交自己的独立登录态。
func memberRequest[T any](v *T, token string) *connect.Request[T] {
	q := connect.NewRequest(v)
	q.Header().Set("Authorization", "Bearer "+token)
	return q
}

// checkMembers 在隔离数据库验证不同端、不同账号、外部身份及停用边界。
func checkMembers(t *testing.T, exec func(string, ...any)) {
	t.Setenv("DDSTARTER_WECHAT_APP_ID", "test-app")
	ctx := t.Context()
	m := members{exchange: func(ctx context.Context, code string) (string, error) {
		return dao.Fingerprint([]byte("同一已验证的外部身份")), nil
	}}
	account, pw := "first_account", rand.Text()
	register := func(name string) string {
		res, e := m.Register(ctx, connect.NewRequest(&pb.RegisterRequest{Account: name, Password: pw}))
		if e != nil {
			t.Fatal(e)
		}
		return res.Msg.Token
	}
	a, b := register(account), register("other_account")
	if _, e := m.WechatLogin(ctx, connect.NewRequest(&pb.WechatLoginRequest{Code: rand.Text()})); connect.CodeOf(e) != connect.CodeFailedPrecondition {
		t.Fatal("未绑定身份登录")
	}
	if _, e := m.BindWechat(ctx, memberRequest(&pb.BindWechatRequest{Code: rand.Text()}, a)); e != nil {
		t.Fatal(e)
	}
	if _, e := m.BindWechat(ctx, memberRequest(&pb.BindWechatRequest{Code: rand.Text()}, b)); connect.CodeOf(e) != connect.CodeAlreadyExists {
		t.Fatal("身份被其他账号覆盖", e)
	}
	wx, e := m.WechatLogin(ctx, connect.NewRequest(&pb.WechatLoginRequest{Code: rand.Text()}))
	if e != nil {
		t.Fatal(e)
	}
	app, e := m.Login(ctx, connect.NewRequest(&pb.LoginRequest{Account: account, Password: pw}))
	if e != nil || app.Msg.Token == a || app.Msg.Profile.Id != wx.Msg.Profile.Id {
		t.Fatal("设备授权未隔离", e)
	}
	if _, e = m.UpdateProfile(ctx, memberRequest(&pb.UpdateProfileRequest{Name: "新名称"}, wx.Msg.Token)); e != nil {
		t.Fatal(e)
	}
	get := func(token string) (*connect.Response[pb.GetProfileResponse], error) {
		return m.GetProfile(ctx, memberRequest(&pb.GetProfileRequest{}, token))
	}
	if p, e := get(a); e != nil || p.Msg.Profile.Name != "新名称" {
		t.Fatal("资料未共享", e)
	}
	if _, e = get(rand.Text()); connect.CodeOf(e) != connect.CodeUnauthenticated {
		t.Fatal("接受非会员凭据")
	}
	f := &pb.UploadFileRequest{RequestId: rand.Text(), Name: "示例.txt", Content: []byte("合成数据")}
	res, e := m.UploadFile(ctx, memberRequest(f, a))
	if e != nil {
		t.Fatal(e)
	}
	retry, e := m.UploadFile(ctx, memberRequest(f, app.Msg.Token))
	if e != nil || retry.Msg.File.Id != res.Msg.File.Id {
		t.Fatal("上传重复", e)
	}
	f.Content = []byte("不同数据")
	if _, e = m.UploadFile(ctx, memberRequest(f, a)); connect.CodeOf(e) != connect.CodeAlreadyExists {
		t.Fatal("相同请求编号被重用")
	}
	list, e := m.ListFiles(ctx, memberRequest(&pb.ListFilesRequest{}, wx.Msg.Token))
	if e != nil || len(list.Msg.Files) != 1 {
		t.Fatal("文件未按会员共享", e)
	}
	download := &pb.DownloadFileRequest{Id: res.Msg.File.Id}
	if _, e = m.DownloadFile(ctx, memberRequest(download, b)); connect.CodeOf(e) != connect.CodeNotFound {
		t.Fatal("越权下载")
	}
	if _, e = m.DownloadFile(ctx, memberRequest(download, wx.Msg.Token)); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Logout(ctx, memberRequest(&pb.LogoutRequest{}, a)); e != nil {
		t.Fatal(e)
	}
	if _, e = get(a); e == nil {
		t.Fatal("退出后仍有效")
	}
	if _, e = get(wx.Msg.Token); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Logout(ctx, memberRequest(&pb.LogoutRequest{AllDevices: true}, wx.Msg.Token)); e != nil {
		t.Fatal(e)
	}
	if _, e = get(app.Msg.Token); e == nil {
		t.Fatal("全端退出失效")
	}
	exec("UPDATE member_account SET status=0 WHERE account='other_account'")
	if _, e = get(b); e == nil {
		t.Fatal("停用未生效")
	}
}
