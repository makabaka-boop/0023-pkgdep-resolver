package httpapi

import (
	"net/http"
	"strconv"

	"github.com/example/pkgdep/internal/service"
)

// handleResolutionsList serves paginated resolution history with
// multi-dimensional filtering (status, package) and sorting.
func (s *Server) handleResolutionsList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	pkg := q.Get("package")
	sort := q.Get("sort")
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	out, err := s.svc.ListResolutionsPage(r.Context(), service.ListResolutionsInput{
		Status:   status,
		Package:  pkg,
		Sort:     sort,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"resolutions": out.Items,
		"total":       out.Total,
		"page":        out.Page,
		"page_size":   pageSize,
		"status":      status,
		"package":     pkg,
		"sort":        sort,
	})
}
