package jsroutes_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

type fixtureFile struct {
	Group string        `json:"group"`
	Cases []fixtureCase `json:"cases"`
}

type fixtureCase struct {
	ID  string          `json:"id"`
	Out json.RawMessage `json:"out"`
}

func loadFixtureFile(t *testing.T, name string) fixtureFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return f
}

func assertJSONEquivalent(t *testing.T, caseID, gotJSON, wantJSON string) {
	t.Helper()
	var gotVal, wantVal any
	if err := json.Unmarshal([]byte(gotJSON), &gotVal); err != nil {
		t.Fatalf("[%s] invalid got JSON: %v\n%s", caseID, err, gotJSON)
	}
	if err := json.Unmarshal([]byte(wantJSON), &wantVal); err != nil {
		t.Fatalf("[%s] invalid want JSON: %v\n%s", caseID, err, wantJSON)
	}
	if !reflect.DeepEqual(gotVal, wantVal) {
		t.Fatalf("[%s] JSON mismatch:\ngot:  %s\nwant: %s", caseID, gotJSON, wantJSON)
	}

	gotOrder := extractRouteKeyOrder(t, gotJSON)
	wantOrder := extractRouteKeyOrder(t, wantJSON)
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("[%s] route key order mismatch: got %v, want %v", caseID, gotOrder, wantOrder)
	}
}

func extractRouteKeyOrder(t *testing.T, payloadJSON string) []string {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payloadJSON), &top); err != nil {
		return nil
	}
	routesRaw, ok := top["routes"]
	if !ok {
		return nil
	}
	return extractObjectKeys(routesRaw)
}

func extractObjectKeys(raw []byte) []string {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	tok, err := dec.Token()
	if err != nil {
		return nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil
	}
	var keys []string
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			return keys
		}
		if k, ok := kTok.(string); ok {
			keys = append(keys, k)
		}
		var discard json.RawMessage
		if err := dec.Decode(&discard); err != nil {
			return keys
		}
	}
	return keys
}

func withGETHead(methods ...string) []string {
	if len(methods) == 1 && methods[0] == "GET" {
		return []string{"GET", "HEAD"}
	}
	return methods
}

func fallbackRoute(name string) jsroutes.Route {
	return jsroutes.Route{
		Name:       name,
		URI:        "{fallbackPlaceholder}",
		Methods:    []string{"GET", "HEAD"},
		Wheres:     map[string]string{"fallbackPlaceholder": ".*"},
		IsFallback: true,
	}
}

