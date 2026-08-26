package model

import "time"

// Status is the lifecycle status of a resolution request.
type Status string

const (
	StatusPending    Status = "pending"
	StatusResolving  Status = "resolving"
	StatusResolved   Status = "resolved"
	StatusConflicted Status = "conflicted"
	StatusFailed     Status = "failed"
)

// StatusIsTerminal reports whether a status is a final, immutable state.
func StatusIsTerminal(s Status) bool {
	switch s {
	case StatusResolved, StatusConflicted, StatusFailed:
		return true
	default:
		return false
	}
}

// Package represents a uniquely named software package.
type Package struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

// PackageVersion is a specific SemVer release of a package.
type PackageVersion struct {
	ID        int64     `db:"id"`
	PackageID int64     `db:"package_id"`
	Version   string    `db:"version"`
	CreatedAt time.Time `db:"created_at"`
}

// DependencyEdge records a version's dependency on another package.
type DependencyEdge struct {
	ID            int64     `db:"id"`
	FromVersionID int64     `db:"from_version_id"`
	ToPackageID   int64     `db:"to_package_id"`
	Constraint    string    `db:"constraint"`
	Optional      bool      `db:"optional"`
	CreatedAt     time.Time `db:"created_at"`
}

// ConflictRule records a mutual exclusion between two packages.
type ConflictRule struct {
	ID         int64     `db:"id"`
	PackageAID int64     `db:"package_a_id"`
	PackageBID int64     `db:"package_b_id"`
	Reason     string    `db:"reason"`
	CreatedAt  time.Time `db:"created_at"`
}

// ResolutionRequest is one submitted manifest hash-addressed resolution.
type ResolutionRequest struct {
	ID           int64      `db:"id"`
	RequestHash  string     `db:"request_hash"`
	ManifestJSON string     `db:"manifest_json"`
	Status       Status     `db:"status"`
	CreatedAt    time.Time  `db:"created_at"`
	ResolvedAt   *time.Time `db:"resolved_at"`
}

// ResolutionNode records a selected version in a resolution graph.
type ResolutionNode struct {
	ID               int64     `db:"id"`
	RequestID        int64     `db:"request_id"`
	PackageVersionID int64     `db:"package_version_id"`
	Depth            int       `db:"depth"`
	CreatedAt        time.Time `db:"created_at"`
}

// ResolutionEdge records an edge in a resolution graph.
type ResolutionEdge struct {
	ID         int64     `db:"id"`
	RequestID  int64     `db:"request_id"`
	FromNodeID int64     `db:"from_node_id"`
	ToNodeID   int64     `db:"to_node_id"`
	CreatedAt  time.Time `db:"created_at"`
}

// ConflictRecord persists a conflict chain for a failed resolution.
type ConflictRecord struct {
	ID        int64     `db:"id"`
	RequestID int64     `db:"request_id"`
	ChainJSON string    `db:"chain_json"`
	Message   string    `db:"message"`
	CreatedAt time.Time `db:"created_at"`
}

// ResolutionTask is a persistent retry job for a transiently failed resolution.
type ResolutionTask struct {
	ID          int64     `db:"id"`
	RequestID   int64     `db:"request_id"`
	Attempts    int       `db:"attempts"`
	MaxAttempts int       `db:"max_attempts"`
	NextRetryAt time.Time `db:"next_retry_at"`
	LastError   string    `db:"last_error"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// ChangeLog is an append-only audit record for a business mutation.
type ChangeLog struct {
	ID         int64     `db:"id"`
	EntityType string    `db:"entity_type"`
	EntityID   int64     `db:"entity_id"`
	Action     string    `db:"action"`
	Detail     string    `db:"detail"`
	CreatedAt  time.Time `db:"created_at"`
}

// PoolStats describes the live SQLite connection pool.
type PoolStats struct {
	OpenConnections int `json:"open_connections"`
	InUse           int `json:"in_use"`
	Idle            int `json:"idle"`
	MaxOpenConns    int `json:"max_open_conns"`
}
