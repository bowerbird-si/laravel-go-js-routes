// Package bladejsroutes registers Ziggy's @routes Blade directive on
// github.com/bowerbird-si/goblade.
//
// Pass CoreOption or Option to goblade.New, or LaravelOption to
// github.com/bowerbird-si/goblade/laravel.Package. Attach per-request CSP
// nonces, request URLs, and per-render merge state via context helpers so
// concurrent requests stay completely isolated.
package bladejsroutes
