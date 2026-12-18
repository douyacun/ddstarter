package app

import (
	"context"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	common "ddstarter/agent_go/gen/common/v1"
	"ddstarter/agent_go/internal/contract"
	"google.golang.org/protobuf/proto"
)

// StreamEvents 每次只读取一条事件，发送前已释放数据库连接。等待确认时结束本次订阅。
func (s *Engine) StreamEvents(ctx context.Context, q *connect.Request[pb.StreamEventsRequest], stream *connect.ServerStream[pb.StreamEventsResponse]) error {
	u, e := owner(q)
	if e != nil {
		return e
	}
	id, pos := q.Msg.RunId, q.Msg.AfterSequence
	for {
		r, _, e := s.Load(ctx, u, id, nil)
		if e != nil {
			return e
		}
		if pos < 0 || pos > r.Sequence {
			return contract.Invalid
		}
		for pos < r.Sequence {
			var b []byte
			event := new(pb.RunEvent)
			if s.DB.QueryRowContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq=?", id, pos+1).Scan(&b) != nil || proto.Unmarshal(b, event) != nil || event.RunId != id || event.Sequence != pos+1 {
				return contract.Busy
			}
			if e = stream.Send(&pb.StreamEventsResponse{Event: event, BaseResp: &common.BaseResp{Code: 200, RequestId: q.Msg.GetBaseParam().GetRequestId()}}); e != nil {
				return e
			}
			pos++
		}
		if r.State != "queued" && r.State != "running" && r.State != "deciding" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(180 * time.Millisecond):
		}
	}
}

// ListEvents 以已提交快照为本次读取上界，返回连续的一页，兼容不支持流的终端。
func (s *Engine) ListEvents(ctx context.Context, q *connect.Request[pb.ListEventsRequest]) (*connect.Response[pb.ListEventsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	id, pos := q.Msg.RunId, q.Msg.AfterSequence
	r, _, e := s.Load(ctx, u, id, nil)
	if e != nil {
		return nil, e
	}
	if pos < 0 || pos > r.Sequence {
		return nil, contract.Invalid
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq>? AND seq<=? ORDER BY seq LIMIT 16", id, pos, r.Sequence)
	if e != nil {
		return nil, contract.Busy
	}
	defer rows.Close()
	out := &pb.ListEventsResponse{}
	for rows.Next() {
		var b []byte
		v := new(pb.RunEvent)
		if rows.Scan(&b) != nil || proto.Unmarshal(b, v) != nil || v.RunId != id || v.Sequence != pos+1 {
			return nil, contract.Busy
		}
		out.Events = append(out.Events, v)
		pos++
	}
	if rows.Err() != nil {
		return nil, contract.Busy
	}
	return connect.NewResponse(out), nil
}
