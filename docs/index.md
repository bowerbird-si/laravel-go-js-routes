# laravel-go-js-routes

Go port of [`tightenco/ziggy`](https://github.com/tighten/ziggy): export named Laravel routes and the `route()` helper to JavaScript in Laravel for Go.

It ships a stdlib-only core exporter (`jsroutes`), a Laravel for Go adapter (`laraveljsroutes`) that reads the live router and registers `ziggy:generate`, a [goblade](https://oss.bowerbird.si/goblade/) `@routes` directive (`bladejsroutes`), and the unmodified MIT `ziggy-js` v2.7.0 runtime.

| If you want to… | Read |
| --- | --- |
| Install the module and export your first routes | [Getting started](getting-started.md) |
| Filter exported routes with `Only`, `Except`, and `Groups` | [Filtering and groups](filtering-and-groups.md) |
| Use the `@routes` directive, JSON mode, and `ziggy:generate` | [Blade directive and CLI](blade-and-cli.md) |
| Follow complete recipes for APIs, Blade layouts, SPAs, and TypeScript | [Cookbook](cookbook.md) |
| Map PHP `tightenco/ziggy` config keys and calls to Go | [Migrating from PHP](migrating-from-php.md) |
| Resolve filter, nonce, URL, and path errors | [Troubleshooting](troubleshooting.md) |
| Review `<script>` escaping, CSP nonces, and path confinement | [Security](security.md) |

See the [README](../README.md#differences-from-php) for the summary of every deliberate difference from the PHP package.

Community package, not affiliated with Laravel.
