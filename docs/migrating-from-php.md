# Migrating from PHP

Map PHP `tightenco/ziggy` configuration keys, Blade directives, Artisan flags, and methods to `laravel-go-js-routes`, and review deliberate differences.

## API and configuration mapping

| PHP (`tightenco/ziggy`) | Go (`laravel-go-js-routes`) |
| --- | --- |
| `new Ziggy($group, $url)` | `jsroutes.New(routes, jsroutes.WithConfig(cfg), jsroutes.WithGroups(...), jsroutes.WithURL(...))` |
| `new Ziggy` from Laravel router | `laraveljsroutes.FromSource(router, ...)` or `laraveljsroutes.From(ctx).ZiggyForRequest(req)` |
| `$ziggy->toArray()` | `z.Payload()` |
| `$ziggy->toJson()` / `json_encode($ziggy)` | `z.ToJSON()` / `json.Marshal(z)` |
| `$ziggy->filter($patterns, $include)` | `z.Filter(patterns, include)` (returns a new immutable `*jsroutes.Ziggy`) |
| `Ziggy::clearRoutes()` | `cache := jsroutes.NewRouteCache(); cache.Clear()` |
| `(new BladeRouteGenerator)->generate($group, $nonce, $json)` | `jsroutes.NewBladeRouteGenerator(routes, cfg).Generate(opts)` |
| `@routes` / `@routes('admin')` / `@routes(nonce: '...')` / `@routes(json: true)` | `bladejsroutes.Option(router, cfg)` in [`goblade`](https://oss.bowerbird.si/goblade/) |
| `php artisan ziggy:generate` | `go run . ziggy:generate` (registered by `laraveljsroutes.New(...)`) |
| `config('ziggy.only')` / `config('ziggy.except')` | `Config.Only` / `Config.Except` (or `ZIGGY_ONLY` / `ZIGGY_EXCEPT`) |
| `config('ziggy.groups')` | `Config.Groups` |
| `config('ziggy.middleware')` | `Config.MiddlewareAll` / `Config.MiddlewareFilter` (or `ZIGGY_MIDDLEWARE`) |
| `config('ziggy.skip-route-function')` | `Config.SkipRouteFunction` (or `ZIGGY_SKIP_ROUTE_FUNCTION`) |
| `config('ziggy.output.path')` / `types-path` | `Config.OutputPath` / `Config.TypesPath` |
| `config('ziggy.output.*')` custom classes | `Config.CustomFile`, `CustomTypes`, `CustomScript`, `CustomMergeScript`, `CustomJSON` |
| `URL::defaults(['locale' => 'en'])` | `Config.Defaults` or `jsroutes.WithDefaults(...)` |

## Before and after

PHP:

```php
config([
    'ziggy.except' => ['admin.*'],
    'ziggy.groups' => ['admin' => ['admin.*']],
]);

$json = (new Ziggy('admin', 'https://example.com'))->toJson();
```

Go:

```go
cfg := jsroutes.Config{
	URL:    "https://example.com",
	Except: []string{"admin.*"},
	Groups: map[string][]string{"admin": {"admin.*"}},
}
z, err := laraveljsroutes.FromSource(router, jsroutes.WithConfig(cfg), jsroutes.WithGroups("admin"))
if err != nil {
	return err
}
jsonOut, err := z.ToJSON()
```

## Deliberate differences from PHP

- **Conflicting `Only` and `Except` (`filter.only_and_except_conflict`):** `laravel-go-js-routes` returns `jsroutes.ErrConflictingFilters` when both `Only` and `Except` are set. Configure one or the other, or combine positive and `!` negated patterns inside a group.
- **Unknown groups and empty `Only` (`filter.unconfigured_group`):** Requesting a group name not defined in `Config.Groups` returns `jsroutes.ErrUnknownGroup`. Passing a non-nil empty `Only` slice (`[]string{}`) or an empty group matches zero routes.
- **Implicit Eloquent route-model bindings (`payload.implicit_eloquent_bindings`):** Go has no PHP Eloquent reflection. Declare custom binding keys via `{param:field}` URI segments (such as `/posts/{post:slug}`) or populate `Route.Bindings`.
- **Laravel Folio (`payload.folio_routes`):** Folio is a PHP-only page-based routing package with no Go equivalent. Pass page routes as standard `jsroutes.Route` entries.
- **Empty route collections and empty TypeScript `RouteList`:** Empty `routes` serialize as `{}` (a JSON object, compatible with `Object.assign` and `ziggy-js`), and an empty `ziggy.d.ts` emits `interface RouteList {}`.
- **String default parameters and immutable `Filter`:** `Config.Defaults` stores `map[string]string` values (convert numeric defaults to strings), and `Ziggy.Filter` returns a new immutable `*jsroutes.Ziggy` instead of mutating the receiver.
- **Fixed HTML-safe JSON encoding:** `ToJSON()` always escapes `<`, `>`, `&`, `U+2028`, and `U+2029` without accepting PHP `json_encode` bitmask flags.
- **Per-render merge state:** `BladeRouteGenerator` holds its `generated` flag per instance (and `bladejsroutes.WithRenderState(ctx)` holds it per request context) instead of process-global static state.
- **Route `wheres` in `laraveljsroutes`:** `go.laravel.com` v0.3.0 `web.Route` does not yet expose `Route.Where` regex patterns on the route metadata struct. Catch-all `{param...}` and `{fallback...}` segments are translated automatically to `wheres[param] = ".*"`; attach custom regex constraints in `jsroutes.Route.Wheres` when constructing routes directly.
