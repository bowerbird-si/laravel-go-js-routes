# Troubleshooting

Diagnose and fix common errors returned by `jsroutes`, `laraveljsroutes`, and `bladejsroutes`.

## `jsroutes: cannot configure both only and except route filters` (`ErrConflictingFilters`)

- **Cause:** Both `Config.Only` and `Config.Except` (or both `ZIGGY_ONLY` and `ZIGGY_EXCEPT`, or both `--only` and `--except` on `ziggy:generate`) were set at the same time.
- **Fix:** Set either `Only` or `Except`, not both. To include a prefix while excluding specific routes, define a group with positive and `!` negated patterns such as `[]string{"posts.*", "!posts.store"}`.

## `jsroutes: unknown route group` (`ErrUnknownGroup`)

- **Cause:** `@routes('name')`, `jsroutes.WithGroups("name")`, or `ziggy:generate --group=name` requested a group key that does not exist in `Config.Groups`.
- **Fix:** Add the group key to `Config.Groups` or fix the typo in the template or CLI flag.

## `jsroutes: invalid CSP nonce` (`ErrInvalidNonce`)

- **Cause:** The nonce passed to `Script`, `MergeScript`, `@routes(nonce: '...')`, or `bladejsroutes.WithNonce` contains whitespace, control characters, invalid UTF-8, or HTML metacharacters (`"`, `'`, `<`, `>`, `&`, `` ` ``, `\`).
- **Fix:** Pass a clean base64, base64url, hex, or alphanumeric CSP nonce generated per request.

## `jsroutes: invalid base URL` (`ErrInvalidURL`)

- **Cause:** `Config.URL`, `WithURL`, or `--url` contained control characters, invalid UTF-8, a protocol-relative URL (`//host`), an invalid port, or a non-HTTP(S) scheme.
- **Fix:** Supply an `http://` or `https://` origin (for example `https://example.com`) or a relative path (for example `/app`) when using `WithURL` or `--url`.

## `jsroutes: output path escapes base directory` (`ErrPathTraversal`)

- **Cause:** `GenerateFiles` or `ziggy:generate` (without `--realpath`) received a path containing `..`, a volume prefix, or a symbolic link inside the base directory.
- **Fix:** Write to a real path inside the application root (such as `resources/js/ziggy.js`), or pass `--realpath` / `Realpath: true` explicitly when targeting an external path.

## `laraveljsroutes: router is nil` (`ErrNilRouter`)

- **Cause:** `FromSource`, `ServeJSON`, or `bladejsroutes.Option` received a nil `*routing.Router` or nil `RouteSource`.
- **Fix:** Pass a constructed `*routing.Router` or `*laravel.App`, or register `laraveljsroutes.New(...)` in `laravel.Options.Packages` so the package binds the router automatically.

## Repeated `@routes` emits the full helper twice in `goblade`

- **Cause:** `env.Render` was called without `bladejsroutes.WithRenderState(ctx)`.
- **Fix:** Wrap each request's context with `bladejsroutes.WithRenderState(ctx)` before passing `goblade.WithContext(ctx)` to `env.Render`.
