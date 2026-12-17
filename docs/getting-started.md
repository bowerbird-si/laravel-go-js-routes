# Getting started

Install `laravel-go-js-routes` in a Go module, register the Laravel for Go package or use the stdlib-only core, and expose named routes to JavaScript.

## Prerequisites

- Go 1.27 or newer.
- Optional: `go.laravel.com` v0.4.0 when using `laraveljsroutes`, and [`goblade`](https://oss.bowerbird.si/goblade/) when using `bladejsroutes`.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-js-routes
```

## Minimal standalone example

The root `jsroutes` package imports only the Go standard library. Pass named routes and a `jsroutes.Config` to `jsroutes.New`, then render JSON, an inline `<script>` tag, or JavaScript and TypeScript files:

```go
package main

import (
	"fmt"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

func main() {
	routes := []jsroutes.Route{
		{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
		{Name: "posts.show", URI: "posts/{post:slug}", Methods: []string{"GET", "HEAD"}},
		{Name: "admin.users", URI: "admin/users", Methods: []string{"GET", "HEAD"}},
	}

	cfg := jsroutes.Config{
		URL:    "https://example.com",
		Except: []string{"admin.*"},
	}

	z, err := jsroutes.New(routes, jsroutes.WithConfig(cfg))
	if err != nil {
		panic(err)
	}

	jsonOut, err := z.ToJSON()
	if err != nil {
		panic(err)
	}
	fmt.Println(jsonOut)
}
```

## Register in Laravel for Go

Add `laraveljsroutes.New(...)` to `laravel.Options.Packages`. The package captures the application's `*routing.Router`, registers `ziggy:generate`, exposes `*laraveljsroutes.Service` via `laraveljsroutes.From(ctx)`, and registers a `routes` helper for `html/template`:

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laraveljsroutes.New(laraveljsroutes.WithConfig(jsroutes.Config{
			URL:    "https://example.com",
			Except: []string{"admin.*"},
			Groups: map[string][]string{
				"admin": {"admin.*"},
			},
		})),
	},
	Routes: laravel.Routes{
		Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/posts/{post}", func(r *web.Request) *web.Response {
				z, err := laraveljsroutes.From(r.Context()).ZiggyForRequest(r)
				if err != nil {
					return web.Fail(err)
				}
				res, err := laraveljsroutes.JSONResponse(z)
				if err != nil {
					return web.Fail(err)
				}
				return res
			}).Name("posts.show")
		},
	},
}
```

## Next steps

- Configure `Only`, `Except`, and `Groups` in [Filtering and groups](filtering-and-groups.md).
- Render `@routes` in goblade or run `ziggy:generate` in [Blade directive and CLI](blade-and-cli.md).
- Review `<script>` escaping and CSP nonce handling in [Security](security.md).
