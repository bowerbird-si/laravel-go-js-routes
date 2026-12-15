package bladejsroutes_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/bowerbird-si/goblade"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/bladejsroutes"
)

func renderTemplate(t *testing.T, tmpl string, opt goblade.Option, ctx context.Context) (string, error) {
	t.Helper()
	views := goblade.MemoryLoader(map[string]string{
		"page": tmpl,
	})
	env := goblade.New(goblade.WithLoader(views), opt)
	var opts []goblade.RenderOption
	if ctx != nil {
		opts = append(opts, goblade.WithContext(ctx))
	}
	return env.Render("page", nil, opts...)
}

func TestBladeRoutesDirectiveVariants(t *testing.T) {
	t.Parallel()

	router := routing.New()
	router.Get("/posts", func(*web.Request) *web.Response { return web.Text("ok") }).Name("posts.index")
	router.Get("/users/{user}", func(*web.Request) *web.Response { return web.Text("ok") }).Name("users.show")
	router.Get("/admin/panel", func(*web.Request) *web.Response { return web.Text("ok") }).Name("admin.panel")

	cfg := jsroutes.Config{
		URL:    "https://example.test",
		Except: []string{"admin.*"},
		Groups: map[string][]string{
			"guest": {"posts.*"},
			"admin": {"admin.*"},
			"users": {"users.*"},
		},
	}
	opt := bladejsroutes.Option(router, cfg)

	t.Run("bare @routes respects except", func(t *testing.T) {
		out, err := renderTemplate(t, "@routes", opt, nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.HasPrefix(out, `<script type="text/javascript">const Ziggy=`) {
			t.Fatalf("unexpected prefix: %s", out[:min(100, len(out))])
		}
		if !strings.Contains(out, `"posts.index"`) || strings.Contains(out, "admin.panel") {
			t.Fatalf("unexpected routes in output: %s", out)
		}
	})

	t.Run("named group", func(t *testing.T) {
		out, err := renderTemplate(t, "@routes('admin')", opt, nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.Contains(out, `"admin.panel"`) || strings.Contains(out, `"posts.index"`) {
			t.Fatalf("unexpected admin group output: %s", out)
		}
	})

	t.Run("multiple groups and positional nonce", func(t *testing.T) {
		out, err := renderTemplate(t, "@routes(['guest', 'users'], 'nonce-abc')", opt, nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.Contains(out, `nonce="nonce-abc"`) {
			t.Fatalf("missing nonce: %s", out[:min(120, len(out))])
		}
		if !strings.Contains(out, `"posts.index"`) || !strings.Contains(out, `"users.show"`) || strings.Contains(out, `"admin.panel"`) {
			t.Fatalf("unexpected multi-group output")
		}
	})

	t.Run("named nonce argument", func(t *testing.T) {
		out, err := renderTemplate(t, "@routes(nonce: 'named-nonce')", opt, nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.Contains(out, `<script type="text/javascript" nonce="named-nonce">`) {
			t.Fatalf("missing named nonce: %s", out[:min(120, len(out))])
		}
	})

	t.Run("json mode", func(t *testing.T) {
		out, err := renderTemplate(t, "@routes(json: true)", opt, nil)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.HasPrefix(out, `<script id="ziggy-routes-json" type="application/json">`) || strings.Contains(out, "function") {
			t.Fatalf("unexpected json output: %s", out)
		}
	})

	t.Run("repeated @routes with WithRenderState emits MergeScript", func(t *testing.T) {
		ctx := bladejsroutes.WithRenderState(bladejsroutes.WithNonce(context.Background(), "req-nonce"))
		out, err := renderTemplate(t, "@routes('guest')\n@routes('users')", opt, ctx)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if strings.Count(out, "const Ziggy=") != 1 {
			t.Fatalf("expected exactly one full script block, got:\n%s", out)
		}
		if !strings.Contains(out, `<script type="text/javascript" nonce="req-nonce">Object.assign(Ziggy.routes,{"users.show":`) {
			t.Fatalf("missing merge script:\n%s", out)
		}
	})

	t.Run("context request URL overrides base URL", func(t *testing.T) {
		ctx := bladejsroutes.WithRequestURL(context.Background(), "https://tenant.example.test:8443")
		out, err := renderTemplate(t, "@routes(json: true)", opt, ctx)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !strings.Contains(out, `"url":"https://tenant.example.test:8443","port":8443`) {
			t.Fatalf("unexpected URL/port: %s", out)
		}
	})

	t.Run("invalid nonce fails closed", func(t *testing.T) {
		_, err := renderTemplate(t, `@routes(nonce: 'bad"onload="1')`, opt, nil)
		if !errors.Is(err, jsroutes.ErrInvalidNonce) {
			t.Fatalf("err = %v, want ErrInvalidNonce", err)
		}
	})

	t.Run("unknown group fails closed", func(t *testing.T) {
		_, err := renderTemplate(t, `@routes('does-not-exist')`, opt, nil)
		if !errors.Is(err, jsroutes.ErrUnknownGroup) {
			t.Fatalf("err = %v, want ErrUnknownGroup", err)
		}
	})

	t.Run("empty string group fails closed", func(t *testing.T) {
		_, err := renderTemplate(t, `@routes('')`, opt, nil)
		if !errors.Is(err, jsroutes.ErrUnknownGroup) {
			t.Fatalf("err = %v, want ErrUnknownGroup", err)
		}
	})

	t.Run("empty group list matches zero routes without widening", func(t *testing.T) {
		out, err := renderTemplate(t, `@routes([])`, opt, nil)
		if err != nil {
			t.Fatalf("render @routes([]): %v", err)
		}
		if !strings.Contains(out, `"routes":{}`) {
			t.Fatalf("empty group list widened routes: %s", out[:min(200, len(out))])
		}
	})

	t.Run("all six PHP blade-compile-directives forms render cleanly", func(t *testing.T) {
		forms := []struct {
			tmpl     string
			contains []string
		}{
			{`@routes`, []string{`<script type="text/javascript">const Ziggy=`, `"posts.index"`}},
			{`@routes('admin')`, []string{`<script type="text/javascript">const Ziggy=`, `"admin.panel"`}},
			{`@routes(['admin', 'guest'])`, []string{`"admin.panel"`, `"posts.index"`}},
			{`@routes(null, 'nonce')`, []string{`nonce="nonce"`, `"posts.index"`}},
			{`@routes(nonce: 'nonce')`, []string{`nonce="nonce"`, `"posts.index"`}},
			{`@routes(json: true)`, []string{`<script id="ziggy-routes-json" type="application/json">`, `"posts.index"`}},
		}
		for _, tc := range forms {
			out, err := renderTemplate(t, tc.tmpl, opt, nil)
			if err != nil {
				t.Fatalf("form %s failed: %v", tc.tmpl, err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Errorf("form %s missing %q in %s", tc.tmpl, want, out[:min(200, len(out))])
				}
			}
		}
	})
}

func TestCoreOptionDeepCopiesInputRoutes(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "posts.show", URI: "posts/{post}", Methods: []string{"GET", "HEAD"}, Bindings: map[string]string{"post": "slug"}},
	}
	opt := bladejsroutes.CoreOption(routes, jsroutes.Config{URL: "https://example.test", SkipRouteFunction: true})
	// Mutate caller's slice/map after registering the option.
	routes[0].Bindings["post"] = "mutated"
	routes[0].Methods[0] = "DELETE"

	out, err := renderTemplate(t, `@routes(json: true)`, opt, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(out, "mutated") || strings.Contains(out, "DELETE") || !strings.Contains(out, `"post":"slug"`) {
		t.Fatalf("CoreOption retained aliased route data: %s", out)
	}
}

func TestBladeConcurrentRendersDoNotLeakState(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}
	views := goblade.MemoryLoader(map[string]string{
		"page": "@routes",
	})
	env := goblade.New(
		goblade.WithLoader(views),
		bladejsroutes.CoreOption(routes, jsroutes.Config{URL: "https://example.test"}),
	)

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			nonce := "nonce-" + string(rune('a'+id))
			ctx := bladejsroutes.WithRenderState(bladejsroutes.WithNonce(context.Background(), nonce))
			out, err := env.Render("page", nil, goblade.WithContext(ctx))
			if err != nil {
				t.Errorf("render %d: %v", id, err)
				return
			}
			if !strings.Contains(out, `nonce="`+nonce+`"`) || !strings.Contains(out, "const Ziggy=") {
				t.Errorf("render %d leaked state or nonce: %s", id, out[:min(120, len(out))])
			}
		}(i)
	}
	wg.Wait()
}
