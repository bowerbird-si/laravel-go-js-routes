package jsroutes

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Option configures a Ziggy instance created by New.
type Option func(*options)

type options struct {
	cfg       Config
	hasCfg    bool
	url       string
	hasURL    bool
	groups    []string
	hasGroups bool
	defaults  map[string]string
	only      []string
	hasOnly   bool
	except    []string
	hasExcept bool
}

// WithConfig supplies the Config (equivalent to PHP's config/ziggy.php).
func WithConfig(cfg Config) Option {
	return func(o *options) {
		o.cfg = cfg.Clone()
		o.hasCfg = true
	}
}

// WithURL overrides the base URL (equivalent to Tighten\Ziggy\Ziggy::__construct($group, $url)).
// Relative paths such as "/foo/bar" are resolved against the configured base URL.
func WithURL(rawURL string) Option {
	return func(o *options) {
		o.url = rawURL
		o.hasURL = true
	}
}

// WithGroups selects one or more named route groups from Config.Groups
// (equivalent to Tighten\Ziggy\Ziggy::__construct($group)). Calling WithGroups()
// with zero arguments selects an explicit empty group list and matches zero
// routes rather than widening to the default route set.
func WithGroups(groups ...string) Option {
	return func(o *options) {
		o.hasGroups = true
		o.groups = append(slices.Clone(o.groups), groups...)
	}
}

// WithDefaults sets or merges default route parameter values (equivalent to
// Laravel's URL::defaults()).
func WithDefaults(defaults map[string]string) Option {
	return func(o *options) {
		if o.defaults == nil {
			o.defaults = make(map[string]string, len(defaults))
		}
		maps.Copy(o.defaults, defaults)
	}
}

// WithOnly applies an additional inclusion filter (equivalent to calling
// Ziggy::filter($patterns, true)). Combining WithOnly and WithExcept returns
// ErrConflictingFilters.
func WithOnly(patterns ...string) Option {
	return func(o *options) {
		o.hasOnly = true
		if patterns == nil {
			o.only = []string{}
		} else {
			o.only = slices.Clone(patterns)
		}
	}
}

// WithExcept applies an additional exclusion filter (equivalent to calling
// Ziggy::filter($patterns, false)). Combining WithOnly and WithExcept returns
// ErrConflictingFilters.
func WithExcept(patterns ...string) Option {
	return func(o *options) {
		o.hasExcept = true
		if patterns == nil {
			o.except = []string{}
		} else {
			o.except = slices.Clone(patterns)
		}
	}
}

// Ziggy holds a validated, immutable route export configuration and compiled
// named route list, matching Tighten\Ziggy\Ziggy.
//
// Ziggy values are immutable after construction and safe for concurrent use by
// multiple goroutines.
type Ziggy struct {
	cfg      Config
	url      string
	port     *int
	defaults map[string]string
	groups   []string
	routes   []NamedRoute
}

