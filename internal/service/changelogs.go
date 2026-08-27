package service

import (
	"context"
	"strconv"

	"github.com/example/pkgdep/internal/model"
)

// ChangeLogPage is a paginated audit trail page.
type ChangeLogPage struct {
	Items []model.ChangeLog `json:"items"`
	Total int               `json:"total"`
	Page  int               `json:"page"`
}

// ListChangeLogs returns paginated audit records with optional entity filters.
func (s *Service) ListChangeLogs(ctx context.Context, entityType, entityIDStr string, page, pageSize int) (*ChangeLogPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	var entityID int64
	haveID := false
	if entityIDStr != "" {
		if v, err := strconv.ParseInt(entityIDStr, 10, 64); err == nil {
			entityID = v
			haveID = true
		}
	}
	items, countCtx, release, err := s.store.ListChangeLogs(ctx, entityType, entityID, haveID, pageSize, offset)
	if err != nil {
		return nil, err
	}
	release()
	total, err := s.store.CountChangeLogs(countCtx, entityType, entityID, haveID)
	if err != nil {
		return nil, err
	}
	return &ChangeLogPage{Items: items, Total: total, Page: page}, nil
}
