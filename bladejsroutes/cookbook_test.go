package bladejsroutes_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bowerbird-si/goblade"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/bladejsroutes"
	"github.com/bowerbird-si/laravel-go-js-routes/laraveljsroutes"
)

// TestCookbookRecipes compiles and verifies the recipes documented in
// docs/cookbook.md and docs/home.toml.
func TestCookbookRecipes(t *testing.T) {
	t.Parallel()

	t.Run("goblade render with CSP nonce and merge state", func(t *testing.T) {
		routes := []jsroutes.Route{
			{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
			{Name: "posts.show", URI: "posts/{post:slug}", Methods: []string{"GET", "HEAD"}},
			{Name: "profile.edit", URI: "profile", Methods: []string{"GET", "HEAD"}},
		}
		views := goblade.MemoryLoader(map[string]string{
			"layout": "@routes('public')\n@routes('account')",
		})

		env := goblade.New(
			goblade.WithLoader(views),
			bladejsroutes.CoreOption(routes, jsroutes.Config{
				URL: "https://example.com",
				Groups: map[string][]string{
					"public":  {"home", "posts.*"},
					"account": {"profile.*"},
				},
			}),
		)

		ctx := bladejsroutes.WithRenderState(
			bladejsroutes.WithNonce(context.Background(), "dGVzdC1ub25jZQ=="),
		)
		htmlOut, err := env.Render("layout", nil, goblade.WithContext(ctx))
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		if strings.Count(htmlOut, `nonce="dGVzdC1ub25jZQ=="`) != 2 {
			t.Fatalf("expected nonce on both script tags:\n%s", htmlOut)
		}
		if !strings.Contains(htmlOut, "const Ziggy=") || !strings.Contains(htmlOut, "Object.assign(Ziggy.routes,") {
			t.Fatalf("expected full + merge scripts:\n%s", htmlOut)
		}
	})

	t.Run("ServeJSON and RouteCache recipes", func(t *testing.T) {
		router := routing.New()
		router.Get("/posts/{post:slug}", func(*web.Request) *web.Response { return web.Text("ok") }).Name("posts.show")
		router.Get("/admin/panel", func(*web.Request) *web.Response { return web.Text("ok") }).Name("admin.panel")

		cfg := jsroutes.Config{
			URL:    "https://example.com",
			Except: []string{"admin.*"},
		}
		if err := laraveljsroutes.ServeJSON(router, "/api/ziggy", cfg); err != nil {
			t.Fatalf("ServeJSON: %v", err)
		}

		cache := jsroutes.NewRouteCache()
		cached := cache.Get(func() []jsroutes.Route {
			return laraveljsroutes.ConvertRoutes(router.Routes())
		})
		z, err := jsroutes.New(cached, jsroutes.WithConfig(cfg))
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if _, ok := z.Payload().RouteByName("posts.show"); !ok {
			t.Fatal("missing posts.show")
		}
		if _, leaked := z.Payload().RouteByName("admin.panel"); leaked {
			t.Fatal("admin.panel leaked")
		}
		cache.Clear()
	})
}
