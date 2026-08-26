package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestHTTPCreateVersionPersistsDependenciesBeforeResponse(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	lib, err := svc.CreatePackage(ctx, "lib")
	if err != nil {
		t.Fatal(err)
	}
	app, err := svc.CreatePackage(ctx, "app")
	if err != nil {
		t.Fatal(err)
	}

	type dependencyJSON struct {
		ToPackageID int64  `json:"to_package_id"`
		Constraint  string `json:"constraint"`
		Optional    bool   `json:"optional"`
	}
	type versionJSON struct {
		Version      string           `json:"version"`
		Dependencies []dependencyJSON `json:"dependencies"`
	}
	type versionsJSON struct {
		Versions []versionJSON `json:"versions"`
	}

	responseFlushed := make(chan struct{})
	allowPostReturn := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/packages/app/versions":
			var input struct {
				Version      string     `json:"version"`
				Dependencies []DepInput `json:"dependencies"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if _, err := svc.CreateVersion(r.Context(), "app", input.Version, input.Dependencies); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			w.WriteHeader(http.StatusCreated)
			flusher, ok := w.(http.Flusher)
			if !ok {
				http.Error(w, "response writer cannot flush", http.StatusInternalServerError)
				return
			}
			flusher.Flush()
			close(responseFlushed)
			<-allowPostReturn

		case r.Method == http.MethodGet && r.URL.Path == "/packages/app/versions":
			versions, err := svc.Store().ListVersions(r.Context(), app.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			output := versionsJSON{Versions: make([]versionJSON, 0, len(versions))}
			for _, version := range versions {
				deps, err := svc.Store().ListDependencies(r.Context(), version.ID)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				item := versionJSON{Version: version.Version, Dependencies: make([]dependencyJSON, 0, len(deps))}
				for _, dep := range deps {
					item.Dependencies = append(item.Dependencies, dependencyJSON{
						ToPackageID: dep.ToPackageID,
						Constraint:  dep.Constraint,
						Optional:    dep.Optional,
					})
				}
				output.Versions = append(output.Versions, item)
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(output); err != nil {
				return
			}

		default:
			http.NotFound(w, r)
		}
	})

	server := httptest.NewServer(handler)
	defer server.Close()
	defer close(allowPostReturn)

	payload := []byte(`{"version":"1.0.0","dependencies":[{"to":"lib","constraint":"^1.0.0","optional":false}]}`)
	type postResult struct {
		response *http.Response
		err      error
	}
	postDone := make(chan postResult, 1)
	var postWG sync.WaitGroup
	postWG.Add(1)
	go func() {
		defer postWG.Done()
		response, err := server.Client().Post(server.URL+"/packages/app/versions", "application/json", bytes.NewReader(payload))
		postDone <- postResult{response: response, err: err}
	}()

	select {
	case <-responseFlushed:
	case <-time.After(5 * time.Second):
		t.Fatal("POST handler did not flush its response")
	}

	var posted postResult
	select {
	case posted = <-postDone:
	case <-time.After(5 * time.Second):
		t.Fatal("client did not receive the flushed POST response")
	}
	postWG.Wait()
	if posted.err != nil {
		t.Fatalf("POST version: %v", posted.err)
	}
	defer posted.response.Body.Close()
	if posted.response.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(posted.response.Body)
		t.Fatalf("POST status=%d, want 201; body=%s", posted.response.StatusCode, body)
	}

	response, err := server.Client().Get(server.URL + "/packages/app/versions")
	if err != nil {
		t.Fatalf("GET versions: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("GET status=%d, want 200; body=%s", response.StatusCode, body)
	}
	var got versionsJSON
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if len(got.Versions) != 1 || got.Versions[0].Version != "1.0.0" {
		t.Fatalf("versions=%+v, want exactly app@1.0.0", got.Versions)
	}
	deps := got.Versions[0].Dependencies
	if len(deps) != 1 {
		t.Fatalf("dependencies=%+v, want exactly one dependency after POST returned 201", deps)
	}
	want := dependencyJSON{ToPackageID: lib.ID, Constraint: "^1.0.0", Optional: false}
	if deps[0] != want {
		t.Fatalf("dependency=%+v, want %+v", deps[0], want)
	}
}
