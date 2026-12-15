package jsroutes_test

import (
	"fmt"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

func ExampleNew() {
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
	// Output:
	// {"url":"https://example.com","port":null,"defaults":{},"routes":{"home":{"uri":"/","methods":["GET","HEAD"]},"posts.show":{"uri":"posts/{post}","methods":["GET","HEAD"],"parameters":["post"],"bindings":{"post":"slug"}}}}
}
