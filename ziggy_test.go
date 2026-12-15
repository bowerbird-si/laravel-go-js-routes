package jsroutes_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

func sampleRoutes() []jsroutes.Route {
	return []jsroutes.Route{
		{Name: "", URI: "/", Methods: []string{"GET", "HEAD"}}, // unnamed, omitted
		{Name: "generated::abc123", URI: "gen", Methods: []string{"GET", "HEAD"}},
		{Name: "home", URI: "home", Methods: []string{"GET", "HEAD"}},
		{Name: "posts.index", URI: "posts", Methods: []string{"GET", "HEAD"}},
		{Name: "posts.show", URI: "posts/{post}", Methods: []string{"GET", "HEAD"}},
		{Name: "postComments.index", URI: "posts/{post}/comments", Methods: []string{"GET", "HEAD"}},
		{Name: "posts.store", URI: "posts", Methods: []string{"POST"}, Middleware: []string{"auth", "role:admin"}},
		{Name: "admin.users.index", URI: "admin/users", Methods: []string{"GET", "HEAD"}, Middleware: []string{"role:admin"}},
		{Name: "postComments.show", URI: "/posts/{post}/comments/{comment:uuid}", Methods: []string{"GET", "HEAD"}},
	}
}

func routeNames(routes []jsroutes.NamedRoute) []string {
	names := make([]string, len(routes))
	for i, nr := range routes {
		names[i] = nr.Name
	}
	return names
}

func TestPayloadAndJSONSerialization(t *testing.T) {
	t.Parallel()

	cfg := jsroutes.Config{
		URL:      "http://ziggy.test:3000/",
		Defaults: map[string]string{"locale": "en"},
		Only:     []string{"postComments.*"},
	}

	z, err := jsroutes.New(sampleRoutes(), jsroutes.WithConfig(cfg))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got := z.URL(); got != "http://ziggy.test:3000" {
		t.Fatalf("URL() = %q, want %q", got, "http://ziggy.test:3000")
	}
	if z.Port() == nil || *z.Port() != 3000 {
		t.Fatalf("Port() = %v, want 3000", z.Port())
	}

	raw, err := z.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	want := `{"url":"http://ziggy.test:3000","port":3000,"defaults":{"locale":"en"},"routes":{"postComments.index":{"uri":"posts/{post}/comments","methods":["GET","HEAD"],"parameters":["post"]},"postComments.show":{"uri":"posts/{post}/comments/{comment}","methods":["GET","HEAD"],"parameters":["post","comment"],"bindings":{"comment":"uuid"}}}}`
	if raw != want {
		t.Fatalf("ToJSON() =\n%s\nwant:\n%s", raw, want)
	}

	marshaled, err := json.Marshal(z)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if string(marshaled) != want {
		t.Fatalf("json.Marshal =\n%s\nwant:\n%s", marshaled, want)
	}
}

