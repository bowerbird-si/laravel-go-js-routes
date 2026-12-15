package jsroutes

import (
	"sync"
)

// GenerateOptions configures a single call to BladeRouteGenerator.Generate
// (matching Tighten\Ziggy\BladeRouteGenerator::generate($group, $nonce, $json)).
type GenerateOptions struct {
	// Groups restricts the rendered script to one or more named groups from
	// Config.Groups.
	Groups []string

	// HasGroups marks an explicit group selector even when Groups is empty, so
	// an explicit empty group list matches zero routes instead of widening.
	HasGroups bool

	// Nonce sets the CSP nonce attribute on <script> tags. Ignored when JSON is
	// true, matching PHP's BladeRouteGenerator.
	Nonce string

	// JSON emits a <script id="ziggy-routes-json" type="application/json"> tag
	// instead of an executable JavaScript block.
	JSON bool

	// URL optionally overrides the base URL for this render (for example the
	// current HTTP request's origin).
	URL string

	// Defaults optionally overrides or merges default route parameters for this
	// render.
	Defaults map[string]string
}

// BladeRouteGenerator renders @routes HTML output across one page render,
// matching Tighten\Ziggy\BladeRouteGenerator without process-global state.
//
// The first non-JSON Generate call emits the full Script tag (const Ziggy=...
// plus the ziggy-js route() helper); subsequent non-JSON calls on the same
// instance emit MergeScript tags (Object.assign(Ziggy.routes,...)). JSON calls
// emit JSONScript and do not mark the full script as generated.
//
// Create one BladeRouteGenerator per request/render (or call Reset between
// renders) so state never leaks across HTTP requests. Methods are safe for
// concurrent use.
type BladeRouteGenerator struct {
	mu        sync.Mutex
	routes    []Route
	cfg       Config
	generated bool
}

// NewBladeRouteGenerator creates a per-render BladeRouteGenerator for routes
// and cfg, deep-copying routes and cfg.
func NewBladeRouteGenerator(routes []Route, cfg Config) *BladeRouteGenerator {
	return &BladeRouteGenerator{
		routes: CloneRoutes(routes),
		cfg:    cfg.Clone(),
	}
}

// Generate renders the HTML <script> tag for opts.
func (g *BladeRouteGenerator) Generate(opts GenerateOptions) (string, error) {
	zOpts := []Option{WithConfig(g.cfg)}
	if opts.HasGroups || len(opts.Groups) > 0 {
		zOpts = append(zOpts, WithGroups(opts.Groups...))
	}
	if opts.URL != "" {
		zOpts = append(zOpts, WithURL(opts.URL))
	}
	if len(opts.Defaults) > 0 {
		zOpts = append(zOpts, WithDefaults(opts.Defaults))
	}

	z, err := New(g.routes, zOpts...)
	if err != nil {
		return "", err
	}

	if opts.JSON {
		return z.JSONScript()
	}

	g.mu.Lock()
	alreadyGenerated := g.generated
	if !alreadyGenerated {
		// Validate and render before flipping generated so a failed call
		// (for example ErrInvalidNonce) does not corrupt subsequent calls.
		html, err := z.Script(opts.Nonce)
		if err != nil {
			g.mu.Unlock()
			return "", err
		}
		g.generated = true
		g.mu.Unlock()
		return html, nil
	}
	g.mu.Unlock()

	return z.MergeScript(opts.Nonce)
}

// Generated reports whether a full script block has already been rendered by g.
func (g *BladeRouteGenerator) Generated() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.generated
}

// Reset clears the generated state so the next non-JSON Generate call emits a
// full Script block again.
func (g *BladeRouteGenerator) Reset() {
	g.mu.Lock()
	g.generated = false
	g.mu.Unlock()
}

// WithRoutes returns a copy of g using a fresh deep-copied route snapshot with
// generated state reset.
func (g *BladeRouteGenerator) WithRoutes(routes []Route) *BladeRouteGenerator {
	return NewBladeRouteGenerator(routes, g.cfg)
}
