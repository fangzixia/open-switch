-- Admin / business configuration schema

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agents (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS extensions (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    agent_id BIGINT REFERENCES agents(id) ON DELETE SET NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_extensions_agent ON extensions(agent_id);

CREATE TABLE IF NOT EXISTS dialplan_rules (
    id BIGSERIAL PRIMARY KEY,
    priority INT NOT NULL DEFAULT 100,
    match_to TEXT NOT NULL DEFAULT '',
    match_to_prefix TEXT NOT NULL DEFAULT '',
    match_from TEXT NOT NULL DEFAULT '',
    match_from_prefix TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    cause TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE INDEX IF NOT EXISTS idx_dialplan_priority ON dialplan_rules(priority);

CREATE TABLE IF NOT EXISTS ivr_flows (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    entry_node_id BIGINT,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ivr_nodes (
    id BIGSERIAL PRIMARY KEY,
    flow_id BIGINT NOT NULL REFERENCES ivr_flows(id) ON DELETE CASCADE,
    node_type TEXT NOT NULL,
    prompt_path TEXT NOT NULL DEFAULT '',
    timeout_sec INT NOT NULL DEFAULT 10,
    max_digits INT NOT NULL DEFAULT 1,
    bridge_target TEXT NOT NULL DEFAULT '',
    goto_node_id BIGINT,
    hangup_cause TEXT NOT NULL DEFAULT 'NORMAL_CLEARING'
);

CREATE INDEX IF NOT EXISTS idx_ivr_nodes_flow ON ivr_nodes(flow_id);

CREATE TABLE IF NOT EXISTS ivr_node_options (
    id BIGSERIAL PRIMARY KEY,
    node_id BIGINT NOT NULL REFERENCES ivr_nodes(id) ON DELETE CASCADE,
    digit CHAR(1) NOT NULL,
    next_node_id BIGINT NOT NULL REFERENCES ivr_nodes(id) ON DELETE CASCADE,
    UNIQUE(node_id, digit)
);

-- Seed default dialplan if empty
INSERT INTO dialplan_rules (priority, match_to_prefix, action, target, cause)
SELECT 10, 'webrtc:', 'webrtc', '', ''
WHERE NOT EXISTS (SELECT 1 FROM dialplan_rules);

INSERT INTO dialplan_rules (priority, match_to_prefix, action, target, cause)
SELECT 100, '', 'bridge', '', ''
WHERE (SELECT COUNT(*) FROM dialplan_rules) <= 1;
