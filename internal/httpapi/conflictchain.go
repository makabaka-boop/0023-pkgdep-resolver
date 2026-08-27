package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/example/pkgdep/internal/errcode"
)

// handleConflictChain serves GET requests for the structured conflict chain
// of a single request or the listing of all conflict chains.
func (s *Server) handleConflictChain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
		return
	}
	suffix := strings.TrimPrefix(r.URL.Path, "/api/v1/conflicts/")
	if suffix == "" {
		s.listConflictChains(w, r)
		return
	}
	id, err := strconv.ParseInt(suffix, 10, 64)
	if err != nil {
		writeError(w, errcode.New(errcode.InvalidInput, "invalid resolution id"))
		return
	}
	chain, err := s.svc.GetConflictChain(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chain)
}

func (s *Server) listConflictChains(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pkg := q.Get("package")
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	chains, err := s.svc.ListConflictChains(r.Context(), pkg, page, pageSize)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"conflict_chains": chains,
		"page":            page,
		"page_size":       pageSize,
		"package":         pkg,
	})
}
