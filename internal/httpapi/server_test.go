package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/example/pkgdep/internal/service"
	"github.com/example/pkgdep/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc := service.New(st)
	return NewServer(svc)
}

func do(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestHealthz(t *testing.T) {
	h := newTestServer(t)
	code, body := do(t, h, http.MethodGet, "/healthz", "")
	if code != http.StatusOK {
		t.Fatalf("code=%d body=%v", code, body)
	}
	if body["status"] != "ok" || body["db"] != "up" {
		t.Fatalf("unexpected body: %v", body)
	}
}

func TestPackageLifecycle(t *testing.T) {
	h := newTestServer(t)
	code, _ := do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"foo"}`)
	if code != http.StatusCreated {
		t.Fatalf("create code=%d", code)
	}
	// Duplicate -> 409
	code, body := do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"foo"}`)
	if code != http.StatusConflict {
		t.Fatalf("dup code=%d body=%v", code, body)
	}
	// Invalid name -> 400
	code, _ = do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"Foo"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid name code=%d", code)
	}
}

func TestListPackagesIdenticalPageOneRequestsAreStable(t *testing.T) {
	h := newTestServer(t)
	for _, name := range []string{"delta", "alpha", "charlie", "bravo"} {
		requestBody, err := json.Marshal(map[string]string{"name": name})
		if err != nil {
			t.Fatalf("marshal create request for %q: %v", name, err)
		}
		code, body := do(t, h, http.MethodPost, "/api/v1/packages", string(requestBody))
		if code != http.StatusCreated {
			t.Fatalf("create %q code=%d body=%v", name, code, body)
		}
	}

	type pageResponse struct {
		Packages []json.RawMessage `json:"packages"`
		Page     int               `json:"page"`
		PageSize int               `json:"page_size"`
	}
	requestPage := func() (int, pageResponse) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/packages?page=1&page_size=2", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var response pageResponse
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode package page response: %v; body=%q", err, w.Body.String())
		}
		return w.Code, response
	}

	firstCode, first := requestPage()
	secondCode, second := requestPage()
	if firstCode != http.StatusOK || secondCode != http.StatusOK {
		t.Fatalf("identical list requests returned codes %d and %d", firstCode, secondCode)
	}
	if first.Page != 1 || first.PageSize != 2 || second.Page != 1 || second.PageSize != 2 {
		t.Fatalf("unexpected pagination metadata: first=%+v second=%+v", first, second)
	}

	packageNames := func(packages []json.RawMessage) []string {
		t.Helper()
		names := make([]string, 0, len(packages))
		for _, raw := range packages {
			var item struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatalf("decode listed package: %v; package=%q", err, raw)
			}
			names = append(names, item.Name)
		}
		return names
	}

	wantNames := []string{"alpha", "bravo"}
	if got := packageNames(first.Packages); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("first request packages=%v, want page 1 packages=%v", got, wantNames)
	}
	if got := packageNames(second.Packages); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("second identical request packages=%v, want page 1 packages=%v", got, wantNames)
	}
	if !reflect.DeepEqual(first.Packages, second.Packages) {
		t.Fatalf("identical page 1 requests returned different packages: first=%s second=%s", first.Packages, second.Packages)
	}
}

func TestVersionAndResolution(t *testing.T) {
	h := newTestServer(t)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"lib"}`)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"app"}`)
	code, _ := do(t, h, http.MethodPost, "/api/v1/packages/lib/versions", `{"version":"1.0.0","dependencies":[]}`)
	if code != http.StatusCreated {
		t.Fatalf("lib version code=%d", code)
	}
	code, _ = do(t, h, http.MethodPost, "/api/v1/packages/app/versions", `{"version":"1.0.0","dependencies":[{"to":"lib","constraint":">=1.0.0","optional":false}]}`)
	if code != http.StatusCreated {
		t.Fatalf("app version code=%d", code)
	}
	// Invalid constraint -> 422
	code, _ = do(t, h, http.MethodPost, "/api/v1/packages/app/versions", `{"version":"2.0.0","dependencies":[{"to":"lib","constraint":"bad","optional":false}]}`)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("bad constraint code=%d", code)
	}
	// Resolve
	code, body := do(t, h, http.MethodPost, "/api/v1/resolutions", `{"manifest":{"requirements":[{"name":"app","constraint":"^1.0.0"}]}}`)
	if code != http.StatusCreated {
		t.Fatalf("resolve code=%d body=%v", code, body)
	}
	id := int64(body["request_id"].(float64))
	code, _ = do(t, h, http.MethodGet, "/api/v1/resolutions/"+itoa(int(id)), "")
	if code != http.StatusOK {
		t.Fatalf("get resolution code=%d", code)
	}
	// Missing package -> 404
	code, _ = do(t, h, http.MethodGet, "/api/v1/resolutions/99999", "")
	if code != http.StatusNotFound {
		t.Fatalf("missing code=%d", code)
	}
}

