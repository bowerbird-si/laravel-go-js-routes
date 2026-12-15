# Security

Trust boundaries, `<script>` context escaping, Content Security Policy nonces, fail-closed route filtering, and filesystem confinement in `laravel-go-js-routes`.

## Trust boundaries

Application route definitions, filtering configuration (`Only`, `Except`, `Groups`), and the configured base output directory are trusted. Request-derived base URLs, CSP nonces, route metadata strings, default parameter values, and CLI output paths are treated as untrusted data at every serialization and filesystem boundary.

See the full maintainer threat model in [`design/threat-model.md`](../design/threat-model.md) and report vulnerabilities through GitHub private vulnerability reporting as described in [`SECURITY.md`](../SECURITY.md).

## HTML `<script>` context escaping

In all built-in serializers (`ToJSON`, `Script`, `MergeScript`, `JSONScript`, `File`, and `Types`), every JSON string escapes `<` (`\u003c`), `>` (`\u003e`), `&` (`\u0026`), `U+2028` (`\u2028`), and `U+2029` (`\u2029`). This prevents `</script>`, `<script`, `<!--`, `-->`, and JavaScript line-terminator breakouts in both executable `<script type="text/javascript">` tags and non-executable `<script id="ziggy-routes-json" type="application/json">` tags. Custom formatter callbacks (`Config.CustomScript`, `CustomMergeScript`, `CustomJSON`, `CustomFile`, `CustomTypes`) return final output directly and are trusted application code.

The bundled `ziggy-js` runtime (`assets/route.umd.js`, which bundles `qs-esm` v8.0.2 under BSD-3-Clause) and TypeScript definitions (`assets/index.d.ts`) are synced from pinned Git blobs by `scripts/sync-ziggy-js.py`, verified against pinned SHA-256 digests, and checked to contain no `</script`, `<!--`, `-->`, `U+2028`, or `U+2029`.

## Content Security Policy (CSP) nonces

Nonces passed to `Script`, `MergeScript`, or `@routes` are validated by `jsroutes.ValidateNonce` before rendering: non-empty nonces must consist exclusively of ASCII CSP3 base64 / base64url token characters (`[A-Za-z0-9+/=_-]`), rejecting all whitespace (including Unicode whitespace), C0/C1 control characters, invalid UTF-8, and HTML metacharacters with `ErrInvalidNonce`. Accepted nonces are additionally HTML-attribute escaped before emitting `nonce="..."`.

Applications must generate a fresh, cryptographically random nonce per HTTP response, or use JSON mode (`@routes(json: true)` / `z.JSONScript()`) with a bundler-loaded `ziggy-js` runtime so no inline executable script is emitted.

## Fail-closed route filtering

- Setting both `Only` and `Except` returns `ErrConflictingFilters`.
- Requesting an unconfigured group or blank group name returns `ErrUnknownGroup`.
- Passing an empty `Only` slice (`[]string{}`), an empty group, or an explicit empty group list (`WithGroups()`, `@routes([])`) matches zero routes.
- Configured `Groups` intentionally select per-surface route sets that take precedence over default `Only` or `Except` filters (so an app can exclude `admin.*` by default while exposing an explicit `admin` group on admin layouts).
- `go.laravel.com/config.Env` treats blank environment values (`ZIGGY_ONLY=`) as unset; to export zero routes through environment variables, set `ZIGGY_EXCEPT=*` or `ZIGGY_ONLY=,`, pass `jsroutes.Config{Only: []string{}}` in Go, or use `laraveljsroutes.LoadConfigMap`.
- `Ziggy.Filter` narrows an already-filtered route set and never re-exposes routes excluded by `Config.Except`.
- Route names, template-extracted and explicit parameter names, default keys, and binding keys equal to `__proto__`, `constructor`, or `prototype` are rejected with `ErrInvalidRouteName`.
- Wildcard matching (`MatchPattern`) splits on `*` and scans segments left-to-right in `O(len(pattern) + len(name))` worst-case time with no regex compilation or backtracking.

**Application responsibility:** Hiding routes from Ziggy output reduces client-side surface exposure, but is never a substitute for server-side authentication and authorization middleware on protected routes.

## Filesystem confinement

When `Realpath` is `false` (the default for `GenerateFiles` and `ziggy:generate`), output paths are confined inside the application base directory using `os.Root`. Parent-directory traversal (`..`) and symbolic links checked while stepping through directory components are rejected with `ErrPathTraversal`, and `os.Root` confines all filesystem access inside the configured root even under concurrent directory changes. Both destination paths and formatted outputs are validated before any file is written, colliding JS and `.d.ts` targets are rejected with `ErrInvalidPath`, and writes use a unique temporary file in the target directory followed by sync, close, and atomic rename.
