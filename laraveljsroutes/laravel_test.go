package laraveljsroutes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/laraveljsroutes"
)

func okHandler(*web.Request) *web.Response {
	return web.Text("ok")
}

func newTestApp(t *testing.T, base string, cfg jsroutes.Config, routeFn func(*routing.Router)) *laravel.App {
	t.Helper()
	app, err := laravel.New(laravel.Options{
		Configure: func(c *config.Config, _ *config.Env) {
			c.App.BasePath = base
			c.App.URL = cfg.URL
		},
		Packages: []laravel.Package{
			laraveljsroutes.New(laraveljsroutes.WithConfig(cfg)),
		},
		Routes: laravel.Routes{
			Web: func(r *routing.Router, _ *config.Config) {
				if routeFn != nil {
					routeFn(r)
				}
			},
		},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

func TestFromSourceConvertsRoutesBindingsDomainsAndFallbacks(t *testing.T) {
	t.Parallel()

	router := routing.New()
	router.Get("/unnamed", okHandler)
	router.Get("/", okHandler).Name("home")
	router.Get("/posts/{post}/comments/{comment:uuid}", okHandler).Name("postComments.show")
	router.Post("/posts", okHandler).Name("posts.store")
	router.Domain("{account}.example.test").Get("/dashboard", okHandler).Name("tenant.dashboard")
	router.Fallback(okHandler).Name("fallback")
	router.Get("/admin/secret", okHandler).Name("admin.secret")

	z, err := laraveljsroutes.FromSource(router, jsroutes.WithConfig(jsroutes.Config{
		URL:    "https://example.test",
		Except: []string{"admin.*"},
	}))
	if err != nil {
		t.Fatalf("FromSource: %v", err)
	}

	payload := z.Payload()
	if _, leaked := payload.RouteByName("admin.secret"); leaked {
		t.Fatal("excluded route admin.secret leaked")
	}
	if len(payload.Routes) != 5 {
		t.Fatalf("got %d routes, want 5: %+v", len(payload.Routes), payload.Routes)
	}
	// Fallback must appear last.
	if last := payload.Routes[len(payload.Routes)-1]; last.Name != "fallback" {
		t.Fatalf("last route = %q, want fallback", last.Name)
	} else {
		if last.Route.URI != "{fallback}" || last.Route.Wheres["fallback"] != ".*" {
			t.Fatalf("unexpected fallback route: %+v", last.Route)
		}
	}

	commentShow, ok := payload.RouteByName("postComments.show")
	if !ok {
		t.Fatal("missing postComments.show")
	}
	if commentShow.URI != "posts/{post}/comments/{comment}" || commentShow.Bindings["comment"] != "uuid" {
		t.Fatalf("unexpected postComments.show: %+v", commentShow)
	}

	tenant, ok := payload.RouteByName("tenant.dashboard")
	if !ok {
		t.Fatal("missing tenant.dashboard")
	}
	if tenant.Domain != "{account}.example.test" || len(tenant.Parameters) != 1 || tenant.Parameters[0] != "account" {
		t.Fatalf("unexpected tenant.dashboard: %+v", tenant)
	}
}

func TestNilRouterReturnsErrNilRouter(t *testing.T) {
	t.Parallel()

	var nilRouter *routing.Router
	if _, err := laraveljsroutes.FromSource(nil); !errors.Is(err, laraveljsroutes.ErrNilRouter) {
		t.Fatalf("FromSource(nil) = %v, want ErrNilRouter", err)
	}
	if _, err := laraveljsroutes.FromSource(nilRouter); !errors.Is(err, laraveljsroutes.ErrNilRouter) {
		t.Fatalf("FromSource(typed nil) = %v, want ErrNilRouter", err)
	}
	if err := laraveljsroutes.ServeJSON(nil, "/ziggy", jsroutes.Config{}); !errors.Is(err, laraveljsroutes.ErrNilRouter) {
		t.Fatalf("ServeJSON(nil) = %v, want ErrNilRouter", err)
	}
}

func TestServeJSONUsesRequestSubdomainAndPort(t *testing.T) {
	t.Parallel()

	router := routing.New()
	router.Get("/posts/{post}", okHandler).Name("posts.show")
	if err := laraveljsroutes.ServeJSON(router, "/ziggy", jsroutes.Config{
		URL: "http://example.test",
	}); err != nil {
		t.Fatalf("ServeJSON: %v", err)
	}

	h, err := router.Handler()
	if err != nil {
		t.Fatalf("router.Handler: %v", err)
	}
	httpReq := httptest.NewRequest(http.MethodGet, "http://acme.example.test:3000/ziggy", nil)
	wReq := web.NewRequest(httpReq)
	res := h(wReq)
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.Status)
	}
	if ct := res.Header.Get("Content-Type"); ct != laraveljsroutes.JSONContentType {
		t.Fatalf("Content-Type = %q", ct)
	}

	var decoded struct {
		URL    string         `json:"url"`
		Port   *int           `json:"port"`
		Routes map[string]any `json:"routes"`
	}
	if err := json.Unmarshal(res.Body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.URL != "http://acme.example.test:3000" {
		t.Fatalf("url = %q, want http://acme.example.test:3000", decoded.URL)
	}
	if decoded.Port == nil || *decoded.Port != 3000 {
		t.Fatalf("port = %v, want 3000", decoded.Port)
	}
	if _, ok := decoded.Routes["posts.show"]; !ok {
		t.Fatalf("missing posts.show in %+v", decoded.Routes)
	}
}

func TestZiggyGenerateCommandThroughLaravelApp(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	cfg := jsroutes.Config{
		URL:    "https://example.test",
		Except: []string{"admin.*"},
		Groups: map[string][]string{
			"admin": {"admin.*"},
		},
	}

	app := newTestApp(t, base, cfg, func(r *routing.Router) {
		r.Get("/posts/{post}/comments/{comment:uuid}", okHandler).Name("postComments.show")
		r.Get("/admin/dashboard", okHandler).Name("admin.dashboard")
	})

	var stdout, stderr bytes.Buffer
	con := console.New(nil, &stdout, &stderr)
	if err := app.Call(context.Background(), con, "ziggy:generate", "--types", "--url", "/app"); err != nil {
		t.Fatalf("ziggy:generate failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Files generated!") {
		t.Fatalf("stdout = %q, want Files generated!", stdout.String())
	}

	jsBytes, err := os.ReadFile(filepath.Join(base, "resources", "js", "ziggy.js"))
	if err != nil {
		t.Fatalf("read ziggy.js: %v", err)
	}
	if !strings.Contains(string(jsBytes), `"url":"https://example.test/app"`) {
		t.Fatalf("missing resolved URL in ziggy.js: %s", jsBytes)
	}
	if strings.Contains(string(jsBytes), "admin.dashboard") {
		t.Fatalf("excluded route leaked into ziggy.js: %s", jsBytes)
	}

	dtsBytes, err := os.ReadFile(filepath.Join(base, "resources", "js", "ziggy.d.ts"))
	if err != nil {
		t.Fatalf("read ziggy.d.ts: %v", err)
	}
	if !strings.Contains(string(dtsBytes), `"binding": "uuid"`) {
		t.Fatalf("missing binding in ziggy.d.ts:\n%s", dtsBytes)
	}

	// Custom types path + --types-only + --group admin
	stdout.Reset()
	if err := app.Call(context.Background(), con, "ziggy:generate", "--types-only", "--types=resources/js/admin.d.ts", "--group", "admin"); err != nil {
		t.Fatalf("ziggy:generate --group admin: %v", err)
	}
	adminDTS, err := os.ReadFile(filepath.Join(base, "resources", "js", "admin.d.ts"))
	if err != nil {
		t.Fatalf("read admin.d.ts: %v", err)
	}
	if !strings.Contains(string(adminDTS), `"admin.dashboard"`) || strings.Contains(string(adminDTS), "postComments.show") {
		t.Fatalf("unexpected admin.d.ts:\n%s", adminDTS)
	}

	// --only alone through CLI
	stdout.Reset()
	if err := app.Call(context.Background(), con, "ziggy:generate", "resources/js/only.js", "--only=postComments.show"); err != nil {
		t.Fatalf("ziggy:generate --only: %v", err)
	}
	onlyBytes, err := os.ReadFile(filepath.Join(base, "resources", "js", "only.js"))
	if err != nil {
		t.Fatalf("read only.js: %v", err)
	}
	if !strings.Contains(string(onlyBytes), `"postComments.show"`) || strings.Contains(string(onlyBytes), "admin.dashboard") {
		t.Fatalf("unexpected only.js: %s", onlyBytes)
	}

	// --except alone through CLI (on an app without config except)
	appNoExcept := newTestApp(t, base, jsroutes.Config{URL: "https://example.test"}, func(r *routing.Router) {
		r.Get("/posts/{post}", okHandler).Name("posts.show")
		r.Get("/admin/dashboard", okHandler).Name("admin.dashboard")
	})
	if err := appNoExcept.Call(context.Background(), con, "ziggy:generate", "resources/js/except.js", "--except=admin.*"); err != nil {
		t.Fatalf("ziggy:generate --except: %v", err)
	}
	exceptBytes, err := os.ReadFile(filepath.Join(base, "resources", "js", "except.js"))
	if err != nil {
		t.Fatalf("read except.js: %v", err)
	}
	if !strings.Contains(string(exceptBytes), `"posts.show"`) || strings.Contains(string(exceptBytes), "admin.dashboard") {
		t.Fatalf("unexpected except.js: %s", exceptBytes)
	}

	// Blank --group fails closed with ErrUnknownGroup.
	if err := app.Call(context.Background(), con, "ziggy:generate", "--group="); !errors.Is(err, jsroutes.ErrUnknownGroup) {
		t.Fatalf("blank --group = %v, want ErrUnknownGroup", err)
	}

	// Conflicting --only and --except fails closed.
	err = app.Call(context.Background(), con, "ziggy:generate", "--only=postComments.show", "--except=admin.*")
	if !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("conflicting CLI filters = %v, want ErrConflictingFilters", err)
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	t.Parallel()

	env := config.NewEnv(map[string]string{
		"ZIGGY_EXCEPT":              "admin.*, _debugbar.*",
		"ZIGGY_MIDDLEWARE":          "auth, verified",
		"ZIGGY_SKIP_ROUTE_FUNCTION": "true",
		"ZIGGY_OUTPUT_PATH":         "resources/js/routes.js",
		"ZIGGY_TYPES_PATH":          "resources/js/routes.d.ts",
	})
	appCfg := &config.Config{}
	appCfg.App.URL = "https://app.example.test"

	cfg, err := laraveljsroutes.LoadConfig(env, appCfg)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.URL != "https://app.example.test" || !cfg.SkipRouteFunction || cfg.OutputPath != "resources/js/routes.js" || cfg.TypesPath != "resources/js/routes.d.ts" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	if len(cfg.Except) != 2 || cfg.Except[0] != "admin.*" || cfg.Except[1] != "_debugbar.*" {
		t.Fatalf("unexpected Except: %v", cfg.Except)
	}
	if len(cfg.MiddlewareFilter) != 2 || cfg.MiddlewareFilter[0] != "auth" {
		t.Fatalf("unexpected MiddlewareFilter: %v", cfg.MiddlewareFilter)
	}

	// Conflicting ZIGGY_ONLY + ZIGGY_EXCEPT fails closed.
	conflictEnv := config.NewEnv(map[string]string{
		"ZIGGY_ONLY":   "home",
		"ZIGGY_EXCEPT": "admin.*",
	})
	if _, err := laraveljsroutes.LoadConfig(conflictEnv, appCfg); !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("conflict env = %v, want ErrConflictingFilters", err)
	}

	// Invalid bool returns ErrInvalidEnvConfig.
	badBoolEnv := config.NewEnv(map[string]string{
		"ZIGGY_SKIP_ROUTE_FUNCTION": "maybe",
	})
	if _, err := laraveljsroutes.LoadConfig(badBoolEnv, appCfg); !errors.Is(err, laraveljsroutes.ErrInvalidEnvConfig) {
		t.Fatalf("bad bool env = %v, want ErrInvalidEnvConfig", err)
	}

	// LoadConfig with comma-only ZIGGY_ONLY yields non-nil empty Only (exports 0 routes).
	emptyCSVEnv := config.NewEnv(map[string]string{
		"ZIGGY_ONLY": ",",
	})
	emptyCSVCfg, err := laraveljsroutes.LoadConfig(emptyCSVEnv, appCfg)
	if err != nil {
		t.Fatalf("LoadConfig comma-only ZIGGY_ONLY: %v", err)
	}
	if emptyCSVCfg.Only == nil || len(emptyCSVCfg.Only) != 0 {
		t.Fatalf("expected non-nil empty Only, got %#v", emptyCSVCfg.Only)
	}

	// LoadConfigMap preserves explicit blank ZIGGY_ONLY="" as non-nil empty Only (exports 0 routes).
	blankMapCfg, err := laraveljsroutes.LoadConfigMap(map[string]string{
		"ZIGGY_ONLY": "",
	}, appCfg)
	if err != nil {
		t.Fatalf("LoadConfigMap blank ZIGGY_ONLY: %v", err)
	}
	if blankMapCfg.Only == nil || len(blankMapCfg.Only) != 0 {
		t.Fatalf("expected non-nil empty Only from blank map entry, got %#v", blankMapCfg.Only)
	}
	zZero, err := jsroutes.New([]jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}, jsroutes.WithConfig(blankMapCfg))
	if err != nil {
		t.Fatalf("New with blankMapCfg: %v", err)
	}
	if len(zZero.Routes()) != 0 {
		t.Fatalf("blank ZIGGY_ONLY leaked %d routes", len(zZero.Routes()))
	}

	// LoadConfigMap rejects blank ZIGGY_ONLY combined with ZIGGY_EXCEPT.
	if _, err := laraveljsroutes.LoadConfigMap(map[string]string{
		"ZIGGY_ONLY":   "",
		"ZIGGY_EXCEPT": "admin.*",
	}, appCfg); !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("blank ZIGGY_ONLY + ZIGGY_EXCEPT = %v, want ErrConflictingFilters", err)
	}
}
