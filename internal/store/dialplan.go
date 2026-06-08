// dialplan.go 拨号计划规则的 PostgreSQL CRUD。
package store

import (
	"context"
	"fmt"
)

// AddDialplanRule 插入一条拨号计划规则。
func (s *Store) AddDialplanRule(ctx context.Context, r DialplanRule) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO dialplan_rules (priority, match_to, match_to_prefix, match_from, match_from_prefix, action, target, cause)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		r.Priority, r.MatchTo, r.MatchToPrefix, r.MatchFrom, r.MatchFromPrefix, r.Action, r.Target, r.Cause).Scan(&id)
	return id, err
}

// GetDialplanRule 按 ID 查询规则。
func (s *Store) GetDialplanRule(ctx context.Context, id int64) (DialplanRule, error) {
	var r DialplanRule
	err := s.pool.QueryRow(ctx, `
SELECT id, priority, match_to, match_to_prefix, match_from, match_from_prefix, action, target, cause, enabled
FROM dialplan_rules WHERE id = $1`, id).Scan(
		&r.ID, &r.Priority, &r.MatchTo, &r.MatchToPrefix, &r.MatchFrom, &r.MatchFromPrefix,
		&r.Action, &r.Target, &r.Cause, &r.Enabled)
	return r, err
}

// SetDialplanRuleEnabled 启用或禁用规则。
func (s *Store) SetDialplanRuleEnabled(ctx context.Context, id int64, enabled bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE dialplan_rules SET enabled = $2 WHERE id = $1`, id, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("dialplan rule %d not found", id)
	}
	return nil
}

// UpdateDialplanRule 更新规则字段。
func (s *Store) UpdateDialplanRule(ctx context.Context, r DialplanRule) error {
	tag, err := s.pool.Exec(ctx, `
UPDATE dialplan_rules SET
  priority=$2, match_to=$3, match_to_prefix=$4, match_from=$5, match_from_prefix=$6,
  action=$7, target=$8, cause=$9
WHERE id=$1`,
		r.ID, r.Priority, r.MatchTo, r.MatchToPrefix, r.MatchFrom, r.MatchFromPrefix,
		r.Action, r.Target, r.Cause)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("dialplan rule %d not found", r.ID)
	}
	return nil
}

// RemoveDialplanRule 删除规则。
func (s *Store) RemoveDialplanRule(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM dialplan_rules WHERE id = $1`, id)
	return err
}

// ListDialplanRules 列出全部规则（含已禁用）。
func (s *Store) ListDialplanRules(ctx context.Context) ([]DialplanRule, error) {
	return s.listDialplanRules(ctx)
}

// listDialplanRules 内部查询，供快照与 CLI 复用。
func (s *Store) listDialplanRules(ctx context.Context) ([]DialplanRule, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, priority, match_to, match_to_prefix, match_from, match_from_prefix, action, target, cause, enabled
FROM dialplan_rules ORDER BY priority ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DialplanRule
	for rows.Next() {
		var r DialplanRule
		if err := rows.Scan(&r.ID, &r.Priority, &r.MatchTo, &r.MatchToPrefix, &r.MatchFrom, &r.MatchFromPrefix,
			&r.Action, &r.Target, &r.Cause, &r.Enabled); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
