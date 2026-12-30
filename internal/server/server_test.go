package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

type fakeDatabase struct{ ping func() error }

func (f fakeDatabase) Ping(context.Context) error { return f.ping() }

func get(t *testing.T, ping func() error, address string) *httptest.ResponseRecorder {
	t.Helper()
	pages := fstest.MapFS{
		"index.html":    {Data: []byte("start page")},
		"assets/app.js": {Data: []byte("script")},
	}
	w := httptest.NewRecorder()
	New(fakeDatabase{ping}, nil, pages).ServeHTTP(w, httptest.NewRequest(http.MethodGet, address, nil))
	return w
}

func working() error { return nil }

func TestHealth(t *testing.T) {
	w := get(t, working, "/api/health")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"server":"ok","database":"ok"}` {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestHealthDatabaseDown(t *testing.T) {
	w := get(t, func() error { return errors.New("dial tcp 10.0.0.5:5432: refused") }, "/api/health")
	if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != `{"server":"ok","database":"unavailable"}` {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestPanicShowsNoDetail(t *testing.T) {
	w := get(t, func() error { panic("secret detail") }, "/api/health")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestPages(t *testing.T) {
	for _, c := range []struct {
		address string
		status  int
		body    string
	}{
		{"/", 200, "start page"},
		{"/index.html", 200, "start page"},
		{"/finance/journals", 200, "start page"}, // Vue Router shows the page
		{"/assets", 200, "start page"},           // no file list
		{"/assets/app.js", 200, "script"},
		{"/assets/old.js", 404, "Not found"},
		{"/api/unknown", 404, "does not exist"},
	} {
		w := get(t, working, c.address)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s: got %d %s", c.address, w.Code, w.Body)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: no content security policy", c.address)
		}
	}
}
