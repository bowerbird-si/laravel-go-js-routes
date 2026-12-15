package jsroutes_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

func TestScriptContextEscaping(t *testing.T) {
	t.Parallel()

	payload := "</script><script>alert(1)</script><!-- -->\u2028\u2029&"
	urlPayload := "https://example.test/</script><script>alert(1)</script><!-- -->&"
	routes := []jsroutes.Route{
		{
			Name:       "evil." + payload,
			URI:        "items/{id}/" + payload,
			Methods:    []string{"GET", "HEAD"},
			Domain:     "{sub}.example.test",
			Wheres:     map[string]string{"id": payload},
			Bindings:   map[string]string{"id": payload},
			Middleware: []string{payload},
		},
	}

	z, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		URL:           urlPayload,
		Defaults:      map[string]string{"locale": payload},
		MiddlewareAll: true,
	}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	outputs := map[string]func() (string, error){
		"ToJSON":      z.ToJSON,
		"Script":      func() (string, error) { return z.Script("valid-nonce-123+/=") },
		"MergeScript": func() (string, error) { return z.MergeScript("valid-nonce-123+/=") },
		"JSONScript":  z.JSONScript,
		"File":        z.File,
		"Types":       z.Types,
	}

	for name, fn := range outputs {
		out, err := fn()
		if err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
		// Strip only the single outer <script ...> and </script> wrapper when present.
		inner := out
		if strings.HasPrefix(inner, "<script") {
			openEnd := strings.IndexByte(inner, '>')
			if openEnd == -1 || !strings.HasSuffix(inner, "</script>") {
				t.Fatalf("%s malformed script wrapper: %s", name, out)
			}
			inner = inner[openEnd+1 : len(inner)-len("</script>")]
		}
		lower := strings.ToLower(inner)
		for _, forbidden := range []string{"</script", "<script", "<!--", "-->", "\u2028", "\u2029"} {
			if strings.Contains(lower, forbidden) {
				t.Errorf("%s inner output contains forbidden sequence %q", name, forbidden)
			}
		}
	}
}

