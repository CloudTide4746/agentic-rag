CREATE TABLE knowledge_base_bindings (
  public_id VARCHAR(64) NOT NULL,
  owner_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(64) NOT NULL,
  description VARCHAR(255) NOT NULL DEFAULT '',
  agent_id BIGINT UNSIGNED NULL,
  status VARCHAR(20) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (public_id),
  UNIQUE KEY ux_kb_owner_name (owner_id, name),
  UNIQUE KEY ux_kb_agent_id (agent_id),
  CONSTRAINT fk_kb_owner FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE RESTRICT,
  CONSTRAINT chk_kb_status CHECK (status IN ('creating', 'active', 'pending', 'failed'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
