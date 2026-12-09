package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("default config must be valid, got: %v", err)
	}
}

func TestLoadOrGenerateCreatesFileAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "config.json")

	p, cfg, err := LoadOrGenerate(path)
	if err != nil {
		t.Fatalf("LoadOrGenerate: %v", err)
	}
	if p != path {
		t.Fatalf("path = %q, want %q", p, path)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("expected generated config file at %s: %v", path, statErr)
	}
	if cfg.Listen == "" || len(cfg.Services) == 0 {
		t.Fatalf("generated config unexpectedly empty: %+v", cfg)
	}

	// Second load must read the persisted file.
	_, cfg2, err := LoadOrGenerate(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if cfg2.Listen != cfg.Listen {
		t.Fatalf("listen = %q, want %q", cfg2.Listen, cfg.Listen)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	in := Default()
	in.Listen = "0.0.0.0:9000"
	in.RedirectStatus = 302
	in.Services = []Service{{Name: "Only", Port: 4242}}
	if err := in.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	out := Default()
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if out.Listen != in.Listen || out.RedirectStatus != in.RedirectStatus ||
		len(out.Services) != 1 || out.Services[0].Port != 4242 {
		t.Fatalf("round trip mismatch: %+v", out)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"bad listen", func(c *Config) { c.Listen = "not-a-port" }},
		{"unix socket", func(c *Config) { c.Listen = "unix:/tmp/atp.sock" }},
		{"non numeric port", func(c *Config) { c.Listen = ":abc" }},
		{"bad redirect status", func(c *Config) { c.RedirectStatus = 303 }},
		{"service port zero", func(c *Config) { c.Services = []Service{{Name: "x", Port: 0}} }},
		{"service port huge", func(c *Config) { c.Services = []Service{{Name: "x", Port: 70000}} }},
		{"allowed port zero", func(c *Config) { c.Security.AllowedPorts = []int{0} }},
		{"rps zero", func(c *Config) { c.Security.RateLimit.RPS = 0 }},
		{"burst zero", func(c *Config) { c.Security.RateLimit.Burst = 0 }},
		{"target host with scheme", func(c *Config) { c.TargetHost = "http://evil" }},
		{"target host with port", func(c *Config) { c.TargetHost = "localhost:80" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestEffectiveAllowedPorts(t *testing.T) {
	cfg := Default()
	got := cfg.EffectiveAllowedPorts()
	if len(got) != len(cfg.Services) {
		t.Fatalf("derived ports = %v, want one per service", got)
	}

	cfg.Security.AllowedPorts = []int{1234}
	if got := cfg.EffectiveAllowedPorts(); len(got) != 1 || got[0] != 1234 {
		t.Fatalf("explicit allowed_ports must win, got %v", got)
	}
}

func TestSelfPort(t *testing.T) {
	cfg := Default()
	if cfg.SelfPort() != 8080 {
		t.Fatalf("SelfPort = %d, want 8080", cfg.SelfPort())
	}
}

func TestLoadRejectsCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadOrGenerate(path); err == nil || !strings.Contains(err.Error(), "parsing") {
		t.Fatalf("expected parsing error, got %v", err)
	}
}