func TestCSPNonceValidation(t *testing.T) {
	t.Parallel()

	z, err := jsroutes.New([]jsroutes.Route{
		{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	validNonces := []string{
		"",
		"test-nonce",
		"dGVzdC1ub25jZS0xMjM=",
		"abc_DEF-012+/=",
	}
	for _, nonce := range validNonces {
		if err := jsroutes.ValidateNonce(nonce); err != nil {
			t.Errorf("ValidateNonce(%q) unexpected error: %v", nonce, err)
		}
		if _, err := z.Script(nonce); err != nil {
			t.Errorf("Script(%q) unexpected error: %v", nonce, err)
		}
		if _, err := z.MergeScript(nonce); err != nil {
			t.Errorf("MergeScript(%q) unexpected error: %v", nonce, err)
		}
	}

	badNonces := []string{
		`" onload="alert(1)`,
		`' onclick='alert(1)`,
		"abc>def",
		"abc<def",
		"abc def",
		"abc\ndef",
		"abc\rdef",
		"abc\x00def",
		"abc&def",
		"abc`def",
		"abc\\def",
		"abc\u2028def",
		"abc\u00a0def", // Unicode NBSP
		"abc\u0085def", // C1 control NEL
		"abc:def",
		"=",
		"==",
		"abc===",
		"a=bc",
		string([]byte{0xff, 0xfe}),
	}
	for _, nonce := range badNonces {
		if err := jsroutes.ValidateNonce(nonce); !errors.Is(err, jsroutes.ErrInvalidNonce) {
			t.Errorf("ValidateNonce(%q) = %v, want ErrInvalidNonce", nonce, err)
		}
		if _, err := z.Script(nonce); !errors.Is(err, jsroutes.ErrInvalidNonce) {
			t.Errorf("Script(%q) = %v, want ErrInvalidNonce", nonce, err)
		}
		if _, err := z.MergeScript(nonce); !errors.Is(err, jsroutes.ErrInvalidNonce) {
			t.Errorf("MergeScript(%q) = %v, want ErrInvalidNonce", nonce, err)
		}
	}
}

func TestFailClosedFilteringNeverLeaksExcludedRoutes(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{
		{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}},
		{Name: "admin.secret", URI: "admin/secret", Methods: []string{"GET", "HEAD"}},
	}

	// Setting both Only and Except in Config fails closed.
	if _, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		Only:   []string{"home"},
		Except: []string{"admin.*"},
	})); !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("both Only and Except = %v, want ErrConflictingFilters", err)
	}

	// Setting both WithOnly and WithExcept fails closed.
	if _, err := jsroutes.New(routes, jsroutes.WithOnly("home"), jsroutes.WithExcept("admin.*")); !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("WithOnly + WithExcept = %v, want ErrConflictingFilters", err)
	}

	// Requesting an unknown group fails closed (never falls back to all routes).
	if _, err := jsroutes.New(routes,
		jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"admin.*"},
			Groups: map[string][]string{"public": {"home"}},
		}),
		jsroutes.WithGroups("nonexistent"),
	); !errors.Is(err, jsroutes.ErrUnknownGroup) {
		t.Fatalf("unknown group = %v, want ErrUnknownGroup", err)
	}

	// Multi-group with one unknown group fails closed.
	if _, err := jsroutes.New(routes,
		jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"admin.*"},
			Groups: map[string][]string{"public": {"home"}},
		}),
		jsroutes.WithGroups("public", "nonexistent"),
	); !errors.Is(err, jsroutes.ErrUnknownGroup) {
		t.Fatalf("multi unknown group = %v, want ErrUnknownGroup", err)
	}

	// Empty Only slice matches ZERO routes (no vacuous truth leak).
	zEmptyOnly, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		Only: []string{},
	}))
	if err != nil {
		t.Fatalf("empty Only: %v", err)
	}
	if len(zEmptyOnly.Routes()) != 0 {
		t.Fatalf("empty Only returned %d routes, want 0", len(zEmptyOnly.Routes()))
	}

	// Empty configured group matches ZERO routes.
	zEmptyGroup, err := jsroutes.New(routes,
		jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"admin.*"},
			Groups: map[string][]string{"empty": {}},
		}),
		jsroutes.WithGroups("empty"),
	)
	if err != nil {
		t.Fatalf("empty group: %v", err)
	}
	if len(zEmptyGroup.Routes()) != 0 {
		t.Fatalf("empty group returned %d routes, want 0", len(zEmptyGroup.Routes()))
	}

	// Calling Filter(["*"]) after Config.Except cannot re-expose excluded routes.
	zExcept, err := jsroutes.New(routes, jsroutes.WithConfig(jsroutes.Config{
		Except: []string{"admin.*"},
	}))
	if err != nil {
		t.Fatalf("Except: %v", err)
	}
	widened := zExcept.Filter([]string{"*"}, true)
	if _, found := widened.Payload().RouteByName("admin.secret"); found {
		t.Fatal("Filter(['*']) leaked route excluded by Config.Except")
	}

	// Explicit empty WithGroups() matches zero routes rather than widening.
	zEmptyGroups, err := jsroutes.New(routes,
		jsroutes.WithConfig(jsroutes.Config{
			Except: []string{"admin.*"},
			Groups: map[string][]string{"public": {"home"}},
		}),
		jsroutes.WithGroups(),
	)
	if err != nil {
		t.Fatalf("empty WithGroups(): %v", err)
	}
	if len(zEmptyGroups.Routes()) != 0 {
		t.Fatalf("empty WithGroups() returned %d routes, want 0", len(zEmptyGroups.Routes()))
	}

	// Empty group name "" fails closed with ErrUnknownGroup.
	if _, err := jsroutes.New(routes,
		jsroutes.WithConfig(jsroutes.Config{Groups: map[string][]string{"public": {"home"}}}),
		jsroutes.WithGroups(""),
	); !errors.Is(err, jsroutes.ErrUnknownGroup) {
		t.Fatalf("empty group name = %v, want ErrUnknownGroup", err)
	}

	// Non-nil empty Groups slice in BladeRouteGenerator and GenerateFiles matches 0 routes.
	gen := jsroutes.NewBladeRouteGenerator(routes, jsroutes.Config{
		URL:               "https://example.test",
		SkipRouteFunction: true,
		Groups:            map[string][]string{"public": {"home"}},
	})
	emptyGenHTML, err := gen.Generate(jsroutes.GenerateOptions{Groups: []string{}})
	if err != nil {
		t.Fatalf("Generate empty Groups: %v", err)
	}
	if !strings.Contains(emptyGenHTML, `"routes":{}`) {
		t.Fatalf("Generate with empty Groups widened routes: %s", emptyGenHTML)
	}
	emptyDir := t.TempDir()
	resEmpty, err := jsroutes.GenerateFiles(emptyDir, routes, jsroutes.Config{
		URL:    "https://example.test",
		Groups: map[string][]string{"public": {"home"}},
	}, jsroutes.GenerateFilesOptions{Groups: []string{}})
	if err != nil {
		t.Fatalf("GenerateFiles empty Groups: %v", err)
	}
	emptyJS, _ := os.ReadFile(resEmpty.JSPath)
	if !strings.Contains(string(emptyJS), `"routes":{}`) {
		t.Fatalf("GenerateFiles with empty Groups widened routes: %s", emptyJS)
	}

	// GenerateFiles with both Only and Except fails closed.
	if _, err := jsroutes.GenerateFiles(t.TempDir(), routes, jsroutes.Config{}, jsroutes.GenerateFilesOptions{
		Only:   []string{"home"},
		Except: []string{"admin.*"},
	}); !errors.Is(err, jsroutes.ErrConflictingFilters) {
		t.Fatalf("GenerateFiles conflicting filters = %v, want ErrConflictingFilters", err)
	}
}

