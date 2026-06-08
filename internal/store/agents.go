// agents.go 坐席/班组的 PostgreSQL CRUD。
package store

import (
	"context"
	"fmt"
)

// CreateAgent 创建坐席/班组。
func (s *Store) CreateAgent(ctx context.Context, code, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO agents (code, name) VALUES ($1, $2) RETURNING id`, code, name).Scan(&id)
	return id, err
}

// DeleteAgent 按 code 删除坐席。
func (s *Store) DeleteAgent(ctx context.Context, code string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM agents WHERE code = $1`, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("agent %q not found", code)
	}
	return nil
}

// GetAgentID 解析坐席 code 为数据库 ID。
func (s *Store) GetAgentID(ctx context.Context, code string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM agents WHERE code = $1`, code).Scan(&id)
	return id, err
}

// ListAgents 列出全部坐席。
func (s *Store) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, code, name, enabled FROM agents ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		var a Agent
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.Enabled); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetAgentEnabled 启用或禁用坐席。
func (s *Store) SetAgentEnabled(ctx context.Context, code string, enabled bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agents SET enabled = $2 WHERE code = $1`, code, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("agent %q not found", code)
	}
	return nil
}

// UpdateAgent 更新坐席显示名。
func (s *Store) UpdateAgent(ctx context.Context, code, name string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agents SET name = $2 WHERE code = $1`, code, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("agent %q not found", code)
	}
	return nil
}

// BindExtension 将分机绑定到指定坐席。
func (s *Store) BindExtension(ctx context.Context, agentCode, username string) error {
	aid, err := s.GetAgentID(ctx, agentCode)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE extensions SET agent_id = $1 WHERE username = $2`, aid, username)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("extension %q not found", username)
	}
	return nil
}

// UnbindExtension 解除分机与坐席的绑定。
func (s *Store) UnbindExtension(ctx context.Context, username string) error {
	_, err := s.pool.Exec(ctx, `UPDATE extensions SET agent_id = NULL WHERE username = $1`, username)
	return err
}
