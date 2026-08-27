package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// EnqueueTask creates a retry task for a request, or resets an existing one.
// It also transitions the request to failed so the worker can later retry it.
func (s *Store) EnqueueTask(ctx context.Context, requestID int64, maxAttempts int, backoff time.Duration, lastErr string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	next := time.Now().UTC().Add(backoff)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO resolution_tasks(request_id, attempts, max_attempts, next_retry_at, last_error, created_at, updated_at)
		VALUES(?,0,?,?,?,?,?)
		ON CONFLICT(request_id) DO UPDATE SET
			attempts=attempts+1,
			next_retry_at=excluded.next_retry_at,
			last_error=excluded.last_error,
			updated_at=excluded.updated_at`,
		requestID, maxAttempts, next.Format(time.RFC3339Nano), lastErr, now(), now()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE resolution_requests SET status = ? WHERE id = ?`,
		string(model.StatusFailed), requestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"resolution_task", requestID, "enqueue", lastErr, now()); err != nil {
		return err
	}
	return tx.Commit()
}

// DueTasks returns tasks whose retry time has elapsed, up to limit.
func (s *Store) DueTasks(ctx context.Context, limit int) ([]model.ResolutionTask, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, request_id, attempts, max_attempts, next_retry_at, COALESCE(last_error,''), created_at, updated_at
		FROM resolution_tasks
		WHERE next_retry_at <= ?
		ORDER BY next_retry_at
		LIMIT ?`, now(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ResolutionTask
	for rows.Next() {
		var t model.ResolutionTask
		var nra, ca, ua string
		if err := rows.Scan(&t.ID, &t.RequestID, &t.Attempts, &t.MaxAttempts, &nra, &t.LastError, &ca, &ua); err != nil {
			return nil, err
		}
		t.NextRetryAt, _ = time.Parse(time.RFC3339Nano, nra)
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ua)
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTask returns the task for a request, if any.
func (s *Store) GetTask(ctx context.Context, requestID int64) (*model.ResolutionTask, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, request_id, attempts, max_attempts, next_retry_at, COALESCE(last_error,''), created_at, updated_at
		FROM resolution_tasks WHERE request_id = ?`, requestID)
	var t model.ResolutionTask
	var nra, ca, ua string
	if err := row.Scan(&t.ID, &t.RequestID, &t.Attempts, &t.MaxAttempts, &nra, &t.LastError, &ca, &ua); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	t.NextRetryAt, _ = time.Parse(time.RFC3339Nano, nra)
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ua)
	return &t, nil
}

// BumpTask increments the attempt counter and schedules the next retry.
func (s *Store) BumpTask(ctx context.Context, id int64, backoff time.Duration, lastErr string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE resolution_tasks
		SET attempts = attempts + 1,
			next_retry_at = ?,
			last_error = ?,
			updated_at = ?
		WHERE id = ?`,
		time.Now().UTC().Add(backoff).Format(time.RFC3339Nano), lastErr, now(), id)
	return err
}

// DropTask removes a completed task (either success or exhausted attempts).
func (s *Store) DropTask(ctx context.Context, requestID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM resolution_tasks WHERE request_id = ?`, requestID)
	return err
}

// CountActiveTasks returns the number of pending retry tasks.
func (s *Store) CountActiveTasks(ctx context.Context) int {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resolution_tasks`).Scan(&n); err != nil {
		return 0
	}
	return n
}