func TestPrototypePollutionKeysRejected(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"__proto__", "constructor", "prototype"} {
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: key, URI: "x", Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("route name %q = %v, want ErrInvalidRouteName", key, err)
		}
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: "x/{" + key + "}", Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("param name %q = %v, want ErrInvalidRouteName", key, err)
		}
		// Explicit Route.Parameters must not bypass validation of template-extracted parameters.
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: "x/{" + key + "}", Parameters: []string{"safe"}, Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("template param %q with explicit Parameters = %v, want ErrInvalidRouteName", key, err)
		}
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: "x", Domain: "{" + key + "}.example.test", Parameters: []string{"safe"}, Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("domain param %q with explicit Parameters = %v, want ErrInvalidRouteName", key, err)
		}
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: "x/{id}", Bindings: map[string]string{key: "slug"}, Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("binding key %q = %v, want ErrInvalidRouteName", key, err)
		}
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: "x", Methods: []string{"GET"}},
		}, jsroutes.WithDefaults(map[string]string{key: "val"})); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("default key %q = %v, want ErrInvalidRouteName", key, err)
		}
	}

	// Malformed or nested brace placeholders are rejected.
	for _, badURI := range []string{"posts/{{__proto__}}", "posts/{unclosed", "posts/stray}", "posts/{}"} {
		if _, err := jsroutes.New([]jsroutes.Route{
			{Name: "ok", URI: badURI, Methods: []string{"GET"}},
		}); !errors.Is(err, jsroutes.ErrInvalidRouteName) {
			t.Errorf("malformed URI %q = %v, want ErrInvalidRouteName", badURI, err)
		}
	}
}

func TestInvalidURLsRejected(t *testing.T) {
	t.Parallel()

	badURLs := []string{
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"//evil.example.test",
		"https://example.test\nnewline",
		"https://example.test\u2028sep",
		"http://",
		"https://example.test:99999",
		string([]byte{0xff, 0xfe}),
	}
	for _, raw := range badURLs {
		if _, err := jsroutes.New(nil, jsroutes.WithURL(raw)); !errors.Is(err, jsroutes.ErrInvalidURL) {
			t.Errorf("WithURL(%q) = %v, want ErrInvalidURL", raw, err)
		}
	}
}

