package config_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jovulic/surf/pxy/internal/config"
)

func TestBuildConfig_DefaultsWithoutFile(t *testing.T) {
	t.Setenv("SURF_CONFIG", "")
	t.Setenv("PROXY_URL", "")
	t.Setenv("SURF_SECRET", "")
	t.Setenv("SURF_LOG_LEVEL", "")
	t.Setenv("SURF_LOG_FORMAT", "")
	t.Setenv("SURF_HEADLESS", "")
	t.Setenv("SURF_PROFILES_DIR", "")

	cfg, err := config.BuildConfig(context.Background(), "")
	if err != nil {
		t.Fatalf("BuildConfig failed: %v", err)
	}
	if cfg.Log.Level != "INFO" {
		t.Errorf("Log.Level = %q, want INFO", cfg.Log.Level)
	}
	if cfg.Log.Format != "JSON" {
		t.Errorf("Log.Format = %q, want JSON", cfg.Log.Format)
	}
	if cfg.Service.BindAddress != ":8080" {
		t.Errorf("Service.BindAddress = %q, want :8080", cfg.Service.BindAddress)
	}
	if cfg.Service.Browser != "CHROME" {
		t.Errorf("Service.Browser = %q, want CHROME", cfg.Service.Browser)
	}
	if cfg.Service.Secret != "" {
		t.Errorf("Service.Secret = %q, want empty", cfg.Service.Secret)
	}
	if cfg.Service.Headless {
		t.Error("Service.Headless = true, want false")
	}
	if cfg.Service.ProxyServer != "" {
		t.Errorf("Service.ProxyServer = %q, want empty", cfg.Service.ProxyServer)
	}
	if cfg.Service.ProfilesDir != "" {
		t.Errorf("Service.ProfilesDir = %q, want empty", cfg.Service.ProfilesDir)
	}
}

func TestBuildConfig_EnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	content := `{
		"log": {"level": "INFO", "format": "TEXT"},
		"service": {
			"bindAddress": ":9090",
			"browser": "CHROME",
			"secret": "file-secret",
			"headless": false,
			"proxyServer": "http://file-proxy.example:8080",
			"profilesDir": "/file/profiles"
		}
	}`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("SURF_CONFIG", "")
	t.Setenv("PROXY_URL", "http://env-proxy.example:8080")
	t.Setenv("SURF_SECRET", "s3cr3t")
	t.Setenv("SURF_LOG_LEVEL", "debug")
	t.Setenv("SURF_LOG_FORMAT", "json")
	t.Setenv("SURF_HEADLESS", "true")
	t.Setenv("SURF_PROFILES_DIR", "/data/profiles")

	cfg, err := config.BuildConfig(context.Background(), cfgPath)
	if err != nil {
		t.Fatalf("BuildConfig failed: %v", err)
	}
	if cfg.Log.Level != "DEBUG" {
		t.Errorf("Log.Level = %q, want DEBUG", cfg.Log.Level)
	}
	if cfg.Log.Format != "JSON" {
		t.Errorf("Log.Format = %q, want JSON", cfg.Log.Format)
	}
	if cfg.Service.BindAddress != ":9090" {
		t.Errorf("Service.BindAddress = %q, want :9090", cfg.Service.BindAddress)
	}
	if cfg.Service.Secret != "s3cr3t" {
		t.Errorf("Service.Secret = %q, want s3cr3t", cfg.Service.Secret)
	}
	if !cfg.Service.Headless {
		t.Error("Service.Headless = false, want true")
	}
	if cfg.Service.ProxyServer != "http://env-proxy.example:8080" {
		t.Errorf("Service.ProxyServer = %q, want http://env-proxy.example:8080", cfg.Service.ProxyServer)
	}
	if cfg.Service.ProfilesDir != "/data/profiles" {
		t.Errorf("Service.ProfilesDir = %q, want /data/profiles", cfg.Service.ProfilesDir)
	}
}

func TestBuildConfig_SurfConfigOverridesFlag(t *testing.T) {
	dir := t.TempDir()
	flagPath := filepath.Join(dir, "flag.json")
	envPath := filepath.Join(dir, "env.json")

	if err := os.WriteFile(flagPath, []byte(`{"log":{"level":"WARN"}}`), 0o600); err != nil {
		t.Fatalf("write flag config: %v", err)
	}
	if err := os.WriteFile(envPath, []byte(`{"log":{"level":"ERROR"}}`), 0o600); err != nil {
		t.Fatalf("write env config: %v", err)
	}

	t.Setenv("SURF_CONFIG", envPath)
	cfg, err := config.BuildConfig(context.Background(), flagPath)
	if err != nil {
		t.Fatalf("BuildConfig with file SURF_CONFIG failed: %v", err)
	}
	if cfg.Log.Level != "ERROR" {
		t.Errorf("Log.Level = %q, want ERROR", cfg.Log.Level)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldStdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = oldStdin })

	if _, err := w.WriteString(`{"log":{"level":"DEBUG"}}`); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	_ = w.Close()

	t.Setenv("SURF_CONFIG", "-")
	cfg, err = config.BuildConfig(context.Background(), flagPath)
	if err != nil {
		t.Fatalf("BuildConfig with stdin SURF_CONFIG failed: %v", err)
	}
	if cfg.Log.Level != "DEBUG" {
		t.Errorf("Log.Level = %q, want DEBUG", cfg.Log.Level)
	}
}

