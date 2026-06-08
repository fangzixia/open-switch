// Package cdr 负责通话详单（CDR）的写入与查询，支持 PostgreSQL 与 JSONL 回退。
package cdr

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/open-switch/open-switch/internal/config"
	"github.com/open-switch/open-switch/internal/core"
)

// Record 单通呼叫的详单字段。
type Record struct {
	CallID      string    `json:"call_id"`
	NodeID      string    `json:"node_id"`
	Caller      string    `json:"caller"`
	Callee      string    `json:"callee"`
	StartAt     time.Time `json:"start_at"`
	AnswerAt    time.Time `json:"answer_at,omitempty"`
	EndAt       time.Time `json:"end_at"`
	HangupCause string    `json:"hangup_cause"`
	HasVideo    bool      `json:"has_video"`
}

// Writer 在会话挂断时持久化 CDR。
type Writer struct {
	cfg    config.CDRConfig
	nodeID string
	db     *sql.DB
	logger *slog.Logger
	mu     sync.Mutex
}

// New 根据配置创建 Writer；Postgres 不可用时自动降级为 JSONL。
func New(cfg *config.Config, logger *slog.Logger) (*Writer, error) {
	w := &Writer{cfg: cfg.CDR, nodeID: cfg.NodeID, logger: logger}
	if !cfg.CDR.Enabled {
		return w, nil
	}
	dsn := cfg.CDR.DSN
	if dsn == "" {
		dsn = cfg.DB.DSN
	}
	if dsn == "" {
		logger.Info("cdr using jsonl fallback", "file", cfg.CDR.FallbackFile)
		return w, nil
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		logger.Warn("cdr postgres unavailable, using jsonl", "error", err)
		return w, nil
	}
	w.db = db
	if err := w.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	logger.Info("cdr postgres enabled")
	return w, nil
}

// migrate 确保 cdr 表存在。
func (w *Writer) migrate() error {
	_, err := w.db.Exec(`
CREATE TABLE IF NOT EXISTS cdr (
  call_id TEXT PRIMARY KEY,
  node_id TEXT NOT NULL,
  caller TEXT,
  callee TEXT,
  start_at TIMESTAMPTZ NOT NULL,
  answer_at TIMESTAMPTZ,
  end_at TIMESTAMPTZ NOT NULL,
  hangup_cause TEXT,
  has_video BOOLEAN DEFAULT FALSE
)`)
	return err
}

// Bind 注册挂断回调以写入详单。
func (w *Writer) Bind(ctrl *core.CallController) {
	if !w.cfg.Enabled {
		return
	}
	ctrl.OnHangup(func(s *core.Session) {
		w.writeSession(s)
	})
}

// writeSession 从会话元数据组装 Record 并持久化。
func (w *Writer) writeSession(s *core.Session) {
	meta := s.Meta()
	rec := Record{
		CallID:      s.ID,
		NodeID:      w.nodeID,
		Caller:      meta.Caller,
		Callee:      meta.Callee,
		StartAt:     s.CreatedAt,
		AnswerAt:    meta.AnsweredAt,
		EndAt:       time.Now().UTC(),
		HangupCause: meta.HangupCause,
		HasVideo:    meta.HasVideo,
	}
	if err := w.persist(context.Background(), rec); err != nil {
		w.logger.Error("cdr write failed", "call_id", rec.CallID, "error", err)
	}
}

// persist 写入 Postgres；无 DB 时追加 JSONL 行。
func (w *Writer) persist(ctx context.Context, rec Record) error {
	if w.db != nil {
		_, err := w.db.ExecContext(ctx, `
INSERT INTO cdr (call_id, node_id, caller, callee, start_at, answer_at, end_at, hangup_cause, has_video)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
ON CONFLICT (call_id) DO UPDATE SET end_at=$7, hangup_cause=$8`,
			rec.CallID, rec.NodeID, rec.Caller, rec.Callee,
			rec.StartAt, nullTime(rec.AnswerAt), rec.EndAt, rec.HangupCause, rec.HasVideo,
		)
		return err
	}
	return w.appendJSONL(rec)
}

// nullTime 零值时间存为 SQL NULL。
func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// appendJSONL 线程安全地向回退文件追加一行 JSON。
func (w *Writer) appendJSONL(rec Record) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(w.cfg.FallbackFile), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(w.cfg.FallbackFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// Close 关闭数据库连接（若有）。
func (w *Writer) Close() error {
	if w.db != nil {
		return w.db.Close()
	}
	return nil
}
