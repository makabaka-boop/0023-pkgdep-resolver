package httpapi

import (
	"net/http"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/validate"
)

func (s *Server) handleConflicts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createConflict(w, r)
	case http.MethodGet:
		s.listConflicts(w, r)
	default:
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
	}
}

func (s *Server) createConflict(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PackageA string `json:"package_a"`
		PackageB string `json:"package_b"`
		Reason   string `json:"reason"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := validate.PackageName(body.PackageA); err != nil {
		writeError(w, err)
		return
	}
	if err := validate.PackageName(body.PackageB); err != nil {
		writeError(w, err)
		return
	}
	rule, err := s.svc.CreateConflict(r.Context(), body.PackageA, body.PackageB, body.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        rule.ID,
		"package_a": body.PackageA,
		"package_b": body.PackageB,
		"reason":    rule.Reason,
	})
}

func (s *Server) listConflicts(w http.ResponseWriter, r *http.Request) {
	rules, err := s.svc.Store().ListConflicts(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	type item struct {
		ID       int64  `json:"id"`
		PackageA string `json:"package_a"`
		PackageB string `json:"package_b"`
		Reason   string `json:"reason"`
	}
	var out []item
	for _, rule := range rules {
		pa, errA := s.svc.Store().GetPackageByID(r.Context(), rule.PackageAID)
		pb, errB := s.svc.Store().GetPackageByID(r.Context(), rule.PackageBID)
		if errA != nil || errB != nil {
			continue
		}
		out = append(out, item{ID: rule.ID, PackageA: pa.Name, PackageB: pb.Name, Reason: rule.Reason})
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": out})
}