func TestBuildConfig_InvalidEnvValues(t *testing.T) {
	tests := []struct {
		name string
		key  string
		val  string
	}{
		{"invalid log level", "SURF_LOG_LEVEL", "TRACE"},
		{"invalid log format", "SURF_LOG_FORMAT", "YAML"},
		{"invalid headless", "SURF_HEADLESS", "maybe"},
		{"invalid proxy url", "PROXY_URL", "http://[::1"},
		{"relative profiles dir", "SURF_PROFILES_DIR", "relative/profiles"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SURF_CONFIG", "")
			t.Setenv("PROXY_URL", "")
			t.Setenv("SURF_LOG_LEVEL", "")
			t.Setenv("SURF_LOG_FORMAT", "")
			t.Setenv("SURF_HEADLESS", "")
			t.Setenv("SURF_PROFILES_DIR", "")
			t.Setenv(tt.key, tt.val)

			if _, err := config.BuildConfig(context.Background(), ""); err == nil {
				t.Errorf("expected error for %s=%q, got nil", tt.key, tt.val)
			}
		})
	}
}

func TestBuildConfig_DesktopRemovalAndLegacyCompat(t *testing.T) {
	repoCfgPath := filepath.Join("..", "..", "config.json")
	raw, err := os.ReadFile(repoCfgPath)
	if err != nil {
		t.Fatalf("read pxy/config.json: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("parse pxy/config.json: %v", err)
	}
	if _, exists := parsed["desktop"]; exists {
		t.Error("pxy/config.json must not contain a 'desktop' key")
	}

	if _, err := config.BuildConfig(context.Background(), repoCfgPath); err != nil {
		t.Fatalf("BuildConfig failed on pxy/config.json: %v", err)
	}

	legacyPath := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"log":{"level":"INFO"},"desktop":{"enableCapture":true}}`), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	if _, err := config.BuildConfig(context.Background(), legacyPath); err != nil {
		t.Fatalf("legacy config with unknown desktop key should still parse: %v", err)
	}
}

func TestConfig_LogValueRedaction(t *testing.T) {
	var cfg config.Config
	cfg.Log.Level = "INFO"
	cfg.Log.Format = "JSON"
	cfg.Service.BindAddress = ":8080"
	cfg.Service.Browser = "CHROME"
	cfg.Service.Secret = "s3cr3t"
	cfg.Service.Headless = true
	cfg.Service.ProxyServer = "http://user:superpass@proxy.example:8080"
	cfg.Service.ProfilesDir = "/data/profiles"

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("startup", slog.Any("config", cfg))

	out := buf.String()
	if strings.Contains(out, "s3cr3t") {
		t.Errorf("log output leaked secret: %s", out)
	}
	if strings.Contains(out, "superpass") {
		t.Errorf("log output leaked proxy password: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Errorf("log output missing [REDACTED]: %s", out)
	}

	var decoded struct {
		Config struct {
			Log struct {
				Level  string `json:"level"`
				Format string `json:"format"`
			} `json:"log"`
			Service struct {
				BindAddress string `json:"bindAddress"`
				Browser     string `json:"browser"`
				Secret      string `json:"secret"`
				Headless    bool   `json:"headless"`
				ProxyServer string `json:"proxyServer"`
				ProfilesDir string `json:"profilesDir"`
			} `json:"service"`
		} `json:"config"`
	}
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode json log: %v", err)
	}
	if decoded.Config.Service.Secret != "[REDACTED]" {
		t.Errorf("secret = %q, want [REDACTED]", decoded.Config.Service.Secret)
	}
	if decoded.Config.Service.ProxyServer != "http://user:xxxxx@proxy.example:8080" {
		t.Errorf("proxyServer = %q, want redacted URL", decoded.Config.Service.ProxyServer)
	}
	if decoded.Config.Log.Level != "INFO" || decoded.Config.Log.Format != "JSON" {
		t.Errorf("unexpected log group: %+v", decoded.Config.Log)
	}
	if decoded.Config.Service.BindAddress != ":8080" || decoded.Config.Service.Browser != "CHROME" || !decoded.Config.Service.Headless || decoded.Config.Service.ProfilesDir != "/data/profiles" {
		t.Errorf("unexpected service group: %+v", decoded.Config.Service)
	}

	buf.Reset()
	cfg.Service.Secret = ""
	cfg.Service.ProxyServer = ""
	logger.Info("startup", slog.Any("config", cfg))
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode empty secret log: %v", err)
	}
	if decoded.Config.Service.Secret != "" {
		t.Errorf("empty secret logged as %q, want empty string", decoded.Config.Service.Secret)
	}

	buf.Reset()
	cfg.Service.ProxyServer = "http://user:badpass@[::1"
	logger.Info("startup", slog.Any("config", cfg))
	if strings.Contains(buf.String(), "badpass") {
		t.Errorf("log output leaked credentials from invalid proxy URL: %s", buf.String())
	}
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode invalid proxy URL log: %v", err)
	}
	if decoded.Config.Service.ProxyServer != "[INVALID_URL]" {
		t.Errorf("invalid proxyServer logged as %q, want [INVALID_URL]", decoded.Config.Service.ProxyServer)
	}
}
