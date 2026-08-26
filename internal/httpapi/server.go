package httpapi

import (
	"net/http"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/service"
)

// Server wires HTTP handlers to the service.
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// NewServer constructs a Server with all routes registered.
func NewServer(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealthz)
	s.mux.HandleFunc("/api/v1/resolutions", s.handleResolutions)
	s.mux.HandleFunc("/api/v1/resolutions/", s.handleResolutionByID)
	s.mux.HandleFunc("/api/v1/packages", s.handlePackages)
	s.mux.HandleFunc("/api/v1/packages/", s.handlePackageVersions)
	s.mux.HandleFunc("/api/v1/conflicts", s.handleConflicts)
	s.mux.HandleFunc("/api/v1/conflicts/", s.handleConflictChain)
	s.mux.HandleFunc("/api/v1/stats", s.handleStats)
	s.mux.HandleFunc("/api/v1/changelogs", s.handleChangeLogs)
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	loggingMiddleware(s.mux).ServeHTTP(w, r)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
		return
	}
	if err := s.svc.Store().Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "error",
			"db":     "down",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "db": "up"})
}
