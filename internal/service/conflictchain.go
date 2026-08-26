package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/model"
	"github.com/example/pkgdep/internal/resolver"
)

// ConflictChain is a structured view of a conflict record for querying.
type ConflictChain struct {
	RequestID int64                `json:"request_id"`
	Message   string               `json:"message"`
	Chain     []resolver.ChainLink `json:"chain"`
	CreatedAt string               `json:"created_at"`
}

// GetConflictChain returns the structured conflict chain for a request,
// or a 404-style error if the request has no conflict record.
func (s *Service) GetConflictChain(ctx context.Context, id int64) (*ConflictChain, error) {
	req, err := s.store.GetResolutionByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errcode.New(errcode.NotFound, "resolution not found")
		}
		return nil, err
	}
	if req.Status != model.StatusConflicted {
		return nil, errcode.New(errcode.NotFound, "resolution is not conflicted")
	}
	rec, err := s.store.GetConflictRecord(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errcode.New(errcode.NotFound, "conflict record not found")
		}
		return nil, err
	}
	chain, err := resolver.UnmarshalChain(rec.ChainJSON)
	if err != nil {
		return nil, errcode.New(errcode.Internal, "failed to decode conflict chain")
	}
	return &ConflictChain{
		RequestID: id,
		Message:   rec.Message,
		Chain:     chain,
		CreatedAt: rec.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// ListConflictChains returns conflict chains for conflicted requests,
// optionally filtered by a participating package name, in newest-first order.
func (s *Service) ListConflictChains(ctx context.Context, packageName string, page, pageSize int) ([]ConflictChain, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	records, err := s.store.ListConflictRecords(ctx, packageName, pageSize, offset)
	if err != nil {
		return nil, err
	}
	out := make([]ConflictChain, 0, len(records))
	for _, rec := range records {
		chain, err := resolver.UnmarshalChain(rec.ChainJSON)
		if err != nil {
			continue
		}
		out = append(out, ConflictChain{
			RequestID: rec.RequestID,
			Message:   rec.Message,
			Chain:     chain,
			CreatedAt: rec.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return out, nil
}
