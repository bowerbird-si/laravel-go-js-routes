# Filtering and groups

Control which named routes appear in JavaScript output using `Only`, `Except`, named `Groups`, wildcard patterns, and negation prefixes.

## Route naming rules

Only named routes are exported. Unnamed routes (`Name == ""`) and routes prefixed with `generated::` are omitted automatically. Fallback routes are placed after all non-fallback routes while preserving relative registration order.

## Wildcard matching

Pattern matching follows Laravel's `Str::is` wildcard rules via `jsroutes.MatchPattern`: `*` matches zero or more characters (including `.` and `/`), and every other character matches literally. Matching uses a linear-memory scan with no regular-expression backtracking.

## `Only` and `Except`

Set either `Config.Only` or `Config.Except`, not both:

- `Only: []string{"home", "posts.*"}` exports only routes matching at least one pattern.
- `Only: []string{}` (non-nil empty slice) exports zero routes.
- `Except: []string{"admin.*", "_debugbar.*"}` exports all named routes except those matching any pattern.
- Setting both `Only` and `Except` returns `jsroutes.ErrConflictingFilters` so excluded routes are never exposed by mistake.

```go
cfg := jsroutes.Config{
	URL:    "https://example.com",
	Except: []string{"admin.*", "internal.*"},
}
```

## Named groups

Define reusable route slices in `Config.Groups` and select one or more groups with `jsroutes.WithGroups(...)`, `@routes('admin')`, or `ziggy:generate --group=admin`:

```go
cfg := jsroutes.Config{
	URL:    "https://example.com",
	Except: []string{"admin.*"},
	Groups: map[string][]string{
		"guest": {"home", "posts.*", "!posts.store"},
		"admin": {"admin.*"},
	},
}
```

Group behaviour:

- Selecting one or more configured groups takes precedence over `Config.Only` and `Config.Except`, allowing a default exclusion (`Except: []string{"admin.*"}`) paired with an explicit admin-only group (`@routes('admin')`).
- Passing multiple groups merges their patterns (`jsroutes.WithGroups("home", "posts")`).
- Requesting a group name that does not exist in `Config.Groups` returns `jsroutes.ErrUnknownGroup`.
- A configured group with an empty pattern list matches zero routes.

## Negated patterns (`!`)

Patterns inside `Groups` or `Ziggy.Filter(patterns, true)` support leading `!` negations:

- **All negated** (`[]string{"!home", "!posts.*"}`): excludes matching routes and keeps all others.
- **Mixed positive and negated** (`[]string{"posts.*", "!posts.index"}`): includes routes matching a positive pattern unless excluded by a `!` pattern.

## Environment variables

When `laraveljsroutes.New()` loads configuration without an explicit `WithConfig`, `laraveljsroutes.LoadConfig` reads:

| Environment variable | Meaning | Default |
| --- | --- | --- |
| `APP_URL` | Base URL (via `config.Config.App.URL`) | `http://localhost` |
| `ZIGGY_ONLY` | Comma-separated inclusion patterns | unset |
| `ZIGGY_EXCEPT` | Comma-separated exclusion patterns | unset |
| `ZIGGY_MIDDLEWARE` | `true`, `false`, or comma-separated middleware allowlist | `false` |
| `ZIGGY_SKIP_ROUTE_FUNCTION` | `true` to omit `route()` from `<script>` | `false` |
| `ZIGGY_OUTPUT_PATH` | Default JS file path for `ziggy:generate` | `resources/js/ziggy.js` |
| `ZIGGY_TYPES_PATH` | Optional `.d.ts` output path | derived from JS path |

Note that `go.laravel.com/config.Env` treats blank environment values (such as `ZIGGY_ONLY=`) as unset. To export zero routes via environment variables, set `ZIGGY_EXCEPT=*` or `ZIGGY_ONLY=,`, configure `jsroutes.Config{Only: []string{}}` in Go, or use `laraveljsroutes.LoadConfigMap` when loading from an explicit map.
