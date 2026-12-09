// Package server wires the atp HTTP application: dashboard UI, JSON API,
// OpenAPI document, static assets and the port-prefixed redirect routes.
package server

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/azzurrotech/atp/internal/config"
	"github.com/azzurrotech/atp/internal/ratelimit"
	"github.com/azzurrotech/atp/internal/redirect"
	"github.com/azzurrotech/atp/internal/security"
	"github.com/azzurrotech/atp/openapi"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed web/static/*
var staticFS embed.FS

// Server holds the immutable pieces of the application.
type Server struct {
	cfg        *config.Config
	version    string
	limiter    *ratelimit.Limiter
	pages      *template.Template
	redirector *redirect.Builder
}

// New validates cfg and constructs the server (no listener is started).
func New(cfg *config.Config, version string) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	pages, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:        cfg,
		version:    version,
		limiter:    ratelimit.New(cfg.Security.RateLimit.RPS, cfg.Security.RateLimit.Burst),
		pages:      pages,
		redirector: redirect.NewBuilder(cfg.TargetHost, cfg.EffectiveAllowedPorts(), cfg.SelfPort()),
	}, nil
}

// Handler returns the fully-middleware-chained HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /docs", s.handleDocs)
	mux.HandleFunc("GET /api/v1/services", s.handleServicesAPI)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleHealth)
	mux.HandleFunc("GET /openapi.json", s.handleOpenAPI)
	mux.HandleFunc("GET /static/", s.handleStatic)

	// Core feature: the port number comes BEFORE the target URL.
	mux.HandleFunc("GET /{port}", s.handleRedirect)
	mux.HandleFunc("GET /{port}/{rest...}", s.handleRedirect)

	return security.Middleware(s.cfg, s.limiter, mux)
}

type pageData struct {
	Title       string
	Description string
	Version     string
	Base        string
	Services    []ServiceView
	DocsJS      bool
}

// ServiceView is the shape the dashboard template renders.
type ServiceView struct {
	Name        string
	Port        int
	Description string
	URL         string
}

func (s *Server) serviceViews() []ServiceView {
	views := make([]ServiceView, 0, len(s.cfg.Services))
	for _, sv := range s.cfg.Services {
		views = append(views, ServiceView{
			Name:        displayName(sv),
			Port:        sv.Port,
			Description: sv.Description,
			URL:         "http://" + hostPort(s.cfg.TargetHost, sv.Port),
		})
	}
	return views
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("atp: rendering %s: %v", name, err)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.render(w, "layout", pageData{
		Title:       "Dashboard",
		Description: "atp — one entry point for every localhost service",
		Version:     s.version,
		Base:        "http://" + r.Host,
		Services:    s.serviceViews(),
	})
}

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	s.render(w, "layout", pageData{
		Title:       "API Reference",
		Description: "atp API reference rendered from the OpenAPI document",
		Version:     s.version,
		DocsJS:      true,
	})
}

func (s *Server) handleServicesAPI(w http.ResponseWriter, r *http.Request) {
	type apiService struct {
		Name        string `json:"name"`
		Port        int    `json:"port"`
		Description string `json:"description,omitempty"`
		URL         string `json:"url"`
	}
	services := make([]apiService, 0, len(s.cfg.Services))
	for _, sv := range s.cfg.Services {
		services = append(services, apiService{
			Name:        displayName(sv),
			Port:        sv.Port,
			Description: sv.Description,
			URL:         "http://" + hostPort(s.cfg.TargetHost, sv.Port),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"services":        services,
		"target_host":     s.cfg.TargetHost,
		"redirect_status": s.cfg.RedirectStatus,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.version})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	data := openapi.Spec
	if len(data) == 0 {
		log.Printf("atp: embedded openapi spec missing")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/static/")
	if p == "" || strings.Contains(p, "..") || strings.HasPrefix(p, "/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	data, err := staticFS.ReadFile("web/static/" + p)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if ct := mime.TypeByExtension("." + ext(p)); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleRedirect(w http.ResponseWriter, r *http.Request) {
	portSeg := r.PathValue("port")
	restEscaped := ""
	if ep := r.URL.EscapedPath(); strings.HasPrefix(ep, "/"+portSeg+"/") {
		restEscaped = strings.TrimPrefix(ep, "/"+portSeg+"/")
	}
	target, err := s.redirector.Build(portSeg, restEscaped, r.URL.RawQuery)
	switch {
	case errors.Is(err, redirect.ErrInvalidPort):
		// A non-numeric single segment is simply not a route we know.
		http.NotFound(w, r)
		return
	case err != nil:
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	http.Redirect(w, r, target.String(), s.cfg.RedirectStatus)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func displayName(sv config.Service) string {
	if sv.Name != "" {
		return sv.Name
	}
	return "Service " + strconv.Itoa(sv.Port)
}

func hostPort(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func ext(p string) string {
	i := strings.LastIndexByte(p, '.')
	if i < 0 || i == len(p)-1 {
		return ""
	}
	return p[i+1:]
}