func TestStatsEndpoint(t *testing.T) {
	h := newTestServer(t)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"foo"}`)
	code, body := do(t, h, http.MethodGet, "/api/v1/stats", "")
	if code != http.StatusOK {
		t.Fatalf("stats code=%d body=%v", code, body)
	}
	if _, ok := body["packages"]; !ok {
		t.Fatalf("expected packages field: %v", body)
	}
	if _, ok := body["pool"]; !ok {
		t.Fatalf("expected pool field: %v", body)
	}
}

func TestConflictChainEndpoint(t *testing.T) {
	h := newTestServer(t)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"x"}`)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"y"}`)
	do(t, h, http.MethodPost, "/api/v1/packages/x/versions", `{"version":"1.0.0","dependencies":[]}`)
	do(t, h, http.MethodPost, "/api/v1/packages/y/versions", `{"version":"1.0.0","dependencies":[]}`)
	do(t, h, http.MethodPost, "/api/v1/conflicts", `{"package_a":"x","package_b":"y","reason":"mutual"}`)
	code, body := do(t, h, http.MethodPost, "/api/v1/resolutions", `{"manifest":{"requirements":[{"name":"x","constraint":"1.0.0"},{"name":"y","constraint":"1.0.0"}]}}`)
	if code != http.StatusCreated {
		t.Fatalf("resolve code=%d body=%v", code, body)
	}
	id := int64(body["request_id"].(float64))
	code, chain := do(t, h, http.MethodGet, "/api/v1/conflicts/"+itoa(int(id)), "")
	if code != http.StatusOK {
		t.Fatalf("conflict chain code=%d body=%v", code, chain)
	}
	if _, ok := chain["chain"]; !ok {
		t.Fatalf("expected chain field: %v", chain)
	}
	// Non-conflicted request returns 404.
	code, _ = do(t, h, http.MethodGet, "/api/v1/conflicts/99999", "")
	if code != http.StatusNotFound {
		t.Fatalf("missing conflict chain code=%d", code)
	}
}

func TestListResolutionsFilterSort(t *testing.T) {
	h := newTestServer(t)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"lib"}`)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"app"}`)
	do(t, h, http.MethodPost, "/api/v1/packages/lib/versions", `{"version":"1.0.0","dependencies":[]}`)
	do(t, h, http.MethodPost, "/api/v1/packages/app/versions", `{"version":"1.0.0","dependencies":[{"to":"lib","constraint":"1.0.0"}]}`)
	do(t, h, http.MethodPost, "/api/v1/resolutions", `{"manifest":{"requirements":[{"name":"app","constraint":"1.0.0"}]}}`)
	// Filter by package.
	code, body := do(t, h, http.MethodGet, "/api/v1/resolutions?package=app&sort=created", "")
	if code != http.StatusOK {
		t.Fatalf("list code=%d body=%v", code, body)
	}
	if _, ok := body["resolutions"]; !ok {
		t.Fatalf("expected resolutions field: %v", body)
	}
}

func TestChangeLogsEndpoint(t *testing.T) {
	h := newTestServer(t)
	do(t, h, http.MethodPost, "/api/v1/packages", `{"name":"auditme"}`)
	code, body := do(t, h, http.MethodGet, "/api/v1/changelogs", "")
	if code != http.StatusOK {
		t.Fatalf("changelogs code=%d body=%v", code, body)
	}
	cls, ok := body["change_logs"].([]any)
	if !ok || len(cls) < 1 {
		t.Fatalf("expected change_logs, got %v", body)
	}
	// Filter by entity type.
	code, body = do(t, h, http.MethodGet, "/api/v1/changelogs?entity_type=package", "")
	if code != http.StatusOK {
		t.Fatalf("filtered changelogs code=%d body=%v", code, body)
	}
	if _, ok := body["total"]; !ok {
		t.Fatalf("expected total field: %v", body)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
