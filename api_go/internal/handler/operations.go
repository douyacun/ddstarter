package handler

import (
	"connectrpc.com/connect"
	"context"
	pb "ddstarter/proto/gen/go/system/v1"
	rpc "ddstarter/proto/gen/go/system/v1/systemv1connect"
)

// Overview 读取本人可见的工作台。
func (System) Overview(ctx context.Context, q *connect.Request[pb.OverviewRequest]) (*connect.Response[pb.OverviewResponse], error) {
	return invoke(ctx, rpc.OperationsServiceOverviewProcedure, q, actions.Overview)
}

// ListLogins 分页查询登录日志。
func (System) ListLogins(ctx context.Context, q *connect.Request[pb.ListLoginsRequest]) (*connect.Response[pb.ListLoginsResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListLoginsProcedure, q, actions.ListLogins)
}

// ListAudits 分页查询操作审计。
func (System) ListAudits(ctx context.Context, q *connect.Request[pb.ListAuditsRequest]) (*connect.Response[pb.ListAuditsResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListAuditsProcedure, q, actions.ListAudits)
}

// ListSessions 分页查询在线会话。
func (System) ListSessions(ctx context.Context, q *connect.Request[pb.ListSessionsRequest]) (*connect.Response[pb.ListSessionsResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListSessionsProcedure, q, actions.ListSessions)
}

// ListMembers 分页查询会员管理。
func (System) ListMembers(ctx context.Context, q *connect.Request[pb.ListMembersRequest]) (*connect.Response[pb.ListMembersResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListMembersProcedure, q, actions.ListMembers)
}

// ListSettings 分页查询系统配置。
func (System) ListSettings(ctx context.Context, q *connect.Request[pb.ListSettingsRequest]) (*connect.Response[pb.ListSettingsResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListSettingsProcedure, q, actions.ListSettings)
}

// ListDictionary 分页查询数据字典。
func (System) ListDictionary(ctx context.Context, q *connect.Request[pb.ListDictionaryRequest]) (*connect.Response[pb.ListDictionaryResponse], error) {
	return invoke(ctx, rpc.OperationsServiceListDictionaryProcedure, q, actions.ListDictionary)
}

// RevokeSession 撤销指定会话。
func (System) RevokeSession(ctx context.Context, q *connect.Request[pb.RevokeSessionRequest]) (*connect.Response[pb.RevokeSessionResponse], error) {
	return invoke(ctx, rpc.OperationsServiceRevokeSessionProcedure, q, actions.RevokeSession)
}

// SaveMember 创建或修改会员，停用撤销所有设备。
func (System) SaveMember(ctx context.Context, q *connect.Request[pb.SaveMemberRequest]) (*connect.Response[pb.SaveMemberResponse], error) {
	return invoke(ctx, rpc.OperationsServiceSaveMemberProcedure, q, actions.SaveMember)
}

// DeleteMember 注销会员并撤销所有设备。
func (System) DeleteMember(ctx context.Context, q *connect.Request[pb.DeleteMemberRequest]) (*connect.Response[pb.DeleteMemberResponse], error) {
	return invoke(ctx, rpc.OperationsServiceDeleteMemberProcedure, q, actions.DeleteMember)
}

// SaveSetting 保存或移除配置项，版本冲突时刷新。
func (System) SaveSetting(ctx context.Context, q *connect.Request[pb.SaveSettingRequest]) (*connect.Response[pb.SaveSettingResponse], error) {
	return invoke(ctx, rpc.OperationsServiceSaveSettingProcedure, q, actions.SaveSetting)
}

// SaveDictionary 保存或移除配置项，版本冲突时刷新。
func (System) SaveDictionary(ctx context.Context, q *connect.Request[pb.SaveDictionaryRequest]) (*connect.Response[pb.SaveDictionaryResponse], error) {
	return invoke(ctx, rpc.OperationsServiceSaveDictionaryProcedure, q, actions.SaveDictionary)
}
