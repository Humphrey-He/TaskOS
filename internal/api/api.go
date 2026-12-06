package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"taskos/internal/config"
	"taskos/internal/doctor"
	"taskos/internal/domain"
	"taskos/internal/policy"
	"taskos/internal/store"
)

//go:embed web/*
var web embed.FS

type Server struct {
	Store  *store.Store
	Policy policy.Policy
	Config config.Config
	Token  string
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, r *http.Request, err error) {
	code, message := domain.Code(err), "internal server error"
	var typed *domain.Error
	if errors.As(err, &typed) {
		message = typed.Message
	}
	status := http.StatusInternalServerError
	switch code {
	case "INVALID_ARGUMENT":
		status = 400
	case "UNAUTHENTICATED":
		status = 401
	case "PERMISSION_DENIED":
		status = 403
	case "NOT_FOUND":
		status = 404
	case "STATE_CONFLICT", "INTENT_MISMATCH", "RECOVERY_REQUIRED":
		status = 409
	case "BUDGET_EXCEEDED":
		status = 429
	}
	JSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message, "request_id": w.Header().Get("X-Request-ID")}})
}
func decode(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return domain.E("INVALID_ARGUMENT", "invalid, unknown, or oversized JSON fields")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return domain.E("INVALID_ARGUMENT", "expected a single JSON value")
	}
	return nil
}
func (s *Server) authorized(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
			failure(w, r, domain.E("UNAUTHENTICATED", "valid API token required"))
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, e := url.Parse(origin)
				allowed := e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host == r.Host && u.Path == ""
				for _, known := range s.Config.AllowedOrigins {
					if origin == known {
						allowed = true
					}
				}
				if !allowed {
					failure(w, r, domain.E("PERMISSION_DENIED", "cross-origin write rejected"))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/system", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, 200, map[string]any{"version": "0.0.1-m0", "doctor": doctor.Inspect(), "allowed_roots": s.Policy.Roots, "default_repository": filepath.Join(s.Config.DataDir, "fixture")})
	})
	mux.HandleFunc("GET /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		items, err := s.Store.List()
		if err != nil {
			failure(w, r, err)
			return
		}
		JSON(w, 200, items)
	})
	mux.HandleFunc("POST /api/tasks", func(w http.ResponseWriter, r *http.Request) {
		var input domain.Input
		if err := decode(w, r, &input); err != nil {
			failure(w, r, err)
			return
		}
		input, err := s.Policy.Input(input)
		if err != nil {
			failure(w, r, err)
			return
		}
		t, err := s.Store.Create(input)
		if err != nil {
			failure(w, r, err)
			return
		}
		JSON(w, 201, t)
	})
	mux.HandleFunc("GET /api/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Store.Detail(r.PathValue("id"))
		if err != nil {
			failure(w, r, err)
			return
		}
		JSON(w, 200, d)
	})
	mux.HandleFunc("POST /api/tasks/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Digest string `json:"intent_digest"`
		}
		if err := decode(w, r, &input); err != nil {
			failure(w, r, err)
			return
		}
		if err := s.Store.Approve(r.PathValue("id"), input.Digest); err != nil {
			failure(w, r, err)
			return
		}
		JSON(w, 200, map[string]string{"state": string(domain.Ready)})
	})
	mux.HandleFunc("POST /api/tasks/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var input struct{}
		if err := decode(w, r, &input); err != nil {
			failure(w, r, err)
			return
		}
		if err := s.Store.Cancel(r.PathValue("id")); err != nil {
			failure(w, r, err)
			return
		}
		JSON(w, 202, map[string]string{"status": "cancellation recorded"})
	})
	mux.HandleFunc("GET /api/artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		a, err := s.Store.Artifact(r.PathValue("id"))
		if err != nil {
			failure(w, r, err)
			return
		}
		root, err := policy.Canonical(filepath.Join(s.Config.DataDir, "artifacts"))
		if err != nil {
			failure(w, r, domain.E("ARTIFACT_CORRUPT", "artifact store unavailable"))
			return
		}
		path, err := policy.Canonical(a.Path)
		if err != nil || !policy.Within(root, path) {
			failure(w, r, domain.E("ARTIFACT_CORRUPT", "artifact path is invalid"))
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			failure(w, r, domain.E("ARTIFACT_CORRUPT", "artifact cannot be read"))
			return
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != a.Hash {
			failure(w, r, domain.E("ARTIFACT_CORRUPT", "artifact hash check failed"))
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="report-`+a.ID+`.json"`)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	root := http.NewServeMux()
	root.Handle("/api/", s.authorized(mux))
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, 200, map[string]any{"status": "ok", "stage": "M0", "arbitrary_execution": false})
	})
	files, _ := fs.Sub(web, "web")
	static := http.FileServer(http.FS(files))
	root.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		static.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", domain.ID())
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		root.ServeHTTP(w, r)
	})
}