func TestGenerateFilesPathConfinementAndSymlinks(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	outside := t.TempDir()
	routes := []jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}

	// Explicit parent traversal rejected.
	for _, bad := range []string{"../escape.js", "resources/../../escape.js", "a\\..\\..\\escape.js"} {
		if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{}, jsroutes.GenerateFilesOptions{
			Path: bad,
		}); !errors.Is(err, jsroutes.ErrPathTraversal) {
			t.Errorf("GenerateFiles(%q) = %v, want ErrPathTraversal", bad, err)
		}
	}

	// Symlink directory inside base pointing outside rejected.
	linkDir := filepath.Join(base, "linkdir")
	if err := os.Symlink(outside, linkDir); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{}, jsroutes.GenerateFilesOptions{
		Path: "linkdir/ziggy.js",
	}); !errors.Is(err, jsroutes.ErrPathTraversal) {
		t.Errorf("symlink dir write = %v, want ErrPathTraversal", err)
	}

	// Symlink leaf file rejected.
	if err := os.MkdirAll(filepath.Join(base, "resources", "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	leafLink := filepath.Join(base, "resources", "js", "sym.js")
	if err := os.Symlink(filepath.Join(outside, "target.js"), leafLink); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{}, jsroutes.GenerateFilesOptions{
		Path: "resources/js/sym.js",
	}); !errors.Is(err, jsroutes.ErrPathTraversal) {
		t.Errorf("symlink leaf write = %v, want ErrPathTraversal", err)
	}
}

func TestBladeRouteGeneratorConcurrentIsolation(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}
	gen := jsroutes.NewBladeRouteGenerator(routes, jsroutes.Config{URL: "https://example.test"})

	const workers = 16
	results := make([]string, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			out, err := gen.Generate(jsroutes.GenerateOptions{Nonce: "n-123"})
			if err != nil {
				t.Errorf("worker %d: %v", idx, err)
				return
			}
			results[idx] = out
		}(i)
	}
	wg.Wait()

	fullCount, mergeCount := 0, 0
	for _, out := range results {
		switch {
		case strings.Contains(out, "const Ziggy="):
			fullCount++
		case strings.Contains(out, "Object.assign(Ziggy.routes,"):
			mergeCount++
		default:
			t.Errorf("unexpected output: %s", out)
		}
	}
	if fullCount != 1 || mergeCount != workers-1 {
		t.Fatalf("fullCount=%d mergeCount=%d, want 1 and %d", fullCount, mergeCount, workers-1)
	}
}

func TestMatchPatternNoBacktrackingExplosion(t *testing.T) {
	t.Parallel()

	pattern := strings.Repeat("*a", 40) + "*b"
	input := strings.Repeat("a", 500)

	start := time.Now()
	if jsroutes.MatchPattern(pattern, input) {
		t.Fatal("expected mismatch")
	}
	// Late-mismatch long suffix that triggers quadratic scans in two-pointer matchers.
	longSuffix := "*" + strings.Repeat("a", 5000) + "b"
	longInput := strings.Repeat("a", 50000) + "c"
	if jsroutes.MatchPattern(longSuffix, longInput) {
		t.Fatal("expected mismatch on long suffix")
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("MatchPattern took %v, expected linear time", elapsed)
	}
}

