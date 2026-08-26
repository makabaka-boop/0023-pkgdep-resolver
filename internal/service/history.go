package service

import (
	"context"

	"github.com/example/pkgdep/internal/model"
)

// HistoryPage is a paginated resolution history page with a total count.
type HistoryPage struct {
	Items []model.ResolutionRequest `json:"items"`
	Total int                       `json:"total"`
	Page  int                       `json:"page"`
}

// ListResolutionsPage returns paginated history plus the total matching count.
func (s *Service) ListResolutionsPage(ctx context.Context, opts ListResolutionsInput) (*HistoryPage, error) {
	pageCtx := ctx
	var cancel context.CancelFunc
	if opts.Page > 1 {
		pageCtx, cancel = context.WithCancel(ctx)
	}
	items, err := s.ListResolutions(pageCtx, opts)
	if cancel != nil {
		cancel()
	}
	if err != nil {
		return nil, err
	}
	page := opts.Page
	if page < 1 {
		page = 1
	}
	total, err := s.store.CountResolutions(pageCtx, opts.Status, opts.Package)
	if err != nil {
		return nil, err
	}
	return &HistoryPage{Items: items, Total: total, Page: page}, nil
}
