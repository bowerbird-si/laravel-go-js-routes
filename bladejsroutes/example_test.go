package bladejsroutes_test

import (
	"fmt"

	"github.com/bowerbird-si/goblade"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/bladejsroutes"
)

func ExampleCoreOption() {
	routes := []jsroutes.Route{
		{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
	}
	views := goblade.MemoryLoader(map[string]string{
		"layout": "@routes(json: true)",
	})

	env := goblade.New(
		goblade.WithLoader(views),
		bladejsroutes.CoreOption(routes, jsroutes.Config{URL: "https://example.com"}),
	)

	out, err := env.Render("layout", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println(out)
	// Output:
	// <script id="ziggy-routes-json" type="application/json">{"url":"https://example.com","port":null,"defaults":{},"routes":{"home":{"uri":"/","methods":["GET","HEAD"]}}}</script>
}
