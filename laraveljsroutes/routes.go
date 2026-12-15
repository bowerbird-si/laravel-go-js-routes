package laraveljsroutes

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

// ErrNilRouter is returned when a nil RouteSource or *routing.Router
// (including a typed nil pointer) is supplied.
var ErrNilRouter = errors.New("laraveljsroutes: router is nil")

// RouteSource provides registered Laravel for Go routes for introspection.
// Both *laravel.App and *routing.Router implement RouteSource.
type RouteSource interface {
	Routes() []web.Route
}

var anyMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// ConvertRoutes converts Laravel for Go web.Route metadata into core
// jsroutes.Route values.
//
// Unnamed routes and "generated::*" routes are skipped. Catch-all parameters
// written in Go syntax ("{path...}" or "{fallback...}") are translated to
// Ziggy syntax ("{path}" with wheres["path"] = ".*"), and explicit model
// binding fields ("{comment:uuid}") are preserved in Bindings.
func ConvertRoutes(routes []web.Route) []jsroutes.Route {
	out := make([]jsroutes.Route, 0, len(routes))
	for _, r := range routes {
		if r.Name == "" || strings.HasPrefix(r.Name, "generated::") {
			continue
		}

		methods := slices.Clone(r.Methods)
		if len(methods) == 0 {
			methods = slices.Clone(anyMethods)
		}

		uri, wheres, isFallback := normalizeGoURI(r.URI)
		bindings := maps.Clone(r.Fields)

		out = append(out, jsroutes.Route{
			Name:       r.Name,
			URI:        uri,
			Methods:    methods,
			Wheres:     wheres,
			Domain:     r.Domain,
			Bindings:   bindings,
			Middleware: slices.Clone(r.Middleware),
			IsFallback: isFallback,
		})
	}
	return out
}

// FromSource reads routes from source (such as *laravel.App or *routing.Router)
// and builds a validated *jsroutes.Ziggy instance.
func FromSource(source RouteSource, opts ...jsroutes.Option) (*jsroutes.Ziggy, error) {
	if isNilRouteSource(source) {
		return nil, ErrNilRouter
	}
	return jsroutes.New(ConvertRoutes(source.Routes()), opts...)
}

func isNilRouteSource(source RouteSource) bool {
	if source == nil {
		return true
	}
	v := reflect.ValueOf(source)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return v.IsNil()
	default:
		return false
	}
}

// normalizeGoURI converts Laravel for Go's catch-all parameter syntax
// ("{path...}") into Ziggy's "{path}" plus wheres["path"] = ".*".
func normalizeGoURI(rawURI string) (uri string, wheres map[string]string, isFallback bool) {
	trimmed := strings.Trim(rawURI, "/")
	if trimmed == "" {
		return "/", nil, false
	}

	segments := strings.Split(trimmed, "/")
	for i, seg := range segments {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "...}") && len(seg) > 5 {
			name := seg[1 : len(seg)-4]
			if base, _, hasColon := strings.Cut(name, ":"); hasColon {
				name = base
			}
			segments[i] = "{" + name + "}"
			if wheres == nil {
				wheres = make(map[string]string)
			}
			wheres[name] = ".*"
			if name == "fallback" && i == len(segments)-1 {
				isFallback = true
			}
		}
	}
	return strings.Join(segments, "/"), wheres, isFallback
}
