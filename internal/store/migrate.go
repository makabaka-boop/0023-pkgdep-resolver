package store

import "context"

const schema = `
CREATE TABLE IF NOT EXISTS packages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS package_versions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	package_id INTEGER NOT NULL REFERENCES packages(id),
	version TEXT NOT NULL,
	created_at TEXT NOT NULL,
	UNIQUE(package_id, version)
);
CREATE TABLE IF NOT EXISTS dependency_edges (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	from_version_id INTEGER NOT NULL REFERENCES package_versions(id),
	to_package_id INTEGER NOT NULL REFERENCES packages(id),
	"constraint" TEXT NOT NULL,
	optional INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	UNIQUE(from_version_id, to_package_id)
);
CREATE TABLE IF NOT EXISTS conflict_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	package_a_id INTEGER NOT NULL REFERENCES packages(id),
	package_b_id INTEGER NOT NULL REFERENCES packages(id),
	reason TEXT NOT NULL,
	created_at TEXT NOT NULL,
	UNIQUE(package_a_id, package_b_id)
);
CREATE TABLE IF NOT EXISTS resolution_requests (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_hash TEXT NOT NULL UNIQUE,
	manifest_json TEXT NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	resolved_at TEXT
);
CREATE TABLE IF NOT EXISTS resolution_nodes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id INTEGER NOT NULL REFERENCES resolution_requests(id),
	package_version_id INTEGER NOT NULL REFERENCES package_versions(id),
	depth INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS resolution_edges (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id INTEGER NOT NULL REFERENCES resolution_requests(id),
	from_node_id INTEGER NOT NULL REFERENCES resolution_nodes(id),
	to_node_id INTEGER NOT NULL REFERENCES resolution_nodes(id),
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS conflict_records (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id INTEGER NOT NULL REFERENCES resolution_requests(id),
	chain_json TEXT NOT NULL,
	message TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS resolution_tasks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	request_id INTEGER NOT NULL UNIQUE REFERENCES resolution_requests(id),
	attempts INTEGER NOT NULL DEFAULT 0,
	max_attempts INTEGER NOT NULL DEFAULT 3,
	next_retry_at TEXT NOT NULL,
	last_error TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS change_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entity_type TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	action TEXT NOT NULL,
	detail TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_package_versions_pkg ON package_versions(package_id);
CREATE INDEX IF NOT EXISTS idx_dep_edges_from ON dependency_edges(from_version_id);
CREATE INDEX IF NOT EXISTS idx_dep_edges_to ON dependency_edges(to_package_id);
CREATE INDEX IF NOT EXISTS idx_nodes_request ON resolution_nodes(request_id);
CREATE INDEX IF NOT EXISTS idx_edges_request ON resolution_edges(request_id);
CREATE INDEX IF NOT EXISTS idx_conflicts_request ON conflict_records(request_id);
CREATE INDEX IF NOT EXISTS idx_tasks_next_retry ON resolution_tasks(next_retry_at);
`

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schema)
	return err
}
