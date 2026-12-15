# Threat model

`laravel-go-js-routes` exports named Laravel routes and the `ziggy-js` JavaScript helper into inline HTML `<script>` blocks, JSON responses, and generated JavaScript / TypeScript files.

## Trust boundaries

| Trusted | Untrusted |
| --- | --- |
| Application route definitions, route-filtering configuration (`Only`, `Except`, `Groups`), and base output directory | Request-derived URLs (`req.Root()`, `--url`), request CSP nonces, route metadata values (URIs, domains, parameter names, `wheres`, bindings, middleware names), and CLI path arguments |
| Vendored `ziggy-js` v2.7.0 `dist/route.umd.js` synced from the pinned upstream commit | Any consumer-provided custom output callbacks or runtime JavaScript inputs passed to `route()` in the browser |

Adversaries:

- An attacker who controls part of a request host/URL, a route segment, a default parameter value, or a CSP nonce value and attempts HTML `<script>` breakout (`</script>`, `<!--`, `<script`, `-->`), JavaScript line-terminator breakout (`U+2028`, `U+2029`), or HTML attribute injection (`" onload="...`).
- A misconfiguration or template typo (such as setting both `Only` and `Except`, passing an unconfigured group name, or providing an empty include filter) that could accidentally leak routes excluded by `Except` into public HTML.
- A caller or CLI flag attempting path traversal (`../`) or symlink redirection when generating `ziggy.js` / `ziggy.d.ts` files relative to the application root.
- A crafted glob filter pattern (`*a*a*a*...`) attempting quadratic or exponential backtracking (ReDoS).

## Assets

- **Script and HTML boundary integrity:** emitted JSON and JavaScript embedded in `<script type="text/javascript">` and `<script id="ziggy-routes-json" type="application/json">` must never close the `<script>` tag, trigger HTML comment double-escaped script states, break JavaScript string literals, or inject HTML attributes.
- **Route filter confidentiality (fail-closed):** routes excluded by configuration must never be leaked by filter conflicts, empty filter lists, or unknown group names.
- **Filesystem confinement:** relative output paths generated without `--realpath` must stay within the configured base directory and refuse symlink traversal.
- **Concurrency safety:** per-render `@routes` merge state must never leak across concurrent HTTP requests.

## Threats and mitigations

| Threat | Mitigation | Where |
| --- | --- | --- |
| Script breakout via `</script>`, `<!--`, `<script`, `-->`, or `U+2028`/`U+2029` in URLs, route names, URIs, domains, defaults, wheres, bindings, or middleware | All JSON serialization escapes `<` (`\u003c`), `>` (`\u003e`), `&` (`\u0026`), `U+2028` (`\u2028`), and `U+2029` (`\u2029`) across `ToJSON`, `Script`, `MergeScript`, `JSONScript`, `File`, and `Types`. The synced `route.umd.js` asset is verified by `scripts/sync-ziggy-js.py --check` and tests to contain no `</script`, `<!--`, `-->`, `U+2028`, or `U+2029`. Fuzz targets verify rendered `<script>` tags never contain unescaped breakout sequences. | `json.go`, `output.go`, `assets.go`, `fuzz_test.go` |
| HTML attribute injection via CSP nonce | Nonces are validated strictly: control characters, whitespace, and HTML attribute/tag metacharacters (`"`, `'`, `<`, `>`, `&`, `` ` ``, `\`) are rejected with `ErrInvalidNonce`. Accepted nonces are additionally passed through `html.EscapeString` before emitting `nonce="..."`. | `output.go`, `security_test.go` |
| Route filter bypass leaking excluded routes | Setting both `Only` and `Except` returns `ErrConflictingFilters` instead of disabling filtering. Requesting an unconfigured group returns `ErrUnknownGroup` instead of returning all routes. An empty include pattern list (`Only: []string{}` or empty group) matches zero routes instead of vacuous-truth matching all routes. Explicit `Filter` calls narrow routes further and never widen past configured `Except` or `Only`. | `filter.go`, `ziggy.go`, `security_test.go` |
| Prototype pollution keys in route names or bindings | Route names, parameter names, and binding keys equal to `__proto__`, `constructor`, or `prototype` are rejected with `ErrInvalidRouteName`. | `ziggy.go`, `security_test.go` |
| Regex backtracking (ReDoS) in route name glob matching | Wildcard matching (`*`) uses an iterative linear-space two-pointer matcher without regular-expression compilation or backtracking. Fuzz targets exercise arbitrary patterns and route names. | `filter.go`, `fuzz_test.go` |
| Path traversal or symlink write during file generation | When `Realpath` is false, `GenerateFiles` normalizes relative paths inside `baseDir`, rejects `..` escapes, validates every path component against symlinks, creates directories safely inside `baseDir`, and writes atomically via temp file + sync + rename. | `files.go`, `security_test.go` |
| Cross-request state leak in `@routes` merge scripts | `BladeRouteGenerator` is per-render (protected by a mutex) rather than process-global state; `bladejsroutes.WithRenderState` binds generation state to each render context. | `blade.go`, `bladejsroutes/blade.go` |
| Control characters or invalid schemes in base URL | Base URLs are validated for valid UTF-8, absence of control characters, and valid URL structure (`http`/`https` when a scheme is provided). | `ziggy.go`, `security_test.go` |

## Assumptions

- Hiding routes from Ziggy's output is defence in depth for reducing surface exposure, not a substitute for server-side authentication and authorization middleware.
- Applications using a Content Security Policy must supply a fresh, cryptographically random per-request nonce (or use JSON mode `<script id="ziggy-routes-json" type="application/json">`).
- The upstream `ziggy-js` runtime executes in the browser and is served verbatim from the pinned MIT release; its runtime behaviour is outside the Go server's execution boundary.

## Pre-release verification

Before releasing, run the independent `review-port` audit, the independent security review, `scripts/sync-ziggy-js.py --check`, all conformance and security tests, and the Go fuzz targets over their seed corpora.
