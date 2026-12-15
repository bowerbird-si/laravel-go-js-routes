package jsroutes

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Route describes a single application route to export to JavaScript.
// Unnamed routes (Name == "") and Laravel generated route names
// ("generated::*") are omitted automatically, matching Tighten\Ziggy\Ziggy.
type Route struct {
	// Name is the route's registered name (for example "posts.show").
	Name string

	// URI is the route path pattern (for example "posts/{post}" or
	// "/posts/{post}/comments/{comment:uuid}"). Leading slashes are normalized
	// to match Laravel's Route::uri(), keeping "/" for the root route. Inline
	// binding suffixes ("{comment:uuid}") are normalized into Bindings.
	URI string

	// Methods lists the HTTP methods handled by the route (for example
	// []string{"GET", "HEAD"}).
	Methods []string

	// Wheres maps route parameter names to their regex constraints.
	Wheres map[string]string

	// Domain is the optional host pattern (for example "{account}.example.com").
	Domain string

	// Parameters lists the route's parameter names in order (domain parameters
	// first, then URI parameters). When empty, parameters are extracted
	// automatically from Domain and URI.
	Parameters []string

	// Bindings maps parameter names to their model route key names (for example
	// map[string]string{"comment": "uuid"}).
	Bindings map[string]string

	// Middleware lists the route's middleware names in execution order.
	// Middleware is only emitted when Config.MiddlewareAll or
	// Config.MiddlewareFilter is configured.
	Middleware []string

	// IsFallback marks a fallback route. Fallback routes are placed after all
	// non-fallback routes in the exported route list, preserving relative order.
	IsFallback bool
}

// Clone returns a deep copy of r with independent copies of all nested slices
// and maps.
func (r Route) Clone() Route {
	return Route{
		Name:       r.Name,
		URI:        r.URI,
		Methods:    slices.Clone(r.Methods),
		Wheres:     maps.Clone(r.Wheres),
		Domain:     r.Domain,
		Parameters: slices.Clone(r.Parameters),
		Bindings:   maps.Clone(r.Bindings),
		Middleware: slices.Clone(r.Middleware),
		IsFallback: r.IsFallback,
	}
}

// CloneRoutes returns a deep copy of routes, cloning every Route's nested
// slices and maps.
func CloneRoutes(routes []Route) []Route {
	if routes == nil {
		return nil
	}
	out := make([]Route, len(routes))
	for i, r := range routes {
		out[i] = r.Clone()
	}
	return out
}

// RouteEntry is the normalized, JSON-ready route definition exported under
// Payload.Routes.
type RouteEntry struct {
	// URI is the normalized route URI pattern without a leading slash (except
	// "/" for the root route) and with inline ":field" binding suffixes removed.
	URI string
	// Methods lists the HTTP methods handled by the route.
	Methods []string
	// Wheres maps parameter names to their regex constraints; omitted in JSON when empty.
	Wheres map[string]string
	// Domain is the route's host pattern; omitted in JSON when empty.
	Domain string
	// Parameters lists domain then path parameter names in order; omitted in JSON when empty.
	Parameters []string
	// Bindings maps parameter names to model binding keys; omitted in JSON when empty.
	Bindings map[string]string
	// Middleware lists exported middleware names; omitted in JSON when disabled or empty.
	Middleware []string
}

// NamedRoute pairs a route name with its normalized RouteEntry, preserving
// deterministic registration order.
type NamedRoute struct {
	// Name is the registered route name.
	Name string
	// Route holds the normalized route metadata.
	Route RouteEntry
}

// Payload is the complete Ziggy configuration payload matching
// Tighten\Ziggy\Ziggy::toArray() and jsonSerialize().
type Payload struct {
	// URL is the normalized application base URL with trailing slashes removed.
	URL string
	// Port is the explicit port parsed from URL, or nil when omitted.
	Port *int
	// Defaults holds default route parameter values serialized as a JSON object.
	Defaults map[string]string
	// Routes holds the filtered named routes in deterministic registration order,
	// with fallback routes ordered last.
	Routes []NamedRoute
}

// Clone returns a deep copy of p.
func (p Payload) Clone() Payload {
	out := Payload{
		URL: p.URL,
	}
	if p.Port != nil {
		port := *p.Port
		out.Port = &port
	}
	if p.Defaults != nil {
		out.Defaults = maps.Clone(p.Defaults)
	}
	if p.Routes != nil {
		out.Routes = make([]NamedRoute, len(p.Routes))
		for i, nr := range p.Routes {
			out.Routes[i] = NamedRoute{
				Name:  nr.Name,
				Route: nr.Route.clone(),
			}
		}
	}
	return out
}