func TestFilteringPatternsAndGroups(t *testing.T) {
	t.Parallel()

	routes := sampleRoutes()

	t.Run("filter include", func(t *testing.T) {
		z, err := jsroutes.New(routes)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		got := routeNames(z.Filter([]string{"posts.s*", "home"}, true).Routes())
		want := []string{"home", "posts.show", "posts.store"}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("filter exclude", func(t *testing.T) {
		z, err := jsroutes.New(routes)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		got := routeNames(z.Filter([]string{"posts.s*", "home", "admin.*"}, false).Routes())
		want := []string{"posts.index", "postComments.index", "postComments.show"}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("filter all-negative exclude matches PHP", func(t *testing.T) {
		z, err := jsroutes.New(routes)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		got := routeNames(z.Filter([]string{"!admin.*", "!posts.*"}, false).Routes())
		want := []string{"home", "postComments.index", "postComments.show"}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("config except all-negative matches PHP", func(t *testing.T) {
		z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"!admin.*", "!posts.*"},
		}))
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"home", "postComments.index", "postComments.show"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("config only", func(t *testing.T) {
		z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
			Only: []string{"posts.s*", "home"},
		}))
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"home", "posts.show", "posts.store"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("config except", func(t *testing.T) {
		z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"posts.s*", "home", "admin.*"},
		}))
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"posts.index", "postComments.index", "postComments.show"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("single group", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Groups: map[string][]string{"authors": {"home", "posts.*"}},
			}),
			jsroutes.WithGroups("authors"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"home", "posts.index", "posts.show", "posts.store"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("multiple groups", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Groups: map[string][]string{
					"home":  {"home"},
					"posts": {"posts.*"},
				},
			}),
			jsroutes.WithGroups("home", "posts"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"home", "posts.index", "posts.show", "posts.store"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("group all negative patterns", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Groups: map[string][]string{
					"authors": {"!home", "!posts.*", "!postComments.*"},
				},
			}),
			jsroutes.WithGroups("authors"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"admin.users.index"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("group mixed positive and negative patterns", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Groups: map[string][]string{
					"authors": {"posts.*", "!posts.index"},
				},
			}),
			jsroutes.WithGroups("authors"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"posts.show", "posts.store"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("multiple groups negative patterns", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Groups: map[string][]string{
					"home":  {"!posts.*"},
					"posts": {"!home"},
				},
			}),
			jsroutes.WithGroups("home", "posts"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"postComments.index", "admin.users.index", "postComments.show"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("explicit group takes precedence over config except", func(t *testing.T) {
		z, err := jsroutes.New(routes,
			jsroutes.WithConfig(jsroutes.Config{
				Except: []string{"admin.*"},
				Groups: map[string][]string{"admin": {"admin.*"}},
			}),
			jsroutes.WithGroups("admin"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		want := []string{"admin.users.index"}
		if got := routeNames(z.Routes()); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

func TestMiddlewareDomainWheresAndFallbackOrder(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{
			Name:       "fallback",
			URI:        "{fallbackPlaceholder}",
			Methods:    []string{"GET", "HEAD"},
			Wheres:     map[string]string{"fallbackPlaceholder": ".*"},
			IsFallback: true,
		},
		{
			Name:       "team.posts",
			URI:        "posts/{post}/comments",
			Methods:    []string{"GET", "HEAD"},
			Domain:     "{account}.example.test",
			Middleware: []string{"web", "auth", "verified"},
		},
		{
			Name:    "slashes",
			URI:     "slashes/{slug}",
			Methods: []string{"POST"},
			Wheres:  map[string]string{"slug": ".*"},
		},
	}

	zAll, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		URL:           "https://example.test",
		MiddlewareAll: true,
	}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gotOrder := routeNames(zAll.Routes())
	wantOrder := []string{"team.posts", "slashes", "fallback"}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("route order = %v, want %v", gotOrder, wantOrder)
	}

	team, ok := zAll.Payload().RouteByName("team.posts")
	if !ok {
		t.Fatal("missing team.posts")
	}
	if !slices.Equal(team.Parameters, []string{"account", "post"}) {
		t.Fatalf("domain+uri parameters = %v, want [account post]", team.Parameters)
	}
	if !slices.Equal(team.Middleware, []string{"web", "auth", "verified"}) {
		t.Fatalf("middleware = %v, want [web auth verified]", team.Middleware)
	}

	zFilteredMW, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		URL:              "https://example.test",
		MiddlewareFilter: []string{"auth"},
	}))
	if err != nil {
		t.Fatalf("New filtered mw: %v", err)
	}
	teamFiltered, _ := zFilteredMW.Payload().RouteByName("team.posts")
	if !slices.Equal(teamFiltered.Middleware, []string{"auth"}) {
		t.Fatalf("filtered middleware = %v, want [auth]", teamFiltered.Middleware)
	}
}

