package httpapi

import (
	"net/http"
	"strconv"

	"github.com/example/pkgdep/internal/errcode"
)

// handleChangeLogs serves the append-only audit trail.
func (s *Server) handleChangeLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
		return
	}
	q := r.URL.Query()
	entityType := q.Get("entity_type")
	entityID := q.Get("entity_id")
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	out, err := s.svc.ListChangeLogs(r.Context(), entityType, entityID, page, pageSize)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"change_logs": out.Items,
		"total":       out.Total,
		"page":        out.Page,
		"page_size":   pageSize,
	})
}
