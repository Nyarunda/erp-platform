// Package server answers web requests: the API under /api/ and the Vue pages for everything else.
package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/nyarunda/erp-platform/internal/access"
)

// Database is what the server needs to know about the database.
type Database interface {
	Ping(context.Context) error
}

// New returns the handler for all requests. pages holds the built Vue files.
func New(db Database, users *access.Service, pages fs.FS) http.Handler {
	mux := http.NewServeMux()
	a := &api{access: users, wrong: newLimit(maxWrong, wrongPeriod), postings: newLimit(maxPostings, postingPeriod),
		batchPostings: newLimit(maxBatchPostings, postingPeriod)}
	a.accessRoutes(mux)
	a.financeRoutes(mux)
	a.approvalRoutes(mux)
	a.journalRoutes(mux)
	a.ledgerRoutes(mux)
	a.reportRoutes(mux)
	a.subAccountRoutes(mux)
	a.policyRoutes(mux)
	mux.HandleFunc("GET /api/health", health(db))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "This address does not exist.")
	})
	mux.HandleFunc("/", servePages(pages))
	otherSites := http.NewCrossOriginProtection()
	otherSites.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "This request came from another website, so it was stopped.")
	}))
	return securityHeaders(recoverPanics(otherSites.Handler(mux)))
}

type healthStatus struct {
	Server   string `json:"server"`
	Database string `json:"database"`
}

func health(db Database) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			slog.Error("the database does not answer", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, healthStatus{Server: "ok", Database: "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, healthStatus{Server: "ok", Database: "ok"})
	}
}

// servePages sends a built file, or the start page for addresses that Vue Router handles.
func servePages(pages fs.FS) http.HandlerFunc {
	files := http.FileServerFS(pages)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(pages, name); err == nil && !info.IsDir() && name != "index.html" {
			if strings.HasPrefix(name, "assets/") {
				// The build puts a fingerprint in these names, so they never change.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" && name != "index.html" {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		page, err := fs.ReadFile(pages, "index.html")
		if err != nil {
			slog.Error("the pages are not built into the program", "error", err)
			http.Error(w, "The pages are not available.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// recoverPanics logs the detail and tells the user only that something went wrong.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				slog.Error("a request failed", "path", r.URL.Path, "error", p)
				writeError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("the answer could not be sent", "error", err)
	}
}
