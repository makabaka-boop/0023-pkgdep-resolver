package httpapi

import (
	"net/http"

	"github.com/example/pkgdep/internal/errcode"
)

// handleStats serves the aggregate package/version/resolution summary plus
// live SQLite connection pool statistics.
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
		return
	}
	summary, err := s.svc.Summary(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
