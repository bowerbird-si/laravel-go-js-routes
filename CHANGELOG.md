# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.1.1] - 2026-12-15

### Changed

- Declared the combined `MIT AND BSD-3-Clause` licence in `kit.toml` and `README.md`, and shipped `LICENSES/BSD-3-Clause.txt` alongside `NOTICE` for the `qs-esm` v8.0.2 code bundled inside `assets/route.umd.js`.

## [0.1.0] - 2026-12-15

Requires `go.laravel.com` v0.3.0 for `laraveljsroutes` and `github.com/bowerbird-si/goblade` v0.8.2 for `bladejsroutes`. The root `jsroutes` package uses only the Go standard library.

### Added

- Framework-free `jsroutes` core package implementing `tightenco/ziggy` v2.7.0 route payload serialization, fail-closed `Only`/`Except`/group wildcard filtering, route deduplication, HTML `<script>`-safe JSON escaping, strict CSP3 nonce validation, ES module and TypeScript declaration file generation with `os.Root`-confined atomic writes, and `RouteCache`.
- Bundled upstream `ziggy-js` v2.7.0 UMD runtime (`dist/route.umd.js`, bundling `qs-esm` v8.0.2) and TypeScript definitions (`src/js/index.d.ts`), verified and synced via `scripts/sync-ziggy-js.py`.
- `laraveljsroutes` adapter for `go.laravel.com` v0.3.0 with route table extraction, config/env loading, request-aware `ToJSON` and `html/template` helpers, and the `ziggy:generate` CLI command.
- `bladejsroutes` adapter registering the `@routes` directive with `goblade`.
- Conformance test suite verified against 45 PHP parity fixtures from `tightenco/ziggy` v2.7.0 (32 covered and 4 diverged of 36 abilities) plus 5 Go fuzz targets.