func TestBladeRouteGeneratorModesAndMerge(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "posts.index", URI: "posts", Methods: []string{"GET", "HEAD"}},
		{Name: "users.show", URI: "users/{user}", Methods: []string{"GET", "HEAD"}},
	}
	cfg := jsroutes.Config{
		URL: "https://example.test",
		Groups: map[string][]string{
			"guest": {"posts.*"},
			"admin": {"users.*"},
		},
	}

	gen := jsroutes.NewBladeRouteGenerator(routes, cfg)

	// JSON mode does not flip generated flag and omits nonce.
	jsonHTML, err := gen.Generate(jsroutes.GenerateOptions{JSON: true, Nonce: "ignored"})
	if err != nil {
		t.Fatalf("Generate JSON: %v", err)
	}
	if !strings.HasPrefix(jsonHTML, `<script id="ziggy-routes-json" type="application/json">`) || !strings.HasSuffix(jsonHTML, `</script>`) {
		t.Fatalf("unexpected JSON script: %s", jsonHTML)
	}
	if strings.Contains(jsonHTML, "nonce=") || strings.Contains(jsonHTML, "function") {
		t.Fatalf("JSON script should omit nonce and function: %s", jsonHTML)
	}
	if gen.Generated() {
		t.Fatal("JSON mode should not mark generator as generated")
	}

	// First script call emits full script + route() helper + nonce.
	first, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{"guest"}, Nonce: "test-nonce"})
	if err != nil {
		t.Fatalf("Generate first: %v", err)
	}
	if !strings.HasPrefix(first, `<script type="text/javascript" nonce="test-nonce">const Ziggy=`) {
		t.Fatalf("unexpected first script prefix: %s", first[:min(120, len(first))])
	}
	if !strings.Contains(first, jsroutes.RouteFunction()) {
		t.Fatal("first script missing bundled route() helper")
	}
	if !gen.Generated() {
		t.Fatal("expected Generated() == true after first script")
	}

	// Second script call emits MergeScript.
	second, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{"admin"}, Nonce: "test-nonce"})
	if err != nil {
		t.Fatalf("Generate second: %v", err)
	}
	wantSecond := `<script type="text/javascript" nonce="test-nonce">Object.assign(Ziggy.routes,{"users.show":{"uri":"users/{user}","methods":["GET","HEAD"],"parameters":["user"]}});</script>`
	if second != wantSecond {
		t.Fatalf("second script =\n%s\nwant:\n%s", second, wantSecond)
	}

	// Reset restores full script generation.
	gen.Reset()
	if gen.Generated() {
		t.Fatal("expected Generated() == false after Reset")
	}
}

func TestSkipRouteFunction(t *testing.T) {
	t.Parallel()

	z, err := jsroutes.New(
		[]jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}},
		jsroutes.WithConfig(jsroutes.Config{
			URL:               "https://example.test",
			SkipRouteFunction: true,
		}),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	out, err := z.Script("")
	if err != nil {
		t.Fatalf("Script: %v", err)
	}
	want := `<script type="text/javascript">const Ziggy={"url":"https://example.test","port":null,"defaults":{},"routes":{"home":{"uri":"/","methods":["GET","HEAD"]}}};</script>`
	if out != want {
		t.Fatalf("Script() =\n%s\nwant:\n%s", out, want)
	}
}

func TestFileAndTypesGeneration(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "posts.index", URI: "posts", Methods: []string{"GET", "HEAD"}},
		{Name: "comments.store", URI: "posts/{post}/comments", Methods: []string{"POST"}},
		{Name: "comments.show", URI: "posts/{post}/comments/{comment:uuid}", Methods: []string{"GET", "HEAD"}},
		{Name: "reactions.store", URI: "posts/{post}/reactions/{reaction?}", Methods: []string{"POST"}},
	}

	z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	fileOut, err := z.File()
	if err != nil {
		t.Fatalf("File: %v", err)
	}
	if !strings.HasPrefix(fileOut, "const Ziggy = {") || !strings.HasSuffix(fileOut, "export { Ziggy };\n") {
		t.Fatalf("unexpected File() output:\n%s", fileOut)
	}

	dtsOut, err := z.Types()
	if err != nil {
		t.Fatalf("Types: %v", err)
	}
	wantDTS := `/* This file is generated by Ziggy. */
declare module 'ziggy-js' {
  interface RouteList {
    "posts.index": [],
    "comments.store": [
        {
            "name": "post",
            "required": true
        }
    ],
    "comments.show": [
        {
            "name": "post",
            "required": true
        },
        {
            "name": "comment",
            "required": true,
            "binding": "uuid"
        }
    ],
    "reactions.store": [
        {
            "name": "post",
            "required": true
        },
        {
            "name": "reaction",
            "required": false
        }
    ]
}
}
export {};
`
	if dtsOut != wantDTS {
		t.Fatalf("Types() =\n%s\nwant:\n%s", dtsOut, wantDTS)
	}
}

