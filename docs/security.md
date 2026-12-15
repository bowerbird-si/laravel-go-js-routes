# Security

Trust boundaries, `<script>` context escaping, Content Security Policy nonces, fail-closed route filtering, and filesystem confinement in `laravel-go-js-routes`.

## Trust boundaries

Application route definitions, filtering configuration (`Only`, `Except`, `Groups`), and the configured base output directory are trusted. Request-derived base URLs, CSP nonces, route metadata strings, default parameter values, and CLI output paths are treated as untrusted data at every serialization and filesystem boundary.

See the full maintainer threat model in [`design/threat-model.md`](../design/threat-model.md) and report vulnerabilities through GitHub private vulnerability reporting as described in [`SECURITY.md`](../SECURITY.md).

## HTML `<script>` context escaping

Every JSON string serialized by `ToJSON`, `Script`, `MergeScript`, `JSONScript`, `File`, and `Types` escapes `<` (`\u003c`), `>` (`\u003e`), `&` (`\u0026`), `U+2028` (`\u2028`), and `U+2029` (`\u2029`). This prevents `</script>`, `<script`, `<!--`, `-->`, and JavaScript line-terminator breakouts in both executable `<script type="text/javascript">` tags and non-executable `<script id="ziggy-routes-json" type="application/json">` tags.

The bundled `ziggy-js` runtime (`assets/route.umd.js`) is synced from the pinned MIT commit by `scripts/sync-ziggy-js.py`, SHA-256 verified, and checked to contain no `</script`, `<!--`, `-->`, `U+2028`, or `U+2029`.

## Content Security Policy (CSP) nonces

Nonces passed to `Script`, `MergeScript`, or `@routes` are validated by `jsroutes.ValidateNonce` before rendering: control characters, whitespace, invalid UTF-8, and HTML attribute/tag metacharacters (`"`, `'`, `<`, `>`, `&`, `` ` ``, `\`) are rejected with `ErrInvalidNonce`. Accepted nonces are additionally HTML-attribute escaped before emitting `nonce="..."`.

Applications must generate a fresh, cryptographically random nonce per HTTP response, or use JSON mode (`@routes(json: true)` / `z.JSONScript()`) with a bundler-loaded `ziggy-js` runtime so no inline executable script is emitted.

## Fail-closed route filtering

- Setting both `Only` and `Except` returns `ErrConflictingFilters`.
- Requesting an unconfigured group returns `ErrUnknownGroup`.
- Setting an empty `Only` slice (`[]string{}`) or an empty group matches zero routes.
- `Ziggy.Filter` narrows an already-filtered route set and never re-exposes routes excluded by `Config.Except`.
- Route names, parameter names, default keys, and binding keys equal to `__proto__`, `constructor`, or `prototype` are rejected with `ErrInvalidRouteName`.
- Wildcard matching (`MatchPattern`) uses a linear-memory scan with no regex compilation or backtracking.

**Application responsibility:** Hiding routes from Ziggy output reduces client-side surface exposure, but is never a substitute for server-side authentication and authorization middleware on protected routes.

## Filesystem confinement

When `Realpath` is `false` (the default for `GenerateFiles` and `ziggy:generate`), output paths are confined inside the application base directory using `os.Root`. Parent-directory traversal (`..`) and symbolic links on any directory or leaf component are rejected with `ErrPathTraversal`. Files are written to a unique temporary file in the target directory, synced, closed, and atomically renamed.
