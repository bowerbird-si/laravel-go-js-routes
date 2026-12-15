package laraveljsroutes_test

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/laraveljsroutes"
)

func ExampleNew() {
	_ = laravel.Options{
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
}