// RouteByName looks up a route in p.Routes by name.
func (p Payload) RouteByName(name string) (RouteEntry, bool) {
	for _, nr := range p.Routes {
		if nr.Name == name {
			return nr.Route.clone(), true
		}
	}
	return RouteEntry{}, false
}

func (e RouteEntry) clone() RouteEntry {
	return RouteEntry{
		URI:        e.URI,
		Methods:    slices.Clone(e.Methods),
		Wheres:     maps.Clone(e.Wheres),
		Domain:     e.Domain,
		Parameters: slices.Clone(e.Parameters),
		Bindings:   maps.Clone(e.Bindings),
		Middleware: slices.Clone(e.Middleware),
	}
}

func validateIdentifier(name string) error {
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: invalid UTF-8", ErrInvalidRouteName)
	}
	switch name {
	case "__proto__", "constructor", "prototype":
		return fmt.Errorf("%w: reserved prototype key %q", ErrInvalidRouteName, name)
	}
	return nil
}

// compileRoutes normalizes routes, filters out unnamed and "generated::*"
// routes, deduplicates by name (last definition wins, matching PHP
// RouteCollection::getRoutesByName()), and orders fallback routes last.
func compileRoutes(routes []Route, cfg Config) ([]NamedRoute, error) {
	regularOrder := make([]string, 0, len(routes))
	regularByName := make(map[string]RouteEntry, len(routes))
	fallbackOrder := make([]string, 0)
	fallbackByName := make(map[string]RouteEntry)

	for _, r := range routes {
		if r.Name == "" || strings.HasPrefix(r.Name, "generated::") {
			continue
		}
		if err := validateIdentifier(r.Name); err != nil {
			return nil, fmt.Errorf("%w: route name %q", err, r.Name)
		}

		entry, err := normalizeRoute(r, cfg)
		if err != nil {
			return nil, err
		}

		if r.IsFallback {
			if _, wasRegular := regularByName[r.Name]; wasRegular {
				delete(regularByName, r.Name)
				regularOrder = slices.DeleteFunc(regularOrder, func(n string) bool { return n == r.Name })
			}
			if _, exists := fallbackByName[r.Name]; !exists {
				fallbackOrder = append(fallbackOrder, r.Name)
			}
			fallbackByName[r.Name] = entry
		} else {
			if _, wasFallback := fallbackByName[r.Name]; wasFallback {
				delete(fallbackByName, r.Name)
				fallbackOrder = slices.DeleteFunc(fallbackOrder, func(n string) bool { return n == r.Name })
			}
			if _, exists := regularByName[r.Name]; !exists {
				regularOrder = append(regularOrder, r.Name)
			}
			regularByName[r.Name] = entry
		}
	}

	out := make([]NamedRoute, 0, len(regularByName)+len(fallbackByName))
	for _, name := range regularOrder {
		if entry, ok := regularByName[name]; ok {
			out = append(out, NamedRoute{Name: name, Route: entry})
		}
	}
	for _, name := range fallbackOrder {
		if entry, ok := fallbackByName[name]; ok {
			out = append(out, NamedRoute{Name: name, Route: entry})
		}
	}
	return out, nil
}

