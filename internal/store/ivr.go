// ivr.go IVR 流程定义与节点图的 PostgreSQL CRUD。
package store

import (
	"context"
	"fmt"
)

// CreateIVRFlow 创建空 IVR 流程。
func (s *Store) CreateIVRFlow(ctx context.Context, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO ivr_flows (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	return id, err
}

// DeleteIVRFlow 按名称删除流程。
func (s *Store) DeleteIVRFlow(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM ivr_flows WHERE name = $1`, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ivr flow %q not found", name)
	}
	return nil
}

// SetIVRFlowEnabled 启用或禁用流程。
func (s *Store) SetIVRFlowEnabled(ctx context.Context, name string, enabled bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE ivr_flows SET enabled = $2 WHERE name = $1`, name, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ivr flow %q not found", name)
	}
	return nil
}

// SetIVREntry 设置流程入口节点 ID。
func (s *Store) SetIVREntry(ctx context.Context, flowName string, nodeID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE ivr_flows SET entry_node_id = $2 WHERE name = $1`, flowName, nodeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ivr flow %q not found", flowName)
	}
	return nil
}

// AddIVRNode 在指定流程下新增节点。
func (s *Store) AddIVRNode(ctx context.Context, flowName string, n IVRNode) (int64, error) {
	var flowID int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM ivr_flows WHERE name = $1`, flowName).Scan(&flowID)
	if err != nil {
		return 0, fmt.Errorf("ivr flow %q: %w", flowName, err)
	}
	var id int64
	err = s.pool.QueryRow(ctx, `
INSERT INTO ivr_nodes (flow_id, node_type, prompt_path, timeout_sec, max_digits, bridge_target, goto_node_id, hangup_cause)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		flowID, n.Type, n.PromptPath, n.TimeoutSec, n.MaxDigits, n.BridgeTarget, nullInt64(n.GotoNodeID), n.HangupCause).Scan(&id)
	return id, err
}

// nullInt64 将 0 转为 SQL NULL（可选外键字段）。
func nullInt64(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// LinkIVROption 为菜单节点绑定按键与下一节点（冲突时更新）。
func (s *Store) LinkIVROption(ctx context.Context, nodeID int64, digit string, nextNodeID int64) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO ivr_node_options (node_id, digit, next_node_id) VALUES ($1, $2, $3)
ON CONFLICT (node_id, digit) DO UPDATE SET next_node_id = EXCLUDED.next_node_id`,
		nodeID, digit, nextNodeID)
	return err
}

// ListIVRFlows 列出流程元数据（不含节点详情）。
func (s *Store) ListIVRFlows(ctx context.Context) ([]IVRFlow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, COALESCE(entry_node_id, 0), enabled FROM ivr_flows ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IVRFlow
	for rows.Next() {
		var f IVRFlow
		if err := rows.Scan(&f.ID, &f.Name, &f.EntryNodeID, &f.Enabled); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// loadIVRFlow 加载单条流程的节点与按键选项。
func (s *Store) loadIVRFlow(ctx context.Context, name string) (*IVRFlow, error) {
	var f IVRFlow
	err := s.pool.QueryRow(ctx, `SELECT id, name, COALESCE(entry_node_id, 0), enabled FROM ivr_flows WHERE name = $1`, name).
		Scan(&f.ID, &f.Name, &f.EntryNodeID, &f.Enabled)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT id, flow_id, node_type, prompt_path, timeout_sec, max_digits, bridge_target, COALESCE(goto_node_id, 0), hangup_cause
FROM ivr_nodes WHERE flow_id = $1`, f.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	f.Nodes = make(map[int64]*IVRNode)
	for rows.Next() {
		var n IVRNode
		if err := rows.Scan(&n.ID, &n.FlowID, &n.Type, &n.PromptPath, &n.TimeoutSec, &n.MaxDigits,
			&n.BridgeTarget, &n.GotoNodeID, &n.HangupCause); err != nil {
			return nil, err
		}
		f.Nodes[n.ID] = &n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	optRows, err := s.pool.Query(ctx, `
SELECT o.node_id, o.digit, o.next_node_id FROM ivr_node_options o
JOIN ivr_nodes n ON n.id = o.node_id WHERE n.flow_id = $1`, f.ID)
	if err != nil {
		return nil, err
	}
	defer optRows.Close()
	for optRows.Next() {
		var nodeID int64
		var opt IVRNodeOption
		if err := optRows.Scan(&nodeID, &opt.Digit, &opt.NextNodeID); err != nil {
			return nil, err
		}
		if node, ok := f.Nodes[nodeID]; ok {
			node.Options = append(node.Options, opt)
		}
	}
	return &f, optRows.Err()
}

// loadAllIVRFlows 仅加载已启用流程，供运行时快照使用。
func (s *Store) loadAllIVRFlows(ctx context.Context) (map[string]*IVRFlow, error) {
	list, err := s.ListIVRFlows(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*IVRFlow)
	for _, meta := range list {
		if !meta.Enabled {
			continue
		}
		f, err := s.loadIVRFlow(ctx, meta.Name)
		if err != nil {
			return nil, err
		}
		out[meta.Name] = f
	}
	return out, nil
}

// ShowIVRFlow 返回完整流程图（CLI 展示用）。
func (s *Store) ShowIVRFlow(ctx context.Context, name string) (*IVRFlow, error) {
	return s.loadIVRFlow(ctx, name)
}
