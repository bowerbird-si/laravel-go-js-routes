# Blade directive and CLI

Render inline `<script>` or JSON route payloads with the `goblade` `@routes` directive, and generate ES module and TypeScript files with `ziggy:generate`.

## `@routes` directive in `goblade`

Register `bladejsroutes.Option(router, cfg)` (or `bladejsroutes.CoreOption(routes, cfg)` without Laravel) on `goblade.New`, or `bladejsroutes.LaravelOption(router, cfg)` on `goblade/laravel.Package`.

Supported template calls:

```blade
@routes
@routes('admin')
@routes(['guest', 'users'])
@routes(null, 'request-nonce')
@routes(nonce: 'request-nonce')
@routes(['guest', 'users'], 'request-nonce')
@routes(json: true)
```

### Per-request context helpers

Attach per-request state via context before calling `env.Render`:

- `bladejsroutes.WithNonce(ctx, nonce)` supplies a CSP nonce when the template omits an explicit nonce argument.
- `bladejsroutes.WithRequestURL(ctx, laraveljsroutes.RequestURL(req))` sets the request's scheme, host, and port.
- `bladejsroutes.WithDefaults(ctx, defaults)` sets default route parameters for that render.
- `bladejsroutes.WithRenderState(ctx)` tracks whether `@routes` already rendered on the current page: the first non-JSON `@routes` emits the full `const Ziggy=...` block plus `route()`, and subsequent `@routes` calls in the same render emit `Object.assign(Ziggy.routes,...)`.

Always create a fresh `WithRenderState` per HTTP request so merge state never leaks across concurrent requests.

## JSON mode and `SkipRouteFunction`

- `@routes(json: true)` (or `z.JSONScript()`) emits `<script id="ziggy-routes-json" type="application/json">...</script>`, which `ziggy-js` reads automatically without requiring an inline script CSP nonce.
- Setting `Config.SkipRouteFunction = true` omits the bundled `route.umd.js` helper from `<script type="text/javascript">` when your frontend imports `ziggy-js` through a bundler.

## `ziggy:generate` CLI command

Installing `laraveljsroutes.New(...)` registers the `ziggy:generate` console command:

```shellscript
go run . ziggy:generate
go run . ziggy:generate resources/js/routes.js --types
go run . ziggy:generate --types-only --types=resources/types/routes.d.ts
go run . ziggy:generate resources/js/admin.js --group=admin --url=https://admin.example.com
go run . ziggy:generate --only=home,posts.*
go run . ziggy:generate --except=admin.*
```

| Flag / Argument | Description | Default |
| --- | --- | --- |
| `[PATH]` | Output file or directory path (directories append `/ziggy.js`) | `Config.OutputPath` (`resources/js/ziggy.js`) |
| `--types[=PATH]` | Also generate a TypeScript `.d.ts` declaration file | `false` |
| `--types-only` | Generate only the `.d.ts` file without `.js` | `false` |
| `--realpath` | Treat paths as pre-resolved paths instead of confining to `BasePath` | `false` |
| `--url` | Override base URL (absolute `http`/`https` URL or relative pathname) | `Config.URL` |
| `--group` | Named group(s) from `Config.Groups` (comma-separated or repeatable) | unset |
| `--only` | Comma-separated route name patterns to include | unset |
| `--except` | Comma-separated route name patterns to exclude | unset |

When `--realpath` is false, output paths are confined inside the application base directory with `os.Root`, rejecting `..` traversal and symbolic links.

## Bundled `ziggy-js` runtime

`jsroutes.RouteFunction()` returns the unmodified MIT `dist/route.umd.js` bundle from `tightenco/ziggy` v2.7.0, synced and hash-verified by `scripts/sync-ziggy-js.py`. Inspect provenance at runtime with `jsroutes.UpstreamJSMetadata()`.
