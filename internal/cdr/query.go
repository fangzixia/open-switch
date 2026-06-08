// query.go 提供 CDR 列表查询（PostgreSQL 或 JSONL 回退）。
package cdr

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/open-switch/open-switch/internal/config"
)

// cdrDSN 解析 CDR 专用 DSN，缺省则使用主库 DSN。
func cdrDSN(cfg *config.Config) string {
	dsn := cfg.CDR.DSN
	if dsn == "" {
		dsn = cfg.DB.DSN
	}
	return dsn
}

// ListRecords 按时间倒序返回最近详单；Postgres 不可用时读 JSONL。
func ListRecords(cfg *config.Config, limit int, since time.Time) ([]Record, error) {
	if limit <= 0 {
		limit = 20
	}
	dsn := cdrDSN(cfg)
	if dsn != "" && cfg.CDR.Enabled {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		if err := db.Ping(); err == nil {
			return listFromPostgres(context.Background(), db, limit, since)
		}
	}
	return listFromJSONL(cfg.CDR.FallbackFile, limit, since)
}

// GetRecord 按 call_id 查询单条详单。
func GetRecord(cfg *config.Config, callID string) (Record, error) {
	dsn := cdrDSN(cfg)
	if dsn != "" && cfg.CDR.Enabled {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return Record{}, err
		}
		defer db.Close()
		if err := db.Ping(); err == nil {
			return getFromPostgres(context.Background(), db, callID)
		}
	}
	return getFromJSONL(cfg.CDR.FallbackFile, callID)
}

func listFromPostgres(ctx context.Context, db *sql.DB, limit int, since time.Time) ([]Record, error) {
	var rows *sql.Rows
	var err error
	if since.IsZero() {
		rows, err = db.QueryContext(ctx, `
SELECT call_id, node_id, caller, callee, start_at, answer_at, end_at, hangup_cause, has_video
FROM cdr ORDER BY end_at DESC LIMIT $1`, limit)
	} else {
		rows, err = db.QueryContext(ctx, `
SELECT call_id, node_id, caller, callee, start_at, answer_at, end_at, hangup_cause, has_video
FROM cdr WHERE end_at >= $1 ORDER BY end_at DESC LIMIT $2`, since, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		var answer sql.NullTime
		if err := rows.Scan(&r.CallID, &r.NodeID, &r.Caller, &r.Callee, &r.StartAt, &answer, &r.EndAt, &r.HangupCause, &r.HasVideo); err != nil {
			return nil, err
		}
		if answer.Valid {
			r.AnswerAt = answer.Time
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func getFromPostgres(ctx context.Context, db *sql.DB, callID string) (Record, error) {
	var r Record
	var answer sql.NullTime
	err := db.QueryRowContext(ctx, `
SELECT call_id, node_id, caller, callee, start_at, answer_at, end_at, hangup_cause, has_video
FROM cdr WHERE call_id = $1`, callID).Scan(
		&r.CallID, &r.NodeID, &r.Caller, &r.Callee, &r.StartAt, &answer, &r.EndAt, &r.HangupCause, &r.HasVideo)
	if err != nil {
		return Record{}, err
	}
	if answer.Valid {
		r.AnswerAt = answer.Time
	}
	return r, nil
}

// listFromJSONL 从文件尾部向前扫描以满足 limit 与 since 过滤。
func listFromJSONL(path string, limit int, since time.Time) ([]Record, error) {
	all, err := readJSONL(path)
	if err != nil {
		return nil, err
	}
	var out []Record
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		r := all[i]
		if !since.IsZero() && r.EndAt.Before(since) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func getFromJSONL(path, callID string) (Record, error) {
	all, err := readJSONL(path)
	if err != nil {
		return Record{}, err
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].CallID == callID {
			return all[i], nil
		}
	}
	return Record{}, fmt.Errorf("cdr record %q not found", callID)
}

// readJSONL 读取全部行；文件不存在时返回空切片。
func readJSONL(path string) ([]Record, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			// 跳过损坏行，尽量返回其余记录。
			continue
		}
		out = append(out, r)
	}
	return out, sc.Err()
}
