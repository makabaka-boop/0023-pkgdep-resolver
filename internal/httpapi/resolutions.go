package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/service"
	"github.com/example/pkgdep/internal/validate"
)

type createResolutionRequest struct {
	Manifest struct {
		Requirements []service.Requirement `json:"requirements"`
	} `json:"manifest"`
}

func (s *Server) handleResolutions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createResolution(w, r)
	case http.MethodGet:
		s.handleResolutionsList(w, r)
	default:
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
	}
}

func (s *Server) createResolution(w http.ResponseWriter, r *http.Request) {
	var body createResolutionRequest
	if !decodeBody(w, r, &body) {
		return
	}
	for _, req := range body.Manifest.Requirements {
		if err := validate.PackageName(req.Name); err != nil {
			writeError(w, err)
			return
		}
	}
	id, status, idempotent, err := s.svc.CreateResolution(r.Context(), body.Manifest.Requirements)
	if err != nil {
		writeError(w, err)
		return
	}
	code := http.StatusCreated
	if idempotent {
		code = http.StatusOK
	}
	writeJSON(w, code, map[string]any{
		"request_id": id,
		"status":     status,
		"idempotent": idempotent,
	})
}

func (s *Server) handleResolutionByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/v1/resolutions/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, errcode.New(errcode.InvalidInput, "invalid resolution id"))
		return
	}
	out, err := s.svc.GetResolution(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