func normalizeRoute(r Route, cfg Config) (RouteEntry, error) {
	if !utf8.ValidString(r.URI) || !utf8.ValidString(r.Domain) {
		return RouteEntry{}, fmt.Errorf("%w: route %q has invalid UTF-8 in URI or domain", ErrInvalidRouteName, r.Name)
	}

	domain, domainParams, domainBindings, err := parseTemplate(r.Domain)
	if err != nil {
		return RouteEntry{}, fmt.Errorf("%w: invalid domain template on route %q", err, r.Name)
	}
	rawURI := strings.Trim(r.URI, "/")
	if rawURI == "" {
		rawURI = "/"
	}
	uri, uriParams, uriBindings, err := parseTemplate(rawURI)
	if err != nil {
		return RouteEntry{}, fmt.Errorf("%w: invalid URI template on route %q", err, r.Name)
	}

	// Always validate template-extracted parameters (domain and URI) even when
	// r.Parameters is supplied explicitly, since ziggy-js independently parses
	// parameter segments from the template.
	for _, p := range domainParams {
		if err := validateIdentifier(p); err != nil {
			return RouteEntry{}, fmt.Errorf("%w: domain parameter %q on route %q", err, p, r.Name)
		}
	}
	for _, p := range uriParams {
		if err := validateIdentifier(p); err != nil {
			return RouteEntry{}, fmt.Errorf("%w: URI parameter %q on route %q", err, p, r.Name)
		}
	}

	params := slices.Clone(r.Parameters)
	if len(params) == 0 {
		params = append(domainParams, uriParams...)
	} else {
		for _, p := range params {
			if err := validateIdentifier(p); err != nil {
				return RouteEntry{}, fmt.Errorf("%w: parameter %q on route %q", err, p, r.Name)
			}
		}
	}

	var bindings map[string]string
	if len(domainBindings) > 0 || len(uriBindings) > 0 || len(r.Bindings) > 0 {
		bindings = make(map[string]string, len(domainBindings)+len(uriBindings)+len(r.Bindings))
		maps.Copy(bindings, domainBindings)
		maps.Copy(bindings, uriBindings)
		maps.Copy(bindings, r.Bindings)
		for k, v := range bindings {
			if err := validateIdentifier(k); err != nil {
				return RouteEntry{}, fmt.Errorf("%w: binding key %q on route %q", err, k, r.Name)
			}
			if !utf8.ValidString(v) {
				return RouteEntry{}, fmt.Errorf("%w: binding value on route %q is invalid UTF-8", ErrInvalidRouteName, r.Name)
			}
		}
	}

	var wheres map[string]string
	if len(r.Wheres) > 0 {
		wheres = maps.Clone(r.Wheres)
		for k, v := range wheres {
			if err := validateIdentifier(k); err != nil {
				return RouteEntry{}, fmt.Errorf("%w: where key %q on route %q", err, k, r.Name)
			}
			if !utf8.ValidString(v) {
				return RouteEntry{}, fmt.Errorf("%w: where pattern on route %q is invalid UTF-8", ErrInvalidRouteName, r.Name)
			}
		}
	}

	methods := slices.Clone(r.Methods)
	if len(methods) == 0 {
		methods = []string{"GET", "HEAD"}
	}

	var middleware []string
	if cfg.MiddlewareAll {
		middleware = slices.Clone(r.Middleware)
	} else if len(cfg.MiddlewareFilter) > 0 && len(r.Middleware) > 0 {
		allowed := make(map[string]struct{}, len(cfg.MiddlewareFilter))
		for _, m := range cfg.MiddlewareFilter {
			allowed[m] = struct{}{}
		}
		for _, m := range r.Middleware {
			if _, ok := allowed[m]; ok {
				middleware = append(middleware, m)
			}
		}
	}

	return RouteEntry{
		URI:        uri,
		Methods:    methods,
		Wheres:     wheres,
		Domain:     domain,
		Parameters: params,
		Bindings:   bindings,
		Middleware: middleware,
	}, nil
}

// parseTemplate strips inline binding suffixes ("{comment:uuid}" -> "{comment}")
// and extracts parameter names (stripping trailing '?') and inline bindings.
// Malformed, unclosed, stray, empty, or nested brace placeholders are rejected
// with ErrInvalidRouteName so templates cannot be interpreted differently by
// ziggy-js in the browser.
func parseTemplate(tmpl string) (normalized string, params []string, bindings map[string]string, err error) {
	if !strings.ContainsAny(tmpl, "{}") {
		return tmpl, nil, nil, nil
	}

	var b strings.Builder
	b.Grow(len(tmpl))

	i := 0
	for i < len(tmpl) {
		switch tmpl[i] {
		case '}':
			return "", nil, nil, fmt.Errorf("%w: unmatched '}' in %q", ErrInvalidRouteName, tmpl)
		case '{':
			closeIdx := strings.IndexByte(tmpl[i+1:], '}')
			if closeIdx == -1 {
				return "", nil, nil, fmt.Errorf("%w: unclosed '{' in %q", ErrInvalidRouteName, tmpl)
			}
			inner := tmpl[i+1 : i+1+closeIdx]
			if strings.ContainsRune(inner, '{') {
				return "", nil, nil, fmt.Errorf("%w: nested '{' in placeholder %q", ErrInvalidRouteName, tmpl)
			}
			optional := strings.HasSuffix(inner, "?")
			core := strings.TrimSuffix(inner, "?")
			name, field, hasField := strings.Cut(core, ":")
			if name == "" {
				return "", nil, nil, fmt.Errorf("%w: empty placeholder in %q", ErrInvalidRouteName, tmpl)
			}

			params = append(params, name)
			if hasField && field != "" {
				if bindings == nil {
					bindings = make(map[string]string)
				}
				bindings[name] = field
			}
			b.WriteByte('{')
			b.WriteString(name)
			if optional {
				b.WriteByte('?')
			}
			b.WriteByte('}')
			i = i + 1 + closeIdx + 1
		default:
			b.WriteByte(tmpl[i])
			i++
		}
	}

	return b.String(), params, bindings, nil
}