func TestGenerateFilesModesAndPaths(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "postComments.index", URI: "posts/{post}/comments", Methods: []string{"GET", "HEAD"}},
		{Name: "admin.dashboard", URI: "admin", Methods: []string{"GET", "HEAD"}},
	}

	base := t.TempDir()
	cfg := jsroutes.Config{
		URL:    "http://example.test",
		Except: []string{"admin.*"},
	}

	// Default path + --types + --url relative pathname.
	res, err := jsroutes.GenerateFiles(base, routes, cfg, jsroutes.GenerateFilesOptions{
		Types: true,
		URL:   "/foo/bar",
	})
	if err != nil {
		t.Fatalf("GenerateFiles: %v", err)
	}
	wantJS := filepath.Join(base, "resources", "js", "ziggy.js")
	wantDTS := filepath.Join(base, "resources", "js", "ziggy.d.ts")
	if res.JSPath != wantJS || res.TypesPath != wantDTS {
		t.Fatalf("paths = %+v, want js=%s dts=%s", res, wantJS, wantDTS)
	}
	jsBytes, err := os.ReadFile(wantJS)
	if err != nil {
		t.Fatalf("read js: %v", err)
	}
	if !strings.Contains(string(jsBytes), `"url":"http://example.test/foo/bar"`) {
		t.Fatalf("missing resolved pathname URL: %s", jsBytes)
	}
	if strings.Contains(string(jsBytes), "admin.dashboard") {
		t.Fatalf("excluded route leaked into ziggy.js: %s", jsBytes)
	}

	// Leading slash relative path stays confined inside baseDir (matching PHP).
	res2, err := jsroutes.GenerateFiles(base, routes, cfg, jsroutes.GenerateFilesOptions{
		Path:      "/resources/js/custom.ts",
		TypesOnly: true,
	})
	if err != nil {
		t.Fatalf("GenerateFiles TypesOnly: %v", err)
	}
	if res2.JSPath != "" {
		t.Fatalf("TypesOnly should not write JS, got %q", res2.JSPath)
	}
	if res2.TypesPath != filepath.Join(base, "resources", "js", "custom.d.ts") {
		t.Fatalf("TypesPath = %q", res2.TypesPath)
	}

	// Directory path appends /ziggy.js.
	dirTarget := filepath.Join(base, "resources", "js")
	if err := os.MkdirAll(dirTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	res3, err := jsroutes.GenerateFiles(base, routes, cfg, jsroutes.GenerateFilesOptions{
		Path: "resources/js",
	})
	if err != nil {
		t.Fatalf("GenerateFiles dir: %v", err)
	}
	if res3.JSPath != wantJS {
		t.Fatalf("dir target JSPath = %q, want %q", res3.JSPath, wantJS)
	}

	// Realpath writes to an absolute path outside baseDir.
	outside := filepath.Join(t.TempDir(), "nested", "out.js")
	res4, err := jsroutes.GenerateFiles(base, routes, cfg, jsroutes.GenerateFilesOptions{
		Path:     outside,
		Types:    true,
		Realpath: true,
	})
	if err != nil {
		t.Fatalf("GenerateFiles realpath: %v", err)
	}
	if res4.JSPath != outside || res4.TypesPath != strings.TrimSuffix(outside, ".js")+".d.ts" {
		t.Fatalf("realpath result = %+v", res4)
	}
}

