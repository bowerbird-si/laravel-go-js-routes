package jsroutes_test

import (
	"path/filepath"
	"strings"
	"testing"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

func FuzzMatchPattern(f *testing.F) {
	f.Add("posts.*", "posts.show")
	f.Add("*a*a*a*b", "aaaaaaaaaaaaaaaaaaaaaaaa")
	f.Add("admin.*", "admin.users.index")
	f.Add("*", "anything")
	f.Add("", "")

	f.Fuzz(func(t *testing.T, pattern, name string) {
		_ = jsroutes.MatchPattern(pattern, name)
	})
}

func FuzzValidateNonce(f *testing.F) {
	f.Add("")
	f.Add("test-nonce")
	f.Add(`" onload="alert(1)`)
	f.Add("</script>")
	f.Add("dGVzdC1ub25jZQ==")

	f.Fuzz(func(t *testing.T, nonce string) {
		if err := jsroutes.ValidateNonce(nonce); err == nil {
			for _, bad := range []string{`"`, `'`, `<`, `>`, `&`, "`", `\`, "\r", "\n", "\x00", " ", "\u2028", "\u2029"} {
				if strings.Contains(nonce, bad) {
					t.Fatalf("ValidateNonce accepted forbidden %q in %q", bad, nonce)
				}
			}
		}
	})
}

func FuzzScriptOutput(f *testing.F) {
	f.Add("posts.show", "posts/{post}", "https://example.test", "en", "nonce-1")
	f.Add("evil", "a/</script><script>alert(1)</script>", "https://example.test/<!--", "\u2028\u2029", "abc")

	f.Fuzz(func(t *testing.T, name, uri, rawURL, defVal, nonce string) {
		z, err := jsroutes.New(
			[]jsroutes.Route{{Name: name, URI: uri, Methods: []string{"GET", "HEAD"}}},
			jsroutes.WithConfig(jsroutes.Config{
				URL:      rawURL,
				Defaults: map[string]string{"locale": defVal},
			}),
		)
		if err != nil {
			return
		}
		for _, render := range []func() (string, error){
			func() (string, error) { return z.Script(nonce) },
			func() (string, error) { return z.MergeScript(nonce) },
			z.JSONScript,
		} {
			out, err := render()
			if err != nil {
				continue
			}
			openEnd := strings.IndexByte(out, '>')
			if openEnd == -1 || !strings.HasSuffix(out, "</script>") {
				t.Fatalf("malformed script tag: %q", out)
			}
			inner := strings.ToLower(out[openEnd+1 : len(out)-len("</script>")])
			for _, forbidden := range []string{"</script", "<script", "<!--", "-->", "\u2028", "\u2029"} {
				if strings.Contains(inner, forbidden) {
					t.Fatalf("script output contained forbidden %q", forbidden)
				}
			}
		}
	})
}

func FuzzResolveURL(f *testing.F) {
	f.Add("https://example.test", "/foo/bar")
	f.Add("https://example.test:8080", "http://other.test:3000/")
	f.Add("https://example.test", "javascript:alert(1)")
	f.Add("https://example.test", "//evil.test")

	f.Fuzz(func(t *testing.T, baseURL, raw string) {
		resolved, err := jsroutes.ResolveURL(baseURL, raw)
		if err == nil {
			lower := strings.ToLower(resolved)
			if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") {
				t.Fatalf("ResolveURL accepted dangerous scheme: %q", resolved)
			}
		}
	})
}

func FuzzGenerateFilesPath(f *testing.F) {
	f.Add("resources/js/ziggy.js", "")
	f.Add("../escape.js", "")
	f.Add("/resources/js/custom.ts", "resources/js/custom.d.ts")
	f.Add("resources/js/same.js", "resources/js/same.js")
	f.Add("a\\..\\..\\b.js", "")

	f.Fuzz(func(t *testing.T, path, typesPath string) {
		base := t.TempDir()
		res, err := jsroutes.GenerateFiles(
			base,
			[]jsroutes.Route{{Name: "home", URI: "/", Methods: []string{"GET", "HEAD"}}},
			jsroutes.Config{URL: "https://example.test"},
			jsroutes.GenerateFilesOptions{
				Path:      path,
				TypesPath: typesPath,
			},
		)
		if err != nil {
			return
		}
		for _, written := range []string{res.JSPath, res.TypesPath} {
			if written == "" {
				continue
			}
			if !strings.HasPrefix(written, base+string(filepath.Separator)) {
				t.Fatalf("wrote outside baseDir: %q not under %q", written, base)
			}
		}
	})
}
