package jsroutes

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// DefaultURL is the default application base URL when none is configured,
// matching Laravel's default APP_URL.
const DefaultURL = "http://localhost"

// DefaultOutputPath is the default output file path for GenerateFiles and
// PHP's ziggy:generate command.
const DefaultOutputPath = "resources/js/ziggy.js"

// Config mirrors PHP's config/ziggy.php settings for route filtering,
// middleware inclusion, script generation, and file output.
type Config struct {
	// URL is the default application base URL (for example "https://example.com").
	// When empty, DefaultURL ("http://localhost") is used.
	URL string

	// Defaults provides default parameter values included in the Ziggy payload
	// (equivalent to Laravel's URL::defaults()).
	Defaults map[string]string

	// Only restricts exported routes to names matching at least one pattern
	// (PHP's config('ziggy.only')). A nil slice means unset; a non-nil empty
	// slice matches no routes. Setting both Only and Except returns
	// ErrConflictingFilters.
	Only []string

	// Except excludes routes whose names match any pattern (PHP's
	// config('ziggy.except')). A nil slice means unset. Setting both Only and
	// Except returns ErrConflictingFilters.
	Except []string

	// Groups maps named route groups to pattern lists (PHP's
	// config('ziggy.groups')). Patterns in a group support '*' wildcards and
	// '!' negation prefixes.
	Groups map[string][]string

	// MiddlewareAll includes every middleware name attached to each route when
	// true (PHP's config('ziggy.middleware') = true).
	MiddlewareAll bool

	// MiddlewareFilter includes only middleware names present in this list
	// (PHP's config('ziggy.middleware') = [...]). Ignored if MiddlewareAll is
	// true.
	MiddlewareFilter []string

	// SkipRouteFunction omits the bundled ziggy-js route() helper from Script
	// output (PHP's config('ziggy.skip-route-function')).
	SkipRouteFunction bool

	// OutputPath sets the default JavaScript output path for GenerateFiles
	// (PHP's config('ziggy.output.path'), default "resources/js/ziggy.js").
	OutputPath string

	// TypesPath sets the default TypeScript declaration output path for
	// GenerateFiles (PHP's config('ziggy.output.types-path')). When empty, the
	// path is derived from the JavaScript output path with a ".d.ts" extension.
	TypesPath string

	// CustomFile overrides the default ziggy.js file formatter
	// (PHP's config('ziggy.output.file')).
	CustomFile func(Payload) (string, error)

	// CustomTypes overrides the default ziggy.d.ts formatter
	// (PHP's config('ziggy.output.types')).
	CustomTypes func(Payload) (string, error)

	// CustomScript overrides the default <script> formatter
	// (PHP's config('ziggy.output.script')). It receives the payload, route
	// helper source, and formatted nonce attribute (either "" or ` nonce="..."`).
	CustomScript func(payload Payload, routeFunction string, nonceAttr string) (string, error)

	// CustomMergeScript overrides the default subsequent-@routes merge script
	// formatter (PHP's config('ziggy.output.merge_script')).
	CustomMergeScript func(payload Payload, nonceAttr string) (string, error)

	// CustomJSON overrides the default JSON script tag formatter
	// (PHP's config('ziggy.output.json')).
	CustomJSON func(Payload) (string, error)
}

// DefaultConfig returns a Config with Ziggy's default settings.
func DefaultConfig() Config {
	return Config{
		URL:        DefaultURL,
		OutputPath: DefaultOutputPath,
	}
}

// Clone returns a deep copy of c's slices and maps so mutations to the caller's
// slices or maps cannot affect a constructed Ziggy instance.
func (c Config) Clone() Config {
	out := c
	if c.Defaults != nil {
		out.Defaults = maps.Clone(c.Defaults)
	}
	if c.Only != nil {
		out.Only = slices.Clone(c.Only)
	}
	if c.Except != nil {
		out.Except = slices.Clone(c.Except)
	}
	if c.Groups != nil {
		out.Groups = make(map[string][]string, len(c.Groups))
		for k, v := range c.Groups {
			if v == nil {
				out.Groups[k] = []string{}
			} else {
				out.Groups[k] = slices.Clone(v)
			}
		}
	}
	if c.MiddlewareFilter != nil {
		out.MiddlewareFilter = slices.Clone(c.MiddlewareFilter)
	}
	return out
}

// Validate checks c for conflicting filters and invalid settings.
func (c Config) Validate() error {
	if c.Only != nil && c.Except != nil {
		return ErrConflictingFilters
	}
	if c.URL != "" {
		if _, _, err := parseAndNormalizeURL(c.URL); err != nil {
			return err
		}
	}
	for k := range c.Defaults {
		if err := validateIdentifier(k); err != nil {
			return fmt.Errorf("%w: default parameter %q", err, k)
		}
	}
	if strings.ContainsRune(c.OutputPath, 0) {
		return fmt.Errorf("%w: output path contains NUL byte", ErrInvalidPath)
	}
	if strings.ContainsRune(c.TypesPath, 0) {
		return fmt.Errorf("%w: types path contains NUL byte", ErrInvalidPath)
	}
	return nil
}