// New constructs a Ziggy exporter for routes with opts. It validates Config,
// base URL, route names, parameter names, and filter rules eagerly, failing
// closed on conflicting filters or unknown groups.
func New(routes []Route, opts ...Option) (*Ziggy, error) {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	cfg := DefaultConfig()
	if o.hasCfg {
		cfg = o.cfg
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if o.hasOnly && o.hasExcept {
		return nil, ErrConflictingFilters
	}

	baseURL := cfg.URL
	if baseURL == "" {
		baseURL = DefaultURL
	}
	if o.hasURL && o.url != "" {
		resolved, err := ResolveURL(baseURL, o.url)
		if err != nil {
			return nil, err
		}
		baseURL = resolved
	}
	normURL, port, err := parseAndNormalizeURL(baseURL)
	if err != nil {
		return nil, err
	}

	defaults := make(map[string]string, len(cfg.Defaults)+len(o.defaults))
	maps.Copy(defaults, cfg.Defaults)
	for k, v := range o.defaults {
		if err := validateIdentifier(k); err != nil {
			return nil, fmt.Errorf("%w: default parameter %q", err, k)
		}
		if !utf8.ValidString(v) {
			return nil, fmt.Errorf("%w: default parameter %q has invalid UTF-8", ErrInvalidRouteName, k)
		}
		defaults[k] = v
	}

	compiled, err := compileRoutes(routes, cfg)
	if err != nil {
		return nil, err
	}

	// Apply config/group filters first so configured exclusions are enforced
	// immediately and cannot be bypassed.
	filtered, err := applyConfigFilters(compiled, cfg, o.hasGroups, o.groups)
	if err != nil {
		return nil, err
	}

	if o.hasExcept {
		filtered = filterEntries(filtered, o.except, false)
	} else if o.hasOnly {
		filtered = filterEntries(filtered, o.only, true)
	}

	return &Ziggy{
		cfg:      cfg,
		url:      normURL,
		port:     port,
		defaults: defaults,
		groups:   slices.Clone(o.groups),
		routes:   filtered,
	}, nil
}

// Filter returns a new Ziggy instance narrowed by patterns (equivalent to
// Tighten\Ziggy\Ziggy::filter($filters, $include)). It does not mutate z and
// can only narrow the already-filtered route set.
func (z *Ziggy) Filter(patterns []string, include bool) *Ziggy {
	next := &Ziggy{
		cfg:      z.cfg.Clone(),
		url:      z.url,
		defaults: maps.Clone(z.defaults),
		groups:   slices.Clone(z.groups),
		routes:   filterEntries(z.routes, patterns, include),
	}
	if z.port != nil {
		p := *z.port
		next.port = &p
	}
	return next
}

// URL returns the normalized base URL (without trailing slash).
func (z *Ziggy) URL() string {
	return z.url
}

// Port returns the explicit port from URL, or nil if no port was specified.
func (z *Ziggy) Port() *int {
	if z.port == nil {
		return nil
	}
	p := *z.port
	return &p
}

// Defaults returns a copy of the default parameter values.
func (z *Ziggy) Defaults() map[string]string {
	if len(z.defaults) == 0 {
		return map[string]string{}
	}
	return maps.Clone(z.defaults)
}

// Routes returns a deep copy of the filtered, ordered NamedRoute list.
func (z *Ziggy) Routes() []NamedRoute {
	out := make([]NamedRoute, len(z.routes))
	for i, nr := range z.routes {
		out[i] = NamedRoute{
			Name:  nr.Name,
			Route: nr.Route.clone(),
		}
	}
	return out
}

// Payload returns an immutable snapshot matching Tighten\Ziggy\Ziggy::toArray().
func (z *Ziggy) Payload() Payload {
	return Payload{
		URL:      z.url,
		Port:     z.Port(),
		Defaults: z.Defaults(),
		Routes:   z.Routes(),
	}
}

// MarshalJSON implements json.Marshaler (matching Tighten\Ziggy\Ziggy::jsonSerialize()).
func (z *Ziggy) MarshalJSON() ([]byte, error) {
	return z.Payload().MarshalJSON()
}

// ToJSON returns the compact HTML-safe JSON representation matching
// Tighten\Ziggy\Ziggy::toJson().
func (z *Ziggy) ToJSON() (string, error) {
	b, err := z.MarshalJSON()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ResolveURL resolves raw against baseURL. Absolute http/https URLs replace
// baseURL; relative paths (such as "/foo/bar") are appended to baseURL's
// origin/path, matching Laravel's url($path) helper used by ziggy:generate --url.
func ResolveURL(baseURL, raw string) (string, error) {
	if err := validateURLChars(raw); err != nil {
		return "", err
	}
	if strings.HasPrefix(raw, "//") {
		return "", fmt.Errorf("%w: protocol-relative URL is not allowed", ErrInvalidURL)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if parsed.Scheme != "" {
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", fmt.Errorf("%w: unsupported scheme %q", ErrInvalidURL, parsed.Scheme)
		}
		if parsed.Host == "" {
			return "", fmt.Errorf("%w: missing host", ErrInvalidURL)
		}
		return strings.TrimRight(raw, "/"), nil
	}

	if baseURL == "" {
		baseURL = DefaultURL
	}
	normBase, _, err := parseAndNormalizeURL(baseURL)
	if err != nil {
		return "", err
	}
	trimmedPath := strings.Trim(raw, "/")
	if trimmedPath == "" {
		return normBase, nil
	}
	return normBase + "/" + trimmedPath, nil
}

func validateURLChars(raw string) error {
	if !utf8.ValidString(raw) {
		return fmt.Errorf("%w: invalid UTF-8", ErrInvalidURL)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
			return fmt.Errorf("%w: contains control or line-separator character", ErrInvalidURL)
		}
	}
	return nil
}

func parseAndNormalizeURL(raw string) (string, *int, error) {
	if err := validateURLChars(raw); err != nil {
		return "", nil, err
	}
	if strings.HasPrefix(raw, "//") {
		return "", nil, fmt.Errorf("%w: protocol-relative URL is not allowed", ErrInvalidURL)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", nil, fmt.Errorf("%w: unsupported scheme %q", ErrInvalidURL, parsed.Scheme)
	}
	if parsed.Scheme != "" && parsed.Host == "" {
		return "", nil, fmt.Errorf("%w: missing host", ErrInvalidURL)
	}

	var portPtr *int
	if portStr := parsed.Port(); portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			return "", nil, fmt.Errorf("%w: invalid port %q", ErrInvalidURL, portStr)
		}
		portPtr = &p
	}

	return strings.TrimRight(raw, "/"), portPtr, nil
}
