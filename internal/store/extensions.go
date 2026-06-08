// extensions.go 分机账号、密码与坐席绑定的 CRUD。
package store

import (
	"context"
	"fmt"
)

// AddExtension 创建分机，可选绑定坐席 code。
func (s *Store) AddExtension(ctx context.Context, username, password, displayName string, agentCode string) error {
	var agentID *int64
	if agentCode != "" {
		id, err := s.GetAgentID(ctx, agentCode)
		if err != nil {
			return err
		}
		agentID = &id
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO extensions (username, password, display_name, agent_id)
VALUES ($1, $2, $3, $4)`,
		username, password, displayName, agentID)
	return err
}

// RemoveExtension 删除分机。
func (s *Store) RemoveExtension(ctx context.Context, username string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM extensions WHERE username = $1`, username)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("extension %q not found", username)
	}
	return nil
}

// SetExtensionEnabled 启用或禁用分机。
func (s *Store) SetExtensionEnabled(ctx context.Context, username string, enabled bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE extensions SET enabled = $2 WHERE username = $1`, username, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("extension %q not found", username)
	}
	return nil
}

// SetExtensionDisplay 更新显示名。
func (s *Store) SetExtensionDisplay(ctx context.Context, username, displayName string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE extensions SET display_name = $2 WHERE username = $1`, username, displayName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("extension %q not found", username)
	}
	return nil
}

// SetExtensionPassword 更新 SIP 密码。
func (s *Store) SetExtensionPassword(ctx context.Context, username, password string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE extensions SET password = $2 WHERE username = $1`, username, password)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("extension %q not found", username)
	}
	return nil
}

// ListExtensions 列出全部分机（含关联坐席 code）。
func (s *Store) ListExtensions(ctx context.Context) ([]Extension, error) {
	rows, err := s.pool.Query(ctx, `
SELECT e.id, e.username, e.password, e.display_name, e.agent_id, COALESCE(a.code, ''), e.enabled
FROM extensions e
LEFT JOIN agents a ON a.id = e.agent_id
ORDER BY e.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Extension
	for rows.Next() {
		var e Extension
		var agentID *int64
		if err := rows.Scan(&e.ID, &e.Username, &e.Password, &e.DisplayName, &agentID, &e.AgentCode, &e.Enabled); err != nil {
			return nil, err
		}
		e.AgentID = agentID
		out = append(out, e)
	}
	return out, rows.Err()
}

// listExtensionsMap 按 username 索引，供快照使用。
func (s *Store) listExtensionsMap(ctx context.Context) (map[string]Extension, error) {
	list, err := s.ListExtensions(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Extension, len(list))
	for _, e := range list {
		out[e.Username] = e
	}
	return out, nil
}
