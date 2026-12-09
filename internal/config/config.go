// Package config defines the atp configuration schema, its defaults,
// and the automatic load-or-generate behaviour.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Service is a user-facing entry rendered as a card on the dashboard.
type Service struct {
	Name        string `json:"name"`
	Port        int    `json:"port"`
	Description string `json:"description,omitempty"`
}

// RateLimit configures the per-client token-bucket limiter (requests/second).
type RateLimit struct {
	RPS   float64 `json:"rps"`
	Burst int     `json:"burst"`
}

// Headers holds configurable response security header values.
type Headers struct {
	StrictTransportSecurity string `json:"strict_transport_security"`
	ContentSecurityPolicy   string `json:"content_security_policy"`
	FrameAncestors          string `json:"frame_ancestors"`
	ReferrerPolicy          string `json:"referrer_policy"`
}

// CORS configures which origins may read the JSON API cross-origin.
type CORS struct {
	AllowedOrigins []string `json:"allowed_origins"`
}

// Security bundles every tunable security control. This is the "specific
// format" referenced by the project requirements: atp auto-generates a file
// in exactly this shape and refuses to run with anything that fails Validate.
type Security struct {
	AllowedPorts []int     `json:"allowed_ports"`
	RateLimit    RateLimit `json:"rate_limit"`
	Headers      Headers   `json:"headers"`
	CORS         CORS      `json:"cors"`
}

// Config is the root of the JSON configuration document.
type Config struct {
	Listen         string    `json:"listen"`
	TargetHost     string    `json:"target_host"`
	RedirectStatus int       `json:"redirect_status"`
	Services       []Service `json:"services"`
	Security       Security  `json:"security"`
}

// Default returns a fully-populated, safe-by-default configuration.
func Default() *Config {
	return &Config{
		Listen:         "127.0.0.1:8080",
		TargetHost:     "localhost",
		RedirectStatus: http.StatusTemporaryRedirect,
		Services: []Service{
			{Name: "Example Web App", Port: 3000, Description: "A sample service card. Replace with your own services."},
			{Name: "Example API", Port: 8081, Description: "Another sample service card."},
		},
		Security: Security{
			// Empty AllowedPorts means "derive from Services".
			AllowedPorts: []int{},
			RateLimit:    RateLimit{RPS: 100, Burst: 200},
			Headers: Headers{
				StrictTransportSecurity: "max-age=31536000; includeSubDomains",
				ContentSecurityPolicy:   "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
				FrameAncestors:          "'none'",
				ReferrerPolicy:          "no-referrer",
			},
			CORS: CORS{
				AllowedOrigins: []string{"http://localhost:8080", "http://127.0.0.1:8080"},
			},
		},
	}
}

// Validate ensures the configuration is safe and internally consistent.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("config: nil config")
	}
	host, portStr, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("config: listen %q is not a valid host:port", c.Listen)
	}
	if host == "unix" || host == "unix:" {
		return errors.New("config: unix sockets are not supported")
	}
	if _, err := strconv.Atoi(portStr); err != nil {
		return fmt.Errorf("config: listen port %q is not numeric", portStr)
	}
	if c.TargetHost == "" || strings.ContainsAny(c.TargetHost, " :/\t\"'") {
		return errors.New(`config: target_host must be a plain hostname without scheme, port or spaces`)
	}
	switch c.RedirectStatus {
	case http.StatusMovedPermanently, http.StatusFound,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return fmt.Errorf("config: redirect_status %d must be one of 301, 302, 307, 308", c.RedirectStatus)
	}
	for i, s := range c.Services {
		if s.Port < 1 || s.Port > 65535 {
			return fmt.Errorf("config: services[%d] port %d out of range", i, s.Port)
		}
	}
	for _, p := range c.Security.AllowedPorts {
		if p < 1 || p > 65535 {
			return fmt.Errorf("config: allowed_ports entry %d out of range", p)
		}
	}
	if c.Security.RateLimit.RPS <= 0 || c.Security.RateLimit.Burst < 1 {
		return errors.New("config: security.rate_limit requires rps > 0 and burst >= 1")
	}
	return nil
}

// SelfPort returns the port atp itself listens on, used to block redirect
// loops back into atp. Returns 0 when it cannot be determined.
func (c *Config) SelfPort() int {
	_, portStr, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return 0
	}
	p, _ := strconv.Atoi(portStr)
	return p
}

// EffectiveAllowedPorts resolves the redirect allowlist. An explicitly set
// security.allowed_ports list wins; otherwise it is derived from Services.
func (c *Config) EffectiveAllowedPorts() []int {
	if len(c.Security.AllowedPorts) > 0 {
		return c.Security.AllowedPorts
	}
	ports := make([]int, 0, len(c.Services))
	for _, s := range c.Services {
		ports = append(ports, s.Port)
	}
	return ports
}

// Save writes the configuration as indented JSON with a trailing newline.
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// DefaultPath returns the platform default config location.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "", errors.New("config: cannot determine user config directory")
	}
	return filepath.Join(dir, "atp", "config.json"), nil
}

// LoadOrGenerate resolves the config file at path (or the default location
// when path is empty). If the file does not exist yet, a safe-by-default
// configuration is generated and persisted there automatically; if that
// write fails the in-memory defaults are used instead.
func LoadOrGenerate(path string) (string, *Config, error) {
	if path == "" {
		p, err := DefaultPath()
		if err != nil {
			return "", Default(), nil
		}
		path = p
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := Default()
		if werr := cfg.Save(path); werr != nil {
			log.Printf("atp: warning: could not write generated config to %s (%v); using in-memory defaults", path, werr)
			return "", cfg, nil
		}
		log.Printf("atp: generated default configuration at %s", path)
		return path, cfg, nil
	}
	if err != nil {
		return path, nil, fmt.Errorf("config: reading %s: %w", path, err)
	}
	// Unmarshal on top of defaults so omitted fields keep safe values.
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return path, nil, fmt.Errorf("config: parsing %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return path, nil, fmt.Errorf("config: %s: %w", path, err)
	}
	return path, cfg, nil
}
