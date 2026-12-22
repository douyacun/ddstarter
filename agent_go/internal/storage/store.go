// Package storage 管理会话、运行快照、事件及附件的持久化。
package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/contract"
	driver "github.com/go-sql-driver/mysql"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
	"google.golang.org/protobuf/proto"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Store 绑定同一项目的数据库、ADK 会话与附件目录。
type Store struct {
	DB       *sql.DB
	Sessions session.Service
	Files    *os.Root
}

// Open 连接已初始化的助手库，禁用 ORM 参数日志。
func Open() (*Store, error) {
	s := new(Store)
	d, e := driver.ParseDSN(os.Getenv("AGENT_DSN"))
	if e != nil || d.DBName == "" {
		return nil, contract.Invalid
	}
	d.ParseTime = true
	d.Loc, e = time.LoadLocation("Asia/Shanghai")
	if e != nil {
		return nil, e
	}
	if d.Params == nil {
		d.Params = map[string]string{}
	}
	d.Params["time_zone"] = "'+08:00'"
	db, e := gorm.Open(mysql.Open(d.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return nil, e
	}
	s.DB, e = db.DB()
	if e != nil {
		return nil, e
	}
	s.Sessions, e = database.NewSessionServiceFromDB(db)
	if e != nil {
		return nil, e
	}
	dir := os.Getenv("AGENT_FILES")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	s.Files, e = os.OpenRoot(dir)
	return s, e
}

// Conversation 所有读取都同时约束用户和会话。
func (s *Store) Conversation(ctx context.Context, u, id string) (*pb.Conversation, error) {
	c := &pb.Conversation{SessionId: id}
	if e := s.DB.QueryRowContext(ctx, "SELECT assistant,title,created FROM conversations WHERE owner=? AND sid=? AND deleted_at=0", u, id).Scan(&c.Agent, &c.Title, &c.CreatedAt); e != nil {
		return nil, Lookup(e)
	}
	return c, nil
}

// Lookup 隐藏其他用户资源是否存在，区分数据库暂时故障。
func Lookup(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return contract.Denied
	}
	return contract.Busy
}

// Save 在调用方事务中原子发布快照和事件，慢订阅者只持有自己的游标。
func Save(ctx context.Context, tx *sql.Tx, r *pb.Run, delta string, ui ...*pb.UIMessage) error {
	// 退出运行时清理未完成的工具状态，避免重连后仍显示正在执行。
	if r.State != "running" {
		for _, v := range r.Tools {
			if v.State == "running" {
				v.State = "interrupted"
			}
		}
	}
	// 组件与数据先顺序写入，最后的快照和它们一起提交。任何失败均由调用者回滚。
	for _, msg := range ui {
		r.Sequence++
		b, err := proto.Marshal(&pb.RunEvent{RunId: r.RunId, Sequence: r.Sequence, At: time.Now().UnixMilli(), Payload: &pb.RunEvent_Ui{Ui: msg}})
		if err != nil {
			return contract.Busy
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO run_events VALUES(?,?,?)", r.RunId, r.Sequence, b); err != nil {
			return contract.Busy
		}
	}
	r.Sequence++
	r.Text += delta
	event := &pb.RunEvent{RunId: r.RunId, Sequence: r.Sequence, At: time.Now().UnixMilli(), Payload: &pb.RunEvent_Snapshot{Snapshot: r}}
	if delta != "" {
		event.Payload = &pb.RunEvent_Delta{Delta: delta}
	}
	b, e := proto.Marshal(r)
	if e != nil {
		return contract.Busy
	}
	p, e := proto.Marshal(event)
	if e != nil {
		return contract.Busy
	}
	if _, e = tx.ExecContext(ctx, "UPDATE runs SET snapshot=?,status=? WHERE rid=?", b, r.State, r.RunId); e != nil {
		return contract.Busy
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO run_events VALUES(?,?,?)", r.RunId, r.Sequence, p); e != nil {
		return contract.Busy
	}
	if tx.Commit() != nil {
		return contract.Busy
	}
	return nil
}

// Load 获取任务快照；状态迁移时必须锁住该行，防止迟到的模型片段覆盖取消。
func (s *Store) Load(ctx context.Context, u, id string, tx *sql.Tx) (*pb.Run, string, error) {
	query := "SELECT snapshot,revision FROM runs WHERE rid=? AND owner=? AND EXISTS (SELECT 1 FROM conversations c WHERE c.sid=runs.sid AND c.owner=runs.owner AND c.deleted_at=0)"
	var row *sql.Row
	if tx == nil {
		row = s.DB.QueryRowContext(ctx, query, id, u)
	} else {
		row = tx.QueryRowContext(ctx, query+" FOR UPDATE", id, u)
	}
	var b []byte
	var rev string
	if e := row.Scan(&b, &rev); e != nil {
		return nil, "", Lookup(e)
	}
	r := new(pb.Run)
	if proto.Unmarshal(b, r) != nil {
		return nil, "", contract.Busy
	}
	return r, rev, nil
}

// Read 文件只按数据库内的随机标识访问，送模和下载前都核验摘要。
func (s *Store) Read(ctx context.Context, u, sid, id string) (*pb.FileRef, []byte, error) {
	f := &pb.FileRef{Id: id}
	if !contract.KeyPattern.MatchString(id) {
		return nil, nil, contract.Invalid
	}
	if e := s.DB.QueryRowContext(ctx, "SELECT name,size,digest FROM agent_files WHERE fid=? AND owner=? AND sid=? AND EXISTS (SELECT 1 FROM conversations c WHERE c.sid=agent_files.sid AND c.owner=agent_files.owner AND c.deleted_at=0)", id, u, sid).Scan(&f.Name, &f.Size, &f.Sha256); e != nil {
		return nil, nil, Lookup(e)
	}
	b, e := s.Files.ReadFile(id)
	if e != nil || contract.Digest(b) != f.Sha256 {
		return nil, nil, contract.Conflict
	}
	return f, b, nil
}

// Upload 保存不执行的 UTF-8 文本。文件名只做展示，数据库失败时清理孤儿文件。
func (s *Store) Upload(ctx context.Context, u, sid, name string, b []byte) (*pb.FileRef, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if (ext != ".txt" && ext != ".md") || len(name) > 128 || strings.ContainsAny(name, "/\\\r\n\x00") || len(b) == 0 || len(b) > 32768 || !utf8.Valid(b) {
		return nil, contract.Invalid
	}
	if _, e := s.Conversation(ctx, u, sid); e != nil {
		return nil, e
	}
	f := &pb.FileRef{Id: rand.Text(), Name: name, Size: int64(len(b)), Sha256: contract.Digest(b)}
	if s.Files.WriteFile(f.Id, b, 0600) != nil {
		return nil, contract.Busy
	}
	if _, e := s.DB.ExecContext(ctx, "INSERT INTO agent_files VALUES(?,?,?,?,?,?)", f.Id, sid, u, name, f.Size, f.Sha256); e != nil {
		_ = s.Files.Remove(f.Id)
		return nil, contract.Busy
	}
	return f, nil
}
