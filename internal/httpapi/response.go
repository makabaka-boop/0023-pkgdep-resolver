package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/example/pkgdep/internal/errcode"
)

// writeError renders the unified error response.
func writeError(w http.ResponseWriter, err error) {
	if e, ok := err.(*errcode.Error); ok {
		writeJSON(w, httpStatus(e.Code), map[string]any{"error": e})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]any{"code": errcode.Internal, "message": err.Error()},
	})
}

func httpStatus(c errcode.Code) int {
	switch c {
	case errcode.InvalidInput:
		return http.StatusBadRequest
	case errcode.NotFound:
		return http.StatusNotFound
	case errcode.Conflict:
		return http.StatusConflict
	case errcode.Unprocessable:
		return http.StatusUnprocessableEntity
	case errcode.NotReady:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// writeJSON writes a JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// decodeBody decodes a JSON request body into v.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeError(w, errcode.New(errcode.InvalidInput, "invalid request body"))
		return false
	}
	return true
}
