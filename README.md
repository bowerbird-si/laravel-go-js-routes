# laravel-go-js-routes

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-js-routes/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-js-routes/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-js-routes) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-js-routes/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2045%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`tightenco/ziggy`](https://github.com/tighten/ziggy): export named Laravel routes and the `route()` helper to JavaScript.

It produces matching route JSON, inline `<script>` blocks with CSP nonces, ES modules, and TypeScript declarations on Laravel for Go, tested against fixtures that PHP itself generates.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-js-routes
```

```go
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
}
```

The same code is in [`example_test.go`](example_test.go) (CI compiles and runs it). See [`laraveljsroutes/example_test.go`](laraveljsroutes/example_test.go) for Laravel for Go integration and [`bladejsroutes/example_test.go`](bladejsroutes/example_test.go) for the `goblade` `@routes` directive.

## PHP parity

<!-- kit:parity -->
Follows [tightenco/ziggy](https://github.com/tighten/ziggy) 2.7.0 (commit `332b33cdffae`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 36 | 32 | 4 | 0 | 45 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-js-routes/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **`filter.only_and_except_conflict`:** Returns `jsroutes.ErrConflictingFilters` when both `Only` and `Except` filters are configured at the same time.
- **`filter.unconfigured_group`:** Returns `jsroutes.ErrUnknownGroup` when a requested group is not defined in `Config.Groups`, and matches zero routes for a non-nil empty `Only` slice or an empty group.
- **`payload.implicit_eloquent_bindings`:** Go has no PHP Eloquent reflection; declare route model binding keys explicitly via `{param:field}` URI segments or `Route.Bindings`.
- **`payload.folio_routes`:** Laravel Folio is a PHP-only page-based routing package with no Go equivalent; pass page routes as regular `jsroutes.Route` entries.
- **Empty route collections and TypeScript declarations:** Empty `routes` serialize as `{}` (a JSON object) and empty `ziggy.d.ts` emits `interface RouteList {}`.
- **String defaults, immutable `Filter`, and fixed JSON escaping:** `Config.Defaults` holds `map[string]string`, `Ziggy.Filter` returns a new immutable `*jsroutes.Ziggy`, and `ToJSON()` uses fixed HTML-safe escaping (`<`, `>`, `&`, `U+2028`, `U+2029`) without `json_encode` flag arguments.
- **Per-render merge state:** `BladeRouteGenerator` and `bladejsroutes.WithRenderState` scope `@routes` merge tracking per render rather than using process-global mutable state.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-js-routes/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-js-routes` | `go.laravel.com` v0.7.0 | v0.7.0 | v0.7.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
38 tests · 45 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-js-routes`](https://github.com/bowerbird-si/laravel-rust-js-routes): the Rust version of this package.
- [`goblade`](https://github.com/bowerbird-si/goblade) ([docs](https://oss.bowerbird.si/goblade/)): blade template engine for Laravel for Go.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [tightenco/ziggy](https://github.com/tighten/ziggy) v2.7.0 (MIT) and bundles the unmodified
[`ziggy-js`](https://github.com/tighten/ziggy) v2.7.0 runtime (`dist/route.umd.js`, which bundles
[`qs-esm`](https://github.com/payloadcms/qs-esm) v8.0.2 under BSD-3-Clause) and TypeScript definitions
(`src/js/index.d.ts`) via `scripts/sync-ziggy-js.py`. Frontend projects using a bundler can also install
`ziggy-js` directly via npm (`npm install ziggy-js`) or read the embedded definitions from
`jsroutes.TypeDefinitions()`. All third-party licence notices are in [NOTICE](NOTICE) and [LICENSES/](LICENSES/).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