func TestConformanceManifestCount(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		RouteUMDSHA256 string         `json:"route_umd_sha256"`
		Files          map[string]int `json:"files"`
		TotalCases     int            `json:"total_cases"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if manifest.TotalCases != 45 {
		t.Fatalf("manifest total_cases = %d, want 45", manifest.TotalCases)
	}
	if meta := jsroutes.UpstreamJSMetadata(); meta.SHA256 != manifest.RouteUMDSHA256 {
		t.Fatalf("bundled route.umd.js sha256 %s != manifest %s", meta.SHA256, manifest.RouteUMDSHA256)
	}
}

func TestConformancePayload(t *testing.T) {
	t.Parallel()

	f := loadFixtureFile(t, "payload.json")
	if len(f.Cases) != 13 {
		t.Fatalf("expected 13 payload cases, got %d", len(f.Cases))
	}

	type payloadOut struct {
		JSON string `json:"json"`
	}
	type cacheOut struct {
		BeforeKeys     []string `json:"before_keys"`
		CachedKeys     []string `json:"cached_keys"`
		AfterClearKeys []string `json:"after_clear_keys"`
	}

	for _, tc := range f.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var out payloadOut
			switch tc.ID {
			case "payload-basic-url-and-routes":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New([]jsroutes.Route{
					{Name: "", URI: "/", Methods: withGETHead("GET")},
					{Name: "home", URI: "home", Methods: withGETHead("GET")},
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "posts.show", URI: "posts/{post}", Methods: withGETHead("GET")},
					{Name: "posts.store", URI: "posts", Methods: []string{"POST"}, Middleware: []string{"auth", "role:admin"}},
					{Name: "postComments.show", URI: "/posts/{post}/comments/{comment:uuid}", Methods: withGETHead("GET")},
					{Name: "generated::abc123", URI: "internal", Methods: withGETHead("GET")},
				}, jsroutes.WithConfig(jsroutes.Config{URL: "http://example.test/"}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, err := z.ToJSON()
				if err != nil {
					t.Fatalf("[%s] ToJSON: %v", tc.ID, err)
				}
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-custom-url-and-port":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{{Name: "root", URI: "/", Methods: withGETHead("GET")}},
					jsroutes.WithConfig(jsroutes.Config{URL: "http://example.test"}),
					jsroutes.WithURL("https://api.example.test:8443/sub/"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-defaults-non-empty":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{{Name: "posts.show", URI: "{locale}/posts/{post}", Methods: withGETHead("GET")}},
					jsroutes.WithConfig(jsroutes.Config{
						URL:      "https://example.test",
						Defaults: map[string]string{"locale": "en", "version": "v1"},
					}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-domain-and-parameters-order":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{{
						Name:    "tenant.comments.show",
						URI:     "posts/{post}/comments/{comment?}",
						Domain:  "{account}.example.test",
						Methods: withGETHead("GET"),
					}},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-wheres-constraints":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{
						{Name: "slashes", URI: "slashes/{slug}", Methods: []string{"POST"}, Wheres: map[string]string{"slug": ".*"}},
						{Name: "users.posts.show", URI: "users/{id}/posts/{slug}", Methods: withGETHead("GET"), Wheres: map[string]string{"id": "[0-9]+", "slug": "[a-z0-9-]+"}},
					},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-bindings-multiple-scoped":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{{
						Name:    "blog.post.tag",
						URI:     "blog/{category:id}/{post:slug}/{tag:slug}",
						Methods: withGETHead("GET"),
					}},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-fallbacks-ordered-last":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{
						{Name: "home", URI: "home", Methods: withGETHead("GET")},
						fallbackRoute("fallback"),
						{Name: "users.index", URI: "users", Methods: withGETHead("GET")},
					},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-middleware-all":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{
						{Name: "home", URI: "home", Methods: withGETHead("GET")},
						{Name: "posts.store", URI: "posts", Methods: []string{"POST"}, Middleware: []string{"auth", "role:admin"}},
						{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET"), Middleware: []string{"role:admin"}},
					},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test", MiddlewareAll: true}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-middleware-filtered":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{
						{Name: "posts.store", URI: "posts", Methods: []string{"POST"}, Middleware: []string{"web", "auth", "role:admin", "verified"}},
						{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET"), Middleware: []string{"role:admin"}},
					},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test", MiddlewareFilter: []string{"auth", "verified"}}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-numeric-route-names":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{
						{Name: "a", URI: "a", Methods: withGETHead("GET")},
						{Name: "3", URI: "3", Methods: withGETHead("GET")},
						{Name: "b", URI: "b", Methods: withGETHead("GET")},
						fallbackRoute("404"),
					},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-empty-routes":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(nil, jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				// Go encodes empty routes as JSON object "{}" (compatible with Object.assign and ziggy-js).
				want := `{"url":"https://example.test","port":null,"defaults":{},"routes":{}}`
				if got != want {
					t.Fatalf("[%s] got %s, want %s", tc.ID, got, want)
				}

			case "payload-any-methods":
				_ = json.Unmarshal(tc.Out, &out)
				z, err := jsroutes.New(
					[]jsroutes.Route{{
						Name:    "webhook",
						URI:     "webhook",
						Methods: []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
					}},
					jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "payload-cache-clear":
				var cOut cacheOut
				_ = json.Unmarshal(tc.Out, &cOut)
				cache := jsroutes.NewRouteCache()
				current := []jsroutes.Route{{Name: "home", URI: "home", Methods: withGETHead("GET")}}
				before, _ := jsroutes.New(cache.Get(func() []jsroutes.Route { return current }), jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
				current = append(current, jsroutes.Route{Name: "users.index", URI: "users", Methods: withGETHead("GET")})
				cached, _ := jsroutes.New(cache.Get(func() []jsroutes.Route { return current }), jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
				cache.Clear()
				afterClear, _ := jsroutes.New(cache.Get(func() []jsroutes.Route { return current }), jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))

				if got := routeNames(before.Routes()); !slices.Equal(got, cOut.BeforeKeys) {
					t.Fatalf("[%s] before = %v, want %v", tc.ID, got, cOut.BeforeKeys)
				}
				if got := routeNames(cached.Routes()); !slices.Equal(got, cOut.CachedKeys) {
					t.Fatalf("[%s] cached = %v, want %v", tc.ID, got, cOut.CachedKeys)
				}
				if got := routeNames(afterClear.Routes()); !slices.Equal(got, cOut.AfterClearKeys) {
					t.Fatalf("[%s] after_clear = %v, want %v", tc.ID, got, cOut.AfterClearKeys)
				}

			default:
				t.Fatalf("unhandled payload case %q", tc.ID)
			}
		})
	}
}

func TestConformanceFiltering(t *testing.T) {
	t.Parallel()

	f := loadFixtureFile(t, "filtering.json")
	if len(f.Cases) != 12 {
		t.Fatalf("expected 12 filtering cases, got %d", len(f.Cases))
	}

	type payloadOut struct {
		JSON string `json:"json"`
	}

	sixRoutes := []jsroutes.Route{
		{Name: "home", URI: "home", Methods: withGETHead("GET")},
		{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
		{Name: "posts.show", URI: "posts/{post}", Methods: withGETHead("GET")},
		{Name: "posts.store", URI: "posts", Methods: []string{"POST"}},
		{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")},
		{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
	}
	fourRoutes := []jsroutes.Route{
		{Name: "home", URI: "home", Methods: withGETHead("GET")},
		{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
		{Name: "posts.show", URI: "posts/{post}", Methods: withGETHead("GET")},
		{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
	}
	fourPosts := []jsroutes.Route{
		{Name: "home", URI: "home", Methods: withGETHead("GET")},
		{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
		{Name: "posts.show", URI: "posts/{post}", Methods: withGETHead("GET")},
		{Name: "posts.store", URI: "posts", Methods: []string{"POST"}},
	}

	for _, tc := range f.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var out payloadOut
			_ = json.Unmarshal(tc.Out, &out)

			switch tc.ID {
			case "filter-only-config":
				z, err := jsroutes.New(sixRoutes, jsroutes.WithConfig(jsroutes.Config{
					URL:  "https://example.test",
					Only: []string{"posts.s*", "home"},
				}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-except-config":
				z, err := jsroutes.New(sixRoutes, jsroutes.WithConfig(jsroutes.Config{
					URL:    "https://example.test",
					Except: []string{"posts.s*", "home", "admin.*"},
				}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-nested-dot-wildcards":
				z, err := jsroutes.New([]jsroutes.Route{
					{Name: "foo", URI: "foo", Methods: withGETHead("GET")},
					{Name: "foo.bar", URI: "foo/bar", Methods: withGETHead("GET")},
					{Name: "foo.bar.baz", URI: "foo/bar/baz", Methods: withGETHead("GET")},
				}, jsroutes.WithConfig(jsroutes.Config{
					URL:    "https://example.test",
					Except: []string{"foo.bar.*"},
				}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-group-single":
				z, err := jsroutes.New(fourRoutes,
					jsroutes.WithConfig(jsroutes.Config{
						URL:    "https://example.test",
						Except: []string{"posts.*"},
						Groups: map[string][]string{
							"authors": {"home", "posts.*"},
							"admin":   {"admin.*"},
						},
					}),
					jsroutes.WithGroups("authors"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-group-multiple":
				z, err := jsroutes.New(fourRoutes,
					jsroutes.WithConfig(jsroutes.Config{
						URL: "https://example.test",
						Groups: map[string][]string{
							"home":  {"home"},
							"posts": {"posts.*"},
							"admin": {"admin.*"},
						},
					}),
					jsroutes.WithGroups("home", "posts"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-group-all-negative":
				z, err := jsroutes.New([]jsroutes.Route{
					{Name: "home", URI: "home", Methods: withGETHead("GET")},
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")},
					{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
				},
					jsroutes.WithConfig(jsroutes.Config{
						URL:    "https://example.test",
						Groups: map[string][]string{"authors": {"!home", "!posts.*", "!postComments.*"}},
					}),
					jsroutes.WithGroups("authors"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-group-mixed-positive-negative":
				z, err := jsroutes.New(fourPosts,
					jsroutes.WithConfig(jsroutes.Config{
						URL:    "https://example.test",
						Groups: map[string][]string{"authors": {"posts.*", "!posts.index"}},
					}),
					jsroutes.WithGroups("authors"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-multiple-groups-negative-strings":
				z, err := jsroutes.New(fourRoutes,
					jsroutes.WithConfig(jsroutes.Config{
						URL: "https://example.test",
						Groups: map[string][]string{
							"home":  {"!posts.*"},
							"posts": {"!home"},
						},
					}),
					jsroutes.WithGroups("home", "posts"),
				)
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-direct-method-include":
				z, err := jsroutes.New(fourPosts, jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.Filter([]string{"posts.s*", "home"}, true).ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-direct-method-exclude":
				z, err := jsroutes.New(fourPosts, jsroutes.WithConfig(jsroutes.Config{URL: "https://example.test"}))
				if err != nil {
					t.Fatalf("[%s] New: %v", tc.ID, err)
				}
				got, _ := z.Filter([]string{"posts.s*", "home"}, false).ToJSON()
				assertJSONEquivalent(t, tc.ID, got, out.JSON)

			case "filter-both-only-and-except-php-reference":
				// Intentional fail-closed divergence: setting both Only and Except returns ErrConflictingFilters.
				_, err := jsroutes.New([]jsroutes.Route{
					{Name: "home", URI: "home", Methods: withGETHead("GET")},
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "posts.store", URI: "posts", Methods: []string{"POST"}},
					{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
				}, jsroutes.WithConfig(jsroutes.Config{
					URL:    "https://example.test",
					Only:   []string{"home", "posts.*"},
					Except: []string{"posts.store"},
				}))
				if !errors.Is(err, jsroutes.ErrConflictingFilters) {
					t.Fatalf("[%s] err = %v, want ErrConflictingFilters", tc.ID, err)
				}

			case "filter-unconfigured-group-php-reference":
				// Intentional fail-closed divergence: unknown group returns ErrUnknownGroup.
				_, err := jsroutes.New([]jsroutes.Route{
					{Name: "home", URI: "home", Methods: withGETHead("GET")},
					{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
				},
					jsroutes.WithConfig(jsroutes.Config{
						URL:    "https://example.test",
						Except: []string{"admin.*"},
						Groups: map[string][]string{"public": {"home"}},
					}),
					jsroutes.WithGroups("missing"),
				)
				if !errors.Is(err, jsroutes.ErrUnknownGroup) {
					t.Fatalf("[%s] err = %v, want ErrUnknownGroup", tc.ID, err)
				}

			default:
				t.Fatalf("unhandled filtering case %q", tc.ID)
			}
		})
	}
}

func assertScriptTagEquivalent(t *testing.T, caseID, gotHTML, wantHTML string) {
	t.Helper()
	gotOpen, gotBody, ok1 := splitScriptTag(gotHTML)
	wantOpen, wantBody, ok2 := splitScriptTag(wantHTML)
	if !ok1 || !ok2 {
		t.Fatalf("[%s] malformed script tag:\ngot:  %s\nwant: %s", caseID, gotHTML, wantHTML)
	}
	if gotOpen != wantOpen {
		t.Fatalf("[%s] open tag = %q, want %q", caseID, gotOpen, wantOpen)
	}

	switch {
	case strings.HasPrefix(wantBody, "const Ziggy=") && strings.HasSuffix(wantBody, ";"):
		if !strings.HasPrefix(gotBody, "const Ziggy=") || !strings.HasSuffix(gotBody, ";") {
			t.Fatalf("[%s] unexpected script body:\ngot:  %s\nwant: %s", caseID, gotBody, wantBody)
		}
		assertJSONEquivalent(t, caseID,
			strings.TrimSuffix(strings.TrimPrefix(gotBody, "const Ziggy="), ";"),
			strings.TrimSuffix(strings.TrimPrefix(wantBody, "const Ziggy="), ";"),
		)
	case strings.HasPrefix(wantBody, "Object.assign(Ziggy.routes,") && strings.HasSuffix(wantBody, ");"):
		if !strings.HasPrefix(gotBody, "Object.assign(Ziggy.routes,") || !strings.HasSuffix(gotBody, ");") {
			t.Fatalf("[%s] unexpected merge body:\ngot:  %s\nwant: %s", caseID, gotBody, wantBody)
		}
		gotJSON := strings.TrimSuffix(strings.TrimPrefix(gotBody, "Object.assign(Ziggy.routes,"), ");")
		wantJSON := strings.TrimSuffix(strings.TrimPrefix(wantBody, "Object.assign(Ziggy.routes,"), ");")
		assertJSONEquivalent(t, caseID, `{"routes":`+gotJSON+`}`, `{"routes":`+wantJSON+`}`)
	default:
		assertJSONEquivalent(t, caseID, gotBody, wantBody)
	}
}

func splitScriptTag(s string) (openTag, body string, ok bool) {
	if !strings.HasPrefix(s, "<script") || !strings.HasSuffix(s, "</script>") {
		return "", "", false
	}
	idx := strings.IndexByte(s, '>')
	if idx == -1 {
		return "", "", false
	}
	return s[:idx+1], s[idx+1 : len(s)-len("</script>")], true
}

func TestConformanceBlade(t *testing.T) {
	t.Parallel()

	f := loadFixtureFile(t, "blade.json")
	if len(f.Cases) != 8 {
		t.Fatalf("expected 8 blade cases, got %d", len(f.Cases))
	}

	type bladeCallOut struct {
		Mode                string `json:"mode"`
		OpenTag             string `json:"open_tag"`
		ZiggyJSON           string `json:"ziggy_json"`
		IncludesRouteFn     bool   `json:"includes_route_function"`
		RouteFunctionSHA256 string `json:"route_function_sha256"`
		CloseTag            string `json:"close_tag"`
		HTML                string `json:"html"`
	}
	type bladeOut struct {
		Calls    []bladeCallOut    `json:"calls"`
		Compiled map[string]string `json:"compiled"`
	}

	postRoute := []jsroutes.Route{{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")}}

	for _, tc := range f.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var out bladeOut
			if err := json.Unmarshal(tc.Out, &out); err != nil {
				t.Fatalf("[%s] unmarshal out: %v", tc.ID, err)
			}

			switch tc.ID {
			case "blade-full-script-with-helper":
				gen := jsroutes.NewBladeRouteGenerator(postRoute, jsroutes.Config{URL: "https://example.test"})
				got, err := gen.Generate(jsroutes.GenerateOptions{})
				if err != nil {
					t.Fatalf("[%s] Generate: %v", tc.ID, err)
				}
				want := out.Calls[0]
				if !strings.HasPrefix(got, want.OpenTag+"const Ziggy=") || !strings.HasSuffix(got, want.CloseTag) {
					t.Fatalf("[%s] unexpected wrapper", tc.ID)
				}
				inner := strings.TrimSuffix(strings.TrimPrefix(got, want.OpenTag+"const Ziggy="), want.CloseTag)
				sep := ";(function"
				idx := strings.Index(inner, sep)
				if idx == -1 {
					t.Fatalf("[%s] missing bundled route.umd.js in script", tc.ID)
				}
				assertJSONEquivalent(t, tc.ID, inner[:idx], want.ZiggyJSON)
				fnBytes := []byte(inner[idx+1:])
				sum := sha256.Sum256(fnBytes)
				if hex.EncodeToString(sum[:]) != want.RouteFunctionSHA256 {
					t.Fatalf("[%s] route fn sha256 = %x, want %s", tc.ID, sum, want.RouteFunctionSHA256)
				}

			case "blade-full-script-skip-route-function":
				gen := jsroutes.NewBladeRouteGenerator(postRoute, jsroutes.Config{URL: "https://example.test", SkipRouteFunction: true})
				got, err := gen.Generate(jsroutes.GenerateOptions{})
				if err != nil {
					t.Fatalf("[%s] Generate: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got, out.Calls[0].HTML)

			case "blade-script-with-nonce":
				gen := jsroutes.NewBladeRouteGenerator(postRoute, jsroutes.Config{URL: "https://example.test", SkipRouteFunction: true})
				got, err := gen.Generate(jsroutes.GenerateOptions{Nonce: "nonce-abc123"})
				if err != nil {
					t.Fatalf("[%s] Generate: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got, out.Calls[0].HTML)

			case "blade-json-mode":
				gen := jsroutes.NewBladeRouteGenerator(postRoute, jsroutes.Config{URL: "https://example.test"})
				got, err := gen.Generate(jsroutes.GenerateOptions{JSON: true})
				if err != nil {
					t.Fatalf("[%s] Generate: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got, out.Calls[0].HTML)

			case "blade-repeated-calls-merge-script":
				gen := jsroutes.NewBladeRouteGenerator([]jsroutes.Route{
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "admin.users.index", URI: "admin/users", Methods: withGETHead("GET")},
				}, jsroutes.Config{
					URL:               "https://example.test",
					SkipRouteFunction: true,
					Groups:            map[string][]string{"guest": {"posts.*"}, "admin": {"admin.*"}},
				})
				got1, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{"guest"}, Nonce: "nonce-1"})
				if err != nil {
					t.Fatalf("[%s] call 1: %v", tc.ID, err)
				}
				got2, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{"admin"}, Nonce: "nonce-1"})
				if err != nil {
					t.Fatalf("[%s] call 2: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got1, out.Calls[0].HTML)
				assertScriptTagEquivalent(t, tc.ID, got2, out.Calls[1].HTML)

			case "blade-json-does-not-mark-generated":
				gen := jsroutes.NewBladeRouteGenerator(postRoute, jsroutes.Config{URL: "https://example.test", SkipRouteFunction: true})
				got1, err := gen.Generate(jsroutes.GenerateOptions{JSON: true})
				if err != nil {
					t.Fatalf("[%s] call 1: %v", tc.ID, err)
				}
				got2, err := gen.Generate(jsroutes.GenerateOptions{})
				if err != nil {
					t.Fatalf("[%s] call 2: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got1, out.Calls[0].HTML)
				assertScriptTagEquivalent(t, tc.ID, got2, out.Calls[1].HTML)

			case "blade-group-list-with-nonce":
				gen := jsroutes.NewBladeRouteGenerator([]jsroutes.Route{
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "users.show", URI: "users/{user}", Methods: withGETHead("GET")},
					{Name: "secret.index", URI: "secret", Methods: withGETHead("GET")},
				}, jsroutes.Config{
					URL:               "https://example.test",
					SkipRouteFunction: true,
					Groups:            map[string][]string{"guest": {"posts.*"}, "admin": {"users.*"}},
				})
				got, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{"guest", "admin"}, Nonce: "csp-xyz"})
				if err != nil {
					t.Fatalf("[%s] Generate: %v", tc.ID, err)
				}
				assertScriptTagEquivalent(t, tc.ID, got, out.Calls[0].HTML)

			case "blade-compile-directives":
				// Go compiles @routes in subpackage bladejsroutes (verified in bladejsroutes/blade_test.go);
				// confirm the fixture lists all 6 directive forms.
				if len(out.Compiled) != 6 {
					t.Fatalf("[%s] expected 6 compiled forms, got %d", tc.ID, len(out.Compiled))
				}

			default:
				t.Fatalf("unhandled blade case %q", tc.ID)
			}
		})
	}
}

func assertJSFileEquivalent(t *testing.T, caseID, gotContent, wantContent string) {
	t.Helper()
	const (
		prefix = "const Ziggy = "
		suffix = ";\nif (typeof window !== 'undefined' && typeof window.Ziggy !== 'undefined') {\n  Object.assign(Ziggy.routes, window.Ziggy.routes);\n}\nexport { Ziggy };\n"
	)
	if !strings.HasPrefix(gotContent, prefix) || !strings.HasSuffix(gotContent, suffix) {
		t.Fatalf("[%s] unexpected JS file framing:\n%s", caseID, gotContent)
	}
	if !strings.HasPrefix(wantContent, prefix) || !strings.HasSuffix(wantContent, suffix) {
		t.Fatalf("[%s] unexpected want JS file framing:\n%s", caseID, wantContent)
	}
	gotJSON := strings.TrimSuffix(strings.TrimPrefix(gotContent, prefix), suffix)
	wantJSON := strings.TrimSuffix(strings.TrimPrefix(wantContent, prefix), suffix)
	assertJSONEquivalent(t, caseID, gotJSON, wantJSON)
}

func TestConformanceCommand(t *testing.T) {
	t.Parallel()

	f := loadFixtureFile(t, "command.json")
	if len(f.Cases) != 12 {
		t.Fatalf("expected 12 command cases, got %d", len(f.Cases))
	}

	type cmdOut struct {
		ExitCode int               `json:"exit_code"`
		Stdout   string            `json:"stdout"`
		Files    map[string]string `json:"files"`
	}

	twoRoutes := []jsroutes.Route{
		{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")},
		{Name: "slashes", URI: "slashes/{slug}", Wheres: map[string]string{"slug": ".*"}, Methods: withGETHead("GET")},
	}
	threeRoutes := append(slices.Clone(twoRoutes), jsroutes.Route{Name: "admin.dashboard", URI: "admin", Methods: withGETHead("GET")})
	onePost := []jsroutes.Route{{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")}}

	for _, tc := range f.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var out cmdOut
			if err := json.Unmarshal(tc.Out, &out); err != nil {
				t.Fatalf("[%s] unmarshal out: %v", tc.ID, err)
			}

			base := t.TempDir()
			var (
				routes []jsroutes.Route
				cfg    = jsroutes.Config{URL: "http://example.test"}
				opts   jsroutes.GenerateFilesOptions
			)

			switch tc.ID {
			case "command-default-file":
				routes = twoRoutes
			case "command-custom-url-and-defaults":
				cfg.Defaults = map[string]string{"locale": "en"}
				routes = []jsroutes.Route{{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")}}
				opts.URL = "http://example.org"
			case "command-custom-relative-url":
				routes = []jsroutes.Route{{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")}}
				opts.URL = "/foo/bar"
			case "command-except-option":
				routes = threeRoutes
				opts.HasExcept = true
				opts.Except = []string{"admin.*"}
			case "command-only-option":
				routes = threeRoutes
				opts.HasOnly = true
				opts.Only = []string{"postComments.index", "slashes"}
			case "command-group-option":
				cfg.Except = []string{"admin.*"}
				cfg.Groups = map[string][]string{"admin": {"admin.*"}}
				routes = []jsroutes.Route{
					{Name: "postComments.index", URI: "posts/{post}/comments", Methods: withGETHead("GET")},
					{Name: "admin.dashboard", URI: "admin", Methods: withGETHead("GET")},
				}
				opts.Path = "resources/js/admin.js"
				opts.Groups = []string{"admin"}
			case "command-types-file":
				routes = []jsroutes.Route{
					{Name: "posts.index", URI: "posts", Methods: withGETHead("GET")},
					{Name: "comments.store", URI: "posts/{post}/comments", Methods: []string{"POST"}},
					{Name: "comments.show", URI: "posts/{post}/comments/{comment:uuid}", Methods: withGETHead("GET")},
					{Name: "reactions.store", URI: "posts/{post}/reactions/{reaction?}", Methods: []string{"POST"}},
				}
				opts.Types = true
			case "command-types-only":
				cfg.OutputPath = "resources/js/custom.js"
				routes = onePost
				opts.TypesOnly = true
			case "command-types-custom-path":
				routes = onePost
				opts.Path = "resources/js/x.ts"
				opts.TypesPath = "resources/types/routes.d.ts"
			case "command-directory-path":
				if err := os.MkdirAll(filepath.Join(base, "resources", "js"), 0o755); err != nil {
					t.Fatal(err)
				}
				routes = onePost
				opts.Path = "resources/js"
				opts.Types = true
			case "command-types-empty":
				routes = nil
				opts.TypesOnly = true
			case "command-path-strips-extensions":
				routes = onePost
				opts.Path = "resources/js/z.d.ts"
				opts.Types = true
			default:
				t.Fatalf("unhandled command case %q", tc.ID)
			}

			if _, err := jsroutes.GenerateFiles(base, routes, cfg, opts); err != nil {
				t.Fatalf("[%s] GenerateFiles: %v", tc.ID, err)
			}

			// Verify exact set of generated files and their contents.
			var gotFiles []string
			if err := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				rel, relErr := filepath.Rel(base, p)
				if relErr != nil {
					return relErr
				}
				gotFiles = append(gotFiles, filepath.ToSlash(rel))
				return nil
			}); err != nil {
				t.Fatalf("[%s] walk: %v", tc.ID, err)
			}
			slices.Sort(gotFiles)

			wantFiles := make([]string, 0, len(out.Files))
			for rel := range out.Files {
				wantFiles = append(wantFiles, rel)
			}
			slices.Sort(wantFiles)
			if !slices.Equal(gotFiles, wantFiles) {
				t.Fatalf("[%s] files = %v, want %v", tc.ID, gotFiles, wantFiles)
			}

			for rel, wantContent := range out.Files {
				raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
				if err != nil {
					t.Fatalf("[%s] read %s: %v", tc.ID, rel, err)
				}
				gotContent := string(raw)
				switch {
				case strings.HasSuffix(rel, ".js"):
					assertJSFileEquivalent(t, tc.ID, gotContent, wantContent)
				case tc.ID == "command-types-empty":
					wantValidTS := "/* This file is generated by Ziggy. */\ndeclare module 'ziggy-js' {\n  interface RouteList {}\n}\nexport {};\n"
					if gotContent != wantValidTS {
						t.Fatalf("[%s] empty .d.ts =\n%s\nwant:\n%s", tc.ID, gotContent, wantValidTS)
					}
				default:
					if gotContent != wantContent {
						t.Fatalf("[%s] %s mismatch:\ngot:\n%s\nwant:\n%s", tc.ID, rel, gotContent, wantContent)
					}
				}
			}
		})
	}
}

func TestCustomOutputFormatters(t *testing.T) {
	t.Parallel()

	cfg := jsroutes.Config{
		URL: "https://example.test",
		CustomFile: func(p jsroutes.Payload) (string, error) {
			return "// custom file " + p.URL + "\n", nil
		},
		CustomTypes: func(p jsroutes.Payload) (string, error) {
			return "// custom types " + p.URL + "\n", nil
		},
		CustomScript: func(p jsroutes.Payload, fn, nonceAttr string) (string, error) {
			return "<script" + nonceAttr + ">custom(" + p.URL + ")</script>", nil
		},
		CustomMergeScript: func(p jsroutes.Payload, nonceAttr string) (string, error) {
			return "<script" + nonceAttr + ">merge(" + p.URL + ")</script>", nil
		},
		CustomJSON: func(p jsroutes.Payload) (string, error) {
			return "<script type=\"application/json\">" + p.URL + "</script>", nil
		},
	}

	z, err := jsroutes.New([]jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}, jsroutes.WithConfig(cfg))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got, err := z.File(); err != nil || got != "// custom file https://example.test\n" {
		t.Fatalf("CustomFile = %q, %v", got, err)
	}
	if got, err := z.Types(); err != nil || got != "// custom types https://example.test\n" {
		t.Fatalf("CustomTypes = %q, %v", got, err)
	}
	if got, err := z.Script("n1"); err != nil || got != `<script nonce="n1">custom(https://example.test)</script>` {
		t.Fatalf("CustomScript = %q, %v", got, err)
	}
	if got, err := z.MergeScript("n1"); err != nil || got != `<script nonce="n1">merge(https://example.test)</script>` {
		t.Fatalf("CustomMergeScript = %q, %v", got, err)
	}
	if got, err := z.JSONScript(); err != nil || got != `<script type="application/json">https://example.test</script>` {
		t.Fatalf("CustomJSON = %q, %v", got, err)
	}
}
