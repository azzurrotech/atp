package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azzurrotech/atp/internal/config"
	"github.com/azzurrotech/atp/internal/security"
)

func newHandler(t *testing.T, mutate func(*config.Config)) http.Handler {
	t.Helper()
	cfg := config.Default()
	if mutate != nil {
		mutate(cfg)
	}
	s, err := New(cfg, "test")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s.Handler()
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://atp.test"+target, nil)
	req.RemoteAddr = "10.0.0.1:54321"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestIndexRendersServiceCards(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q, want text/html", ct)
	}
	body := w.Body.String()
	for _, want := range []string{"Example Web App", "/3000/", "quick-redirect"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing %q", want)
		}
	}
}

func TestRedirectPreservesPathAndQuery(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/3000/a/b?x=1&y=2")
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", w.Code)
	}
	loc := w.Header().Get("Location")
	if loc != "http://localhost:3000/a/b?x=1&y=2" {
		t.Fatalf("Location = %q", loc)
	}
}

func TestRedirectPortRoot(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/3000")
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "http://localhost:3000/" {
		t.Fatalf("Location = %q", loc)
	}
}

func TestRedirectDisallowedPort(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/9999/x")
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

func TestRedirectSelfLoopBlocked(t *testing.T) {
	h := newHandler(t, func(c *config.Config) {
		c.Services = append(c.Services, config.Service{Name: "Self", Port: 8080})
	})
	w := do(t, h, http.MethodGet, "/8080/x")
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (self loop)", w.Code)
	}
}

func TestRedirectInvalidPortIsNotFound(t *testing.T) {
	h := newHandler(t, nil)
	for _, target := range []string{"/abc", "/12.5/x"} {
		w := do(t, h, http.MethodGet, target)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", target, w.Code)
		}
	}
}

func TestRedirectStatusConfigurable(t *testing.T) {
	h := newHandler(t, func(c *config.Config) { c.RedirectStatus = http.StatusFound })
	w := do(t, h, http.MethodGet, "/3000/")
	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", w.Code)
	}
}

func TestServicesAPI(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/api/v1/services")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var payload struct {
		Services       []map[string]any `json:"services"`
		TargetHost     string           `json:"target_host"`
		RedirectStatus int              `json:"redirect_status"`
	}
	if err := json.NewDecoder(w.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Services) == 0 || payload.TargetHost != "localhost" || payload.RedirectStatus != 307 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestHealthEndpoints(t *testing.T) {
	h := newHandler(t, nil)
	for _, path := range []string{"/healthz", "/readyz"} {
		w := do(t, h, http.MethodGet, path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, w.Code)
		}
		var body map[string]string
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil || body["status"] != "ok" {
			t.Fatalf("%s: unexpected body %q", path, w.Body.String())
		}
	}
}

func TestOpenAPIServed(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/openapi.json")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var spec struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
	}
	if err := json.NewDecoder(w.Body).Decode(&spec); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if spec.OpenAPI != "3.1.0" || !strings.Contains(spec.Info.Title, "atp") {
		t.Fatalf("unexpected spec: %+v", spec)
	}
}

func TestStaticAssets(t *testing.T) {
	h := newHandler(t, nil)
	cases := []struct {
		path string
		want string
	}{
		{"/static/style.css", "text/css"},
		{"/static/app.js", "text/javascript"},
		{"/static/favicon.svg", "image/svg+xml"},
	}
	for _, tc := range cases {
		w := do(t, h, http.MethodGet, tc.path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", tc.path, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.want) {
			t.Fatalf("%s: content type = %q, want prefix %q", tc.path, ct, tc.want)
		}
	}

	// Path traversal attempts must not escape the static tree.
	w := do(t, h, http.MethodGet, "/static/..%2fmain.go")
	if w.Code != http.StatusNotFound {
		t.Fatalf("traversal: status = %d, want 404", w.Code)
	}
}

func TestSecurityHeadersPresent(t *testing.T) {
	h := newHandler(t, nil)
	w := do(t, h, http.MethodGet, "/")
	hdr := w.Header()
	if got := hdr.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") || !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("CSP = %q", got)
	}
	if got := hdr.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := hdr.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := hdr.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if got := hdr.Get("Strict-Transport-Security"); !strings.Contains(got, "max-age") {
		t.Fatalf("HSTS = %q", got)
	}
}

func TestCORS(t *testing.T) {
	h := newHandler(t, nil)

	// Allowed origin: preflight succeeds.
	req := httptest.NewRequest(http.MethodOptions, "http://atp.test/api/v1/services", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	req.Header.Set("Access-Control-Request-Method", "GET")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8080" {
		t.Fatalf("ACAO = %q", got)
	}

	// Disallowed origin: no CORS grant.
	req2 := httptest.NewRequest(http.MethodOptions, "http://atp.test/api/v1/services", nil)
	req2.Header.Set("Origin", "http://evil.example")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req2)
	if got := w2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected ACAO for disallowed origin: %q", got)
	}
}

func TestRateLimitReturns429(t *testing.T) {
	h := newHandler(t, func(c *config.Config) {
		c.Security.RateLimit = config.RateLimit{RPS: 1, Burst: 1}
	})
	if w := do(t, h, http.MethodGet, "/healthz"); w.Code != http.StatusOK {
		t.Fatalf("first request status = %d, want 200", w.Code)
	}
	w := do(t, h, http.MethodGet, "/healthz")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request status = %d, want 429", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After on 429")
	}
}

func TestPanicRecovery(t *testing.T) {
	// A handler that panics must not take down the process.
	cfg := config.Default()
	panicker := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") })
	h := security.Middleware(cfg, nil, panicker)

	w := do(t, h, http.MethodGet, "/anything")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}