func TestBundledZiggyJSMetadataAndNodeExecution(t *testing.T) {
	t.Parallel()

	meta := jsroutes.UpstreamJSMetadata()
	if meta.Version != jsroutes.UpstreamJSVersion || meta.Commit != jsroutes.UpstreamCommit || meta.License != "MIT" {
		t.Fatalf("unexpected JS metadata: %+v", meta)
	}
	fn := jsroutes.RouteFunction()
	sum := sha256.Sum256([]byte(fn))
	if hex.EncodeToString(sum[:]) != meta.SHA256 {
		t.Fatalf("embedded route.umd.js SHA-256 mismatch: got %x, want %s", sum, meta.SHA256)
	}
	dts := jsroutes.TypeDefinitions()
	dtsSum := sha256.Sum256([]byte(dts))
	if hex.EncodeToString(dtsSum[:]) != meta.TypesSHA256 {
		t.Fatalf("embedded index.d.ts SHA-256 mismatch: got %x, want %s", dtsSum, meta.TypesSHA256)
	}
	if len(meta.BundledDependencies) != 1 || meta.BundledDependencies[0].Name != "qs-esm" || meta.BundledDependencies[0].License != "BSD-3-Clause" {
		t.Fatalf("unexpected bundled dependencies metadata: %+v", meta.BundledDependencies)
	}

	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	routes := []jsroutes.Route{
		{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
		{Name: "posts.show", URI: "posts/{post:slug}", Methods: []string{"GET", "HEAD"}},
		{Name: "team.events", URI: "events/{event}", Domain: "{team}.example.test", Methods: []string{"GET", "HEAD"}},
		{Name: "admin.secret", URI: "admin/secret", Methods: []string{"GET", "HEAD"}},
	}
	z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		URL:      "https://example.test",
		Defaults: map[string]string{"team": "acme"},
		Except:   []string{"admin.*"},
	}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	scriptTag, err := z.Script("")
	if err != nil {
		t.Fatalf("Script: %v", err)
	}
	jsBody := strings.TrimPrefix(scriptTag, `<script type="text/javascript">`)
	jsBody = strings.TrimSuffix(jsBody, `</script>`)

	// Simulate a browser <script> environment using node:vm (no CommonJS module/exports).
	jsBytes, err := json.Marshal(jsBody)
	if err != nil {
		t.Fatalf("marshal script body: %v", err)
	}
	harness := `
const assert = require('node:assert/strict');
const vm = require('node:vm');
const sandbox = { URL, URLSearchParams, decodeURIComponent, encodeURI, RegExp, Object, Array, String, Number, Error, WeakMap };
sandbox.globalThis = sandbox;
sandbox.self = sandbox;
vm.runInNewContext(` + string(jsBytes) + `, sandbox);
const route = sandbox.route;
assert.equal(route('home'), 'https://example.test');
assert.equal(route('posts.show', { id: 1, slug: 'hello-world' }), 'https://example.test/posts/hello-world');
assert.equal(route('team.events', 42), 'https://acme.example.test/events/42');
assert.equal(route().has('admin.secret'), false);
assert.equal(route().has('posts.show'), true);
console.log('OK');
`
	cmd := exec.Command(nodePath, "-e", harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node execution failed: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", out)
	}
}

func TestRouteDeduplicationRegularFallbackRegularNoDuplicateKeys(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "dup", URI: "v1", Methods: []string{"GET", "HEAD"}},
		{Name: "other", URI: "other", Methods: []string{"GET", "HEAD"}},
		{Name: "dup", URI: "{fallbackPlaceholder}", Methods: []string{"GET", "HEAD"}, IsFallback: true},
		{Name: "dup", URI: "v3", Methods: []string{"GET", "HEAD"}},
	}

	z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := routeNames(z.Routes()); !slices.Equal(got, []string{"other", "dup"}) {
		t.Fatalf("route names = %v, want [other dup]", got)
	}
	raw, err := z.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	if strings.Count(raw, `"dup":`) != 1 {
		t.Fatalf("duplicate JSON key emitted for dup: %s", raw)
	}
	if !strings.Contains(raw, `"uri":"v3"`) {
		t.Fatalf("expected winning v3 definition: %s", raw)
	}
}
