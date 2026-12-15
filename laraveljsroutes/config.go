package laraveljsroutes

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/config"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

// ErrInvalidEnvConfig is returned when a ZIGGY_* environment variable cannot
// be parsed or conflicts with another filter setting.
var ErrInvalidEnvConfig = errors.New("laraveljsroutes: invalid environment configuration")

// LoadConfig reads Ziggy settings from env and appCfg.
//
// Supported environment variables:
//   - APP_URL (via appCfg.App.URL, defaulting to jsroutes.DefaultURL)
//   - ZIGGY_ONLY (comma-separated route name patterns)
//   - ZIGGY_EXCEPT (comma-separated route name patterns)
//   - ZIGGY_MIDDLEWARE ("true" for all middleware, "false" for none, or a comma-separated allowlist)
//   - ZIGGY_SKIP_ROUTE_FUNCTION ("true"/"false")
//   - ZIGGY_OUTPUT_PATH (default "resources/js/ziggy.js")
//   - ZIGGY_TYPES_PATH (optional TypeScript declaration path)
func LoadConfig(env *config.Env, appCfg *config.Config) (jsroutes.Config, error) {
	cfg := jsroutes.DefaultConfig()
	if appCfg != nil && appCfg.App.URL != "" {
		cfg.URL = appCfg.App.URL
	}
	if env == nil {
		return cfg, cfg.Validate()
	}

	if raw, ok := lookupTrimmed(env, "ZIGGY_ONLY"); ok {
		cfg.Only = splitCSV(raw)
	}
	if raw, ok := lookupTrimmed(env, "ZIGGY_EXCEPT"); ok {
		cfg.Except = splitCSV(raw)
	}
	if raw, ok := lookupTrimmed(env, "ZIGGY_MIDDLEWARE"); ok {
		switch strings.ToLower(raw) {
		case "true", "1":
			cfg.MiddlewareAll = true
		case "false", "0", "":
			cfg.MiddlewareAll = false
		default:
			cfg.MiddlewareFilter = splitCSV(raw)
		}
	}
	if raw, ok := lookupTrimmed(env, "ZIGGY_SKIP_ROUTE_FUNCTION"); ok {
		switch strings.ToLower(raw) {
		case "true", "1":
			cfg.SkipRouteFunction = true
		case "false", "0":
			cfg.SkipRouteFunction = false
		default:
			return jsroutes.Config{}, fmt.Errorf("%w: ZIGGY_SKIP_ROUTE_FUNCTION=%q must be true or false", ErrInvalidEnvConfig, raw)
		}
	}
	if raw, ok := lookupTrimmed(env, "ZIGGY_OUTPUT_PATH"); ok && raw != "" {
		cfg.OutputPath = raw
	}
	if raw, ok := lookupTrimmed(env, "ZIGGY_TYPES_PATH"); ok && raw != "" {
		cfg.TypesPath = raw
	}

	if err := cfg.Validate(); err != nil {
		return jsroutes.Config{}, err
	}
	return cfg, nil
}

func lookupTrimmed(env *config.Env, key string) (string, bool) {
	// Read with a sentinel default so unset keys stay distinguishable from empty.
	const sentinel = "\x00__jsroutes_unset__\x00"
	v := env.String(key, sentinel)
	if v == sentinel {
		return "", false
	}
	return strings.TrimSpace(v), true
}

func splitCSV(raw string) []string {
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
