package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/model"
	"github.com/example/pkgdep/internal/service"
	"github.com/example/pkgdep/internal/validate"
)

func (s *Server) handlePackages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createPackage(w, r)
	case http.MethodGet:
		s.listPackages(w, r)
	default:
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
	}
}

func (s *Server) createPackage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := validate.PackageName(body.Name); err != nil {
		writeError(w, err)
		return
	}
	pkg, err := s.svc.CreatePackage(r.Context(), body.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": pkg.ID, "name": pkg.Name})
}

func (s *Server) listPackages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	_ = q
	type result struct {
		packages []model.Package
		err      error
	}
	results := make(chan result, 1)
	go func() {
		pkgs, err := s.svc.Store().ListPackages(r.Context(), pageSize, (page-1)*pageSize)
		results <- result{packages: pkgs, err: err}
	}()

	select {
	case <-r.Context().Done():
		return
	case res := <-results:
		if res.err != nil {
			writeError(w, res.err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"packages": res.packages, "page": page, "page_size": pageSize})
	}
}

type createVersionRequest struct {
	Version      string             `json:"version"`
	Dependencies []service.DepInput `json:"dependencies"`
}

func (s *Server) handlePackageVersions(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
	name = strings.TrimSuffix(name, "/versions")
	if strings.HasSuffix(r.URL.Path, "/versions") {
		name = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/packages/"), "/versions")
	}
	switch r.Method {
	case http.MethodPost:
		s.createVersion(w, r, name)
	case http.MethodGet:
		s.listVersions(w, r, name)
	default:
		writeError(w, errcode.New(errcode.InvalidInput, "method not allowed"))
	}
}

func (s *Server) createVersion(w http.ResponseWriter, r *http.Request, name string) {
	var body createVersionRequest
	if !decodeBody(w, r, &body) {
		return
	}
	if err := validate.Version(body.Version); err != nil {
		writeError(w, err)
		return
	}
	for _, d := range body.Dependencies {
		if err := validate.PackageName(d.To); err != nil {
			writeError(w, err)
			return
		}
		if err := validate.Constraint(d.Constraint); err != nil {
			writeError(w, err)
			return
		}
	}
	pv, err := s.svc.CreateVersion(r.Context(), name, body.Version, body.Dependencies)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":           pv.ID,
		"version":      pv.Version,
		"dependencies": body.Dependencies,
	})
}

func (s *Server) listVersions(w http.ResponseWriter, r *http.Request, name string) {
	pkg, err := s.svc.Store().GetPackageByName(r.Context(), name)
	if err != nil {
		writeError(w, errcode.New(errcode.NotFound, "package not found: "+name))
		return
	}
	vers, err := s.svc.Store().ListVersions(r.Context(), pkg.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	type resp struct {
		ID      int64              `json:"id"`
		Version string             `json:"version"`
		Deps    []service.DepInput `json:"dependencies"`
	}
	var out []resp
	for _, v := range vers {
		deps, _ := s.svc.Store().ListDependencies(r.Context(), v.ID)
		item := resp{ID: v.ID, Version: v.Version}
		for _, d := range deps {
			target, err := s.svc.Store().GetPackageByID(r.Context(), d.ToPackageID)
			if err != nil {
				continue
			}
			item.Deps = append(item.Deps, service.DepInput{To: target.Name, Constraint: d.Constraint, Optional: d.Optional})
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}
