# Cookbook

End-to-end recipes for rendering `@routes` with a CSP nonce, serving routes to a single-page application, generating TypeScript declarations, and caching route snapshots.

## Render `@routes` in `goblade` with a per-request CSP nonce

**Goal:** Emit full routes once in your base layout and merge a second group in a partial view under a strict Content Security Policy.

**Setup:** Register `bladejsroutes.Option(router, cfg)` on `goblade.New` and wrap each request context with `WithRenderState` and `WithNonce`.

```go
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
```

**How it works and pitfalls:** The first `@routes('public')` emits `const Ziggy=...` with the bundled `route()` helper and `nonce="dGVzdC1ub25jZQ=="`. The second `@routes('account')` emits `Object.assign(Ziggy.routes,...)` with the same nonce. Always generate a fresh cryptographic nonce and call `WithRenderState` per HTTP request.

## Serve routes as JSON for an SPA or mobile frontend

**Goal:** Expose a filtered JSON endpoint whose `url` and `port` match the incoming HTTP request's host and port.

**Setup:** Call `laraveljsroutes.ServeJSON` on your `*routing.Router`.

```go
router := routing.New()
router.Get("/posts/{post:slug}", showPost).Name("posts.show")
router.Get("/admin/panel", showAdmin).Name("admin.panel")

err := laraveljsroutes.ServeJSON(router, "/api/ziggy", jsroutes.Config{
	URL:    "https://example.com",
	Except: []string{"admin.*"},
})
```

**How it works and pitfalls:** Each request reads `req.Root()` so tenant subdomains (`https://acme.example.com`) and non-default ports (`http://example.test:3000`) are reflected automatically while `admin.*` stays excluded.

## Generate ES module and TypeScript route declarations

**Goal:** Write `resources/js/ziggy.js` and `resources/js/ziggy.d.ts` atomically during your frontend build step.

```go
res, err := jsroutes.GenerateFiles(appDir, routes, jsroutes.Config{
	URL:    "https://example.com",
	Except: []string{"admin.*"},
}, jsroutes.GenerateFilesOptions{
	Path:  "resources/js/ziggy.js",
	Types: true,
})
```

**How it works and pitfalls:** Relative paths stay confined inside `appDir` through `os.Root`, rejecting `..` traversal and symlinks, and write via a temporary file plus `Sync` and `Rename` so bundlers never read a half-written file.

## Cache compiled route snapshots across requests

**Goal:** Avoid re-converting the route table on every request while allowing explicit invalidation in tests or dynamic setups.

```go
cache := jsroutes.NewRouteCache()
routes := cache.Get(func() []jsroutes.Route {
	return laraveljsroutes.ConvertRoutes(router.Routes())
})
z, err := jsroutes.New(routes, jsroutes.WithConfig(cfg))

// Invalidate after routes change:
cache.Clear()
```

**How it works and pitfalls:** `RouteCache` is concurrency-safe and returns a defensive copy on every `Get`, so per-request `WithURL` and `WithGroups` options remain isolated.
