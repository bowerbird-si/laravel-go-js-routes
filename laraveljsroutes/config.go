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
//
// Note on blank values: go.laravel.com/config.Env treats blank values (such as
// ZIGGY_ONLY="") as unset. To export zero routes through environment variables,
// set ZIGGY_EXCEPT=* or ZIGGY_ONLY=, (a comma with no patterns), or pass
// jsroutes.Config{Only: []string{}} in Go code or use LoadConfigMap.
func LoadConfig(env *config.Env, appCfg *config.Config) (jsroutes.Config, error) {
	return loadConfigLookup(func(key string) (string, bool) {
		if env == nil {
			return "", false
		}
		v, ok := env.Lookup(key)
		if !ok {
			return "", false
		}
		return strings.TrimSpace(v), true
	}, appCfg)
}

// LoadConfigMap reads Ziggy settings from an explicit key-value map and appCfg,
// preserving explicit blank values (for example vars["ZIGGY_ONLY"] == "" yields
// a non-nil empty Only slice that matches zero routes, and combining blank
// ZIGGY_ONLY with ZIGGY_EXCEPT returns jsroutes.ErrConflictingFilters).
func LoadConfigMap(vars map[string]string, appCfg *config.Config) (jsroutes.Config, error) {
	return loadConfigLookup(func(key string) (string, bool) {
		v, ok := vars[key]
		if !ok {
			return "", false
		}
		return strings.TrimSpace(v), true
	}, appCfg)
}

func loadConfigLookup(lookup func(string) (string, bool), appCfg *config.Config) (jsroutes.Config, error) {
	cfg := jsroutes.DefaultConfig()
	if appCfg != nil && appCfg.App.URL != "" {
		cfg.URL = appCfg.App.URL
	}

	if raw, ok := lookup("ZIGGY_ONLY"); ok {
		cfg.Only = splitCSV(raw)
	}
	if raw, ok := lookup("ZIGGY_EXCEPT"); ok {
		cfg.Except = splitCSV(raw)
	}
	if raw, ok := lookup("ZIGGY_MIDDLEWARE"); ok {
		switch strings.ToLower(raw) {
		case "true", "1":
			cfg.MiddlewareAll = true
		case "false", "0", "":
			cfg.MiddlewareAll = false
		default:
			cfg.MiddlewareFilter = splitCSV(raw)
		}
	}
	if raw, ok := lookup("ZIGGY_SKIP_ROUTE_FUNCTION"); ok {
		switch strings.ToLower(raw) {
		case "true", "1":
			cfg.SkipRouteFunction = true
		case "false", "0":
			cfg.SkipRouteFunction = false
		default:
			return jsroutes.Config{}, fmt.Errorf("%w: ZIGGY_SKIP_ROUTE_FUNCTION=%q must be true or false", ErrInvalidEnvConfig, raw)
		}
	}
	if raw, ok := lookup("ZIGGY_OUTPUT_PATH"); ok && raw != "" {
		cfg.OutputPath = raw
	}
	if raw, ok := lookup("ZIGGY_TYPES_PATH"); ok && raw != "" {
		cfg.TypesPath = raw
	}

	if err := cfg.Validate(); err != nil {
		return jsroutes.Config{}, err
	}
	return cfg, nil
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
