// Package config defines the application configuration.
package config

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-playground/mold/v4/modifiers"
	"github.com/go-playground/validator/v10"
)

type LogLevel string

func (ll LogLevel) SlogLevel() (slog.Level, error) {
	switch ll {
	case "DEBUG":
		return slog.LevelDebug, nil
	case "INFO":
		return slog.LevelInfo, nil
	case "WARN":
		return slog.LevelWarn, nil
	case "ERROR":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unsupported log level %s", ll)
	}
}

type Config struct {
	Log struct {
		Level  LogLevel `json:"level"  mod:"default=INFO" validate:"oneof=DEBUG INFO WARN ERROR"`
		Format string   `json:"format" mod:"default=JSON" validate:"oneof=JSON TEXT"`
	} `json:"log"`
	Service struct {
		BindAddress string `json:"bindAddress" mod:"default=:8080"`
		Browser     string `json:"browser"     mod:"default=CHROME" validate:"oneof=CHROME"`
		Secret      string `json:"secret"      mod:"default="`
		Headless    bool   `json:"headless"    mod:"default=false"`
		ProxyServer string `json:"proxyServer" mod:"default="`
		ProfilesDir string `json:"profilesDir" mod:"default="`
	} `json:"service"`
}

// LogValue redacts sensitive credentials when logging configuration via slog.
func (c Config) LogValue() slog.Value {
	secret := ""
	if c.Service.Secret != "" {
		secret = "[REDACTED]"
	}

	proxyServer := c.Service.ProxyServer
	if proxyServer != "" {
		if u, err := url.Parse(proxyServer); err == nil {
			proxyServer = u.Redacted()
		} else {
			proxyServer = "[INVALID_URL]"
		}
	}

	return slog.GroupValue(
		slog.Group("log",
			slog.String("level", string(c.Log.Level)),
			slog.String("format", c.Log.Format),
		),
		slog.Group("service",
			slog.String("bindAddress", c.Service.BindAddress),
			slog.String("browser", c.Service.Browser),
			slog.String("secret", secret),
			slog.Bool("headless", c.Service.Headless),
			slog.String("proxyServer", proxyServer),
			slog.String("profilesDir", c.Service.ProfilesDir),
		),
	)
}

func BuildConfig(ctx context.Context, configValue string) (Config, error) {
	if envConfig := os.Getenv("SURF_CONFIG"); envConfig != "" {
		configValue = envConfig
	}

	var config Config
	if configValue != "" {
		configData, err := func(source string) ([]byte, error) {
			if source == "-" {
				stdinReader := bufio.NewReader(os.Stdin)
				stdinBytes, err := io.ReadAll(stdinReader)
				if err != nil {
					return nil, fmt.Errorf("failed to read from stdin: %w", err)
				}
				return stdinBytes, nil
			}
			configData, err := os.ReadFile(source)
			if err != nil {
				return nil, fmt.Errorf("failed to read config file: %w", err)
			}
			return configData, nil
		}(configValue)
		if err != nil {
			return Config{}, fmt.Errorf("failed to read config: %w", err)
		}

		if err := json.Unmarshal(configData, &config); err != nil {
			return Config{}, fmt.Errorf("failed to parse config file: %w", err)
		}
	}

	t := modifiers.New()
	if err := t.Struct(ctx, &config); err != nil {
		return Config{}, fmt.Errorf("failed to process config file: %w", err)
	}

	if envProxy := os.Getenv("PROXY_URL"); envProxy != "" {
		config.Service.ProxyServer = envProxy
	}
	if envSecret := os.Getenv("SURF_SECRET"); envSecret != "" {
		config.Service.Secret = envSecret
	}
	if envLevel := strings.TrimSpace(os.Getenv("SURF_LOG_LEVEL")); envLevel != "" {
		config.Log.Level = LogLevel(strings.ToUpper(envLevel))
	}
	if envFormat := strings.TrimSpace(os.Getenv("SURF_LOG_FORMAT")); envFormat != "" {
		config.Log.Format = strings.ToUpper(envFormat)
	}
	if envHeadless := strings.TrimSpace(os.Getenv("SURF_HEADLESS")); envHeadless != "" {
		parsed, err := strconv.ParseBool(envHeadless)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SURF_HEADLESS value %q: %w", envHeadless, err)
		}
		config.Service.Headless = parsed
	}
	if envProfilesDir := strings.TrimSpace(os.Getenv("SURF_PROFILES_DIR")); envProfilesDir != "" {
		config.Service.ProfilesDir = envProfilesDir
	}

	v := validator.New()
	if err := v.StructCtx(ctx, &config); err != nil {
		return Config{}, fmt.Errorf("failed to validate config file: %w", err)
	}

	if config.Service.ProxyServer != "" {
		if _, err := url.Parse(config.Service.ProxyServer); err != nil {
			return Config{}, fmt.Errorf("invalid proxyServer URL: %w", err)
		}
	}
	if config.Service.ProfilesDir != "" && !filepath.IsAbs(config.Service.ProfilesDir) {
		return Config{}, fmt.Errorf("profilesDir must be an absolute path: %q", config.Service.ProfilesDir)
	}

	return config, nil
}