func TestRouteCacheAndBladeGeneratorDeepCopy(t *testing.T) {
	t.Parallel()

	orig := []jsroutes.Route{
		{
			Name:       "posts.show",
			URI:        "posts/{post}",
			Methods:    []string{"GET", "HEAD"},
			Wheres:     map[string]string{"post": "[0-9]+"},
			Bindings:   map[string]string{"post": "id"},
			Middleware: []string{"web"},
		},
	}

	cache := jsroutes.NewRouteCache()
	got1 := cache.Get(func() []jsroutes.Route { return orig })
	// Mutate both caller input and cache output nested maps/slices.
	orig[0].Methods[0] = "DELETE"
	orig[0].Wheres["post"] = "mutated"
	got1[0].Bindings["post"] = "hacked"
	got1[0].Middleware[0] = "evil"

	got2 := cache.Get(func() []jsroutes.Route { return nil })
	if got2[0].Methods[0] != "GET" || got2[0].Wheres["post"] != "[0-9]+" || got2[0].Bindings["post"] != "id" || got2[0].Middleware[0] != "web" {
		t.Fatalf("cache snapshot was mutated: %+v", got2[0])
	}

	gen := jsroutes.NewBladeRouteGenerator(got2, jsroutes.Config{URL: "https://example.test", SkipRouteFunction: true})
	got2[0].Bindings["post"] = "tampered"
	htmlOut, err := gen.Generate(jsroutes.GenerateOptions{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if strings.Contains(htmlOut, "tampered") || !strings.Contains(htmlOut, `"post":"id"`) {
		t.Fatalf("BladeRouteGenerator shared mutable route slice/map: %s", htmlOut)
	}
}

func TestGenerateFilesCollisionAndFormatterErrorLeaveDiskClean(t *testing.T) {
	t.Parallel()

	routes := []jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}}
	base := t.TempDir()

	// Confined collision: TypesPath resolves to the same path as JS output.
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{URL: "https://example.test"}, jsroutes.GenerateFilesOptions{
		Path:      "resources/js/ziggy.js",
		TypesPath: "resources/js/ziggy.js",
	}); !errors.Is(err, jsroutes.ErrInvalidPath) {
		t.Fatalf("confined collision = %v, want ErrInvalidPath", err)
	}

	// Realpath collision rejected before writing.
	sameAbs := filepath.Join(base, "same.js")
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{URL: "https://example.test"}, jsroutes.GenerateFilesOptions{
		Path:      sameAbs,
		TypesPath: sameAbs,
		Realpath:  true,
	}); !errors.Is(err, jsroutes.ErrInvalidPath) {
		t.Fatalf("realpath collision = %v, want ErrInvalidPath", err)
	}

	// Custom types formatter error leaves JS file unwritten.
	errBoom := errors.New("types formatter failed")
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{
		URL: "https://example.test",
		CustomTypes: func(jsroutes.Payload) (string, error) {
			return "", errBoom
		},
	}, jsroutes.GenerateFilesOptions{
		Path:  "resources/js/atomic.js",
		Types: true,
	}); !errors.Is(err, errBoom) {
		t.Fatalf("custom types error = %v, want errBoom", err)
	}
	if _, statErr := os.Stat(filepath.Join(base, "resources", "js", "atomic.js")); !os.IsNotExist(statErr) {
		t.Fatalf("JS file should not exist after failed types formatting: statErr=%v", statErr)
	}

	// Confined mode: existing out.js survives untouched when TypesPath is an existing directory.
	existingJS := filepath.Join(base, "resources", "js", "keep.js")
	if err := os.MkdirAll(filepath.Dir(existingJS), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingJS, []byte("// original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	typesDir := filepath.Join(base, "resources", "js", "isdir.d.ts")
	if err := os.MkdirAll(typesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{URL: "https://example.test"}, jsroutes.GenerateFilesOptions{
		Path:      "resources/js/keep.js",
		TypesPath: "resources/js/isdir.d.ts",
	}); !errors.Is(err, jsroutes.ErrInvalidPath) {
		t.Fatalf("types dir target = %v, want ErrInvalidPath", err)
	}
	after, err := os.ReadFile(existingJS)
	if err != nil {
		t.Fatalf("read existingJS: %v", err)
	}
	if string(after) != "// original\n" {
		t.Fatalf("existing JS file was modified after failed TypesPath check: %q", after)
	}

	// Realpath mode: symlinked parent directory aliasing JS and Types destinations is rejected.
	realDir := filepath.Join(base, "realdir")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(base, "aliasdir")
	if err := os.Symlink(realDir, aliasDir); err == nil {
		if _, err := jsroutes.GenerateFiles(base, routes, jsroutes.Config{URL: "https://example.test"}, jsroutes.GenerateFilesOptions{
			Path:      filepath.Join(realDir, "shared.js"),
			TypesPath: filepath.Join(aliasDir, "shared.js"),
			Realpath:  true,
		}); !errors.Is(err, jsroutes.ErrInvalidPath) {
			t.Fatalf("realpath symlink parent collision = %v, want ErrInvalidPath", err)
		}
		if _, statErr := os.Stat(filepath.Join(realDir, "shared.js")); !os.IsNotExist(statErr) {
			t.Fatalf("shared.js should not exist after rejected collision: %v", statErr)
		}
	}
}
