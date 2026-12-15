package bladejsroutes

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync"

	"github.com/bowerbird-si/goblade"
	blade "github.com/bowerbird-si/goblade/laravel"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
	"github.com/bowerbird-si/laravel-go-js-routes/laraveljsroutes"
)

// ErrInvalidDirectiveArg is returned when @routes receives unsupported
// positional or named arguments.
var ErrInvalidDirectiveArg = errors.New("bladejsroutes: invalid @routes directive argument")

type (
	nonceKey       struct{}
	requestURLKey  struct{}
	defaultsKey    struct{}
	renderStateKey struct{}
)

type renderState struct {
	mu        sync.Mutex
	generated bool
}

// WithNonce attaches a per-request CSP nonce to ctx for @routes.
// Explicit nonce arguments passed to @routes(nonce: '...') take precedence.
func WithNonce(ctx context.Context, nonce string) context.Context {
	return context.WithValue(ctx, nonceKey{}, nonce)
}

// WithRequestURL attaches the current HTTP request's base URL (for example from
// laraveljsroutes.RequestURL(req)) to ctx for @routes.
func WithRequestURL(ctx context.Context, rawURL string) context.Context {
	return context.WithValue(ctx, requestURLKey{}, rawURL)
}

// WithDefaults attaches default route parameters to ctx for @routes.
func WithDefaults(ctx context.Context, defaults map[string]string) context.Context {
	return context.WithValue(ctx, defaultsKey{}, maps.Clone(defaults))
}

// WithRenderState attaches a per-render state tracker to ctx so a second
// non-JSON @routes call in the same template render emits MergeScript
// (Object.assign(Ziggy.routes, ...)) instead of duplicating the full route()
// helper. Create a fresh context per HTTP request so state never leaks across
// requests.
func WithRenderState(ctx context.Context) context.Context {
	return context.WithValue(ctx, renderStateKey{}, &renderState{})
}

// CoreOption registers the @routes Blade directive using a deep-copied static
// slice of jsroutes.Route values and cfg.
func CoreOption(routes []jsroutes.Route, cfg jsroutes.Config) goblade.Option {
	copiedRoutes := jsroutes.CloneRoutes(routes)
	copiedCfg := cfg.Clone()
	return directiveOption(func() ([]jsroutes.Route, error) {
		return jsroutes.CloneRoutes(copiedRoutes), nil
	}, copiedCfg)
}

// Option registers the @routes Blade directive reading live routes from source
// (such as *laravel.App or *routing.Router).
func Option(source laraveljsroutes.RouteSource, cfg jsroutes.Config) goblade.Option {
	copiedCfg := cfg.Clone()
	return directiveOption(func() ([]jsroutes.Route, error) {
		if source == nil {
			return nil, laraveljsroutes.ErrNilRouter
		}
		v := reflect.ValueOf(source)
		if v.Kind() == reflect.Pointer && v.IsNil() {
			return nil, laraveljsroutes.ErrNilRouter
		}
		return laraveljsroutes.ConvertRoutes(source.Routes()), nil
	}, copiedCfg)
}

// LaravelOption attaches the @routes directive to a goblade/laravel.Package
// registration.
func LaravelOption(source laraveljsroutes.RouteSource, cfg jsroutes.Config) blade.Option {
	return blade.WithExtensions(Option(source, cfg))
}

func directiveOption(routesFn func() ([]jsroutes.Route, error), cfg jsroutes.Config) goblade.Option {
	return goblade.WithDirectiveFunc("routes", func(ctx *goblade.DirectiveContext) (goblade.HTML, error) {
		opts, err := parseDirectiveArgs(ctx)
		if err != nil {
			return goblade.HTML{}, err
		}

		if ctx.Context != nil {
			if opts.Nonce == "" {
				opts.Nonce, _ = ctx.Context.Value(nonceKey{}).(string)
			}
			if opts.URL == "" {
				opts.URL, _ = ctx.Context.Value(requestURLKey{}).(string)
			}
			if defs, ok := ctx.Context.Value(defaultsKey{}).(map[string]string); ok && len(defs) > 0 {
				opts.Defaults = maps.Clone(defs)
			}
		}

		routes, err := routesFn()
		if err != nil {
			return goblade.HTML{}, err
		}

		zOpts := []jsroutes.Option{jsroutes.WithConfig(cfg)}
		if opts.HasGroups || len(opts.Groups) > 0 {
			zOpts = append(zOpts, jsroutes.WithGroups(opts.Groups...))
		}
		if opts.URL != "" {
			zOpts = append(zOpts, jsroutes.WithURL(opts.URL))
		}
		if len(opts.Defaults) > 0 {
			zOpts = append(zOpts, jsroutes.WithDefaults(opts.Defaults))
		}

		z, err := jsroutes.New(routes, zOpts...)
		if err != nil {
			return goblade.HTML{}, err
		}

		if opts.JSON {
			html, err := z.JSONScript()
			if err != nil {
				return goblade.HTML{}, err
			}
			return goblade.TrustedHTML(html), nil
		}

		var state *renderState
		if ctx.Context != nil {
			state, _ = ctx.Context.Value(renderStateKey{}).(*renderState)
		}

		if state != nil {
			state.mu.Lock()
			already := state.generated
			if !already {
				html, err := z.Script(opts.Nonce)
				if err != nil {
					state.mu.Unlock()
					return goblade.HTML{}, err
				}
				state.generated = true
				state.mu.Unlock()
				return goblade.TrustedHTML(html), nil
			}
			state.mu.Unlock()

			html, err := z.MergeScript(opts.Nonce)
			if err != nil {
				return goblade.HTML{}, err
			}
			return goblade.TrustedHTML(html), nil
		}

		html, err := z.Script(opts.Nonce)
		if err != nil {
			return goblade.HTML{}, err
		}
		return goblade.TrustedHTML(html), nil
	})
}

func parseDirectiveArgs(ctx *goblade.DirectiveContext) (jsroutes.GenerateOptions, error) {
	var opts jsroutes.GenerateOptions
	if len(ctx.Args) > 3 {
		return opts, fmt.Errorf("%w: expected at most 3 arguments (group, nonce, json)", ErrInvalidDirectiveArg)
	}

	var sawGroup, sawNonce, sawJSON bool
	for i, arg := range ctx.Args {
		switch arg.Label {
		case "":
			switch i {
			case 0:
				groups, hasGroups, err := parseGroupsValue(arg.Value)
				if err != nil {
					return opts, err
				}
				opts.Groups = groups
				opts.HasGroups = hasGroups
				sawGroup = true
			case 1:
				nonce, err := parseNonceValue(arg.Value)
				if err != nil {
					return opts, err
				}
				opts.Nonce = nonce
				sawNonce = true
			case 2:
				jsonMode, err := parseBoolValue(arg.Value)
				if err != nil {
					return opts, err
				}
				opts.JSON = jsonMode
				sawJSON = true
			}
		case "group":
			if sawGroup {
				return opts, fmt.Errorf("%w: duplicate group argument", ErrInvalidDirectiveArg)
			}
			groups, hasGroups, err := parseGroupsValue(arg.Value)
			if err != nil {
				return opts, err
			}
			opts.Groups = groups
			opts.HasGroups = hasGroups
			sawGroup = true
		case "nonce":
			if sawNonce {
				return opts, fmt.Errorf("%w: duplicate nonce argument", ErrInvalidDirectiveArg)
			}
			nonce, err := parseNonceValue(arg.Value)
			if err != nil {
				return opts, err
			}
			opts.Nonce = nonce
			sawNonce = true
		case "json":
			if sawJSON {
				return opts, fmt.Errorf("%w: duplicate json argument", ErrInvalidDirectiveArg)
			}
			jsonMode, err := parseBoolValue(arg.Value)
			if err != nil {
				return opts, err
			}
			opts.JSON = jsonMode
			sawJSON = true
		default:
			return opts, fmt.Errorf("%w: unknown named argument %q", ErrInvalidDirectiveArg, arg.Label)
		}
	}
	return opts, nil
}

func parseGroupsValue(value any) ([]string, bool, error) {
	if value == nil {
		return nil, false, nil
	}
	if s, ok := value.(string); ok {
		if s == "" {
			return nil, true, fmt.Errorf("%w: empty group name", jsroutes.ErrUnknownGroup)
		}
		return []string{s}, true, nil
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		if v.Len() > 256 {
			return nil, false, fmt.Errorf("%w: too many group names", ErrInvalidDirectiveArg)
		}
		out := make([]string, 0, v.Len())
		for i := range v.Len() {
			elem, ok := v.Index(i).Interface().(string)
			if !ok {
				return nil, false, fmt.Errorf("%w: group names must be strings", ErrInvalidDirectiveArg)
			}
			if elem == "" {
				return nil, true, fmt.Errorf("%w: empty group name", jsroutes.ErrUnknownGroup)
			}
			out = append(out, elem)
		}
		return out, true, nil
	}
	return nil, false, fmt.Errorf("%w: group must be a string, string slice, or null", ErrInvalidDirectiveArg)
}

func parseNonceValue(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%w: nonce must be a string or null", ErrInvalidDirectiveArg)
	}
	return s, nil
}

func parseBoolValue(value any) (bool, error) {
	if value == nil {
		return false, nil
	}
	b, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%w: json must be a boolean", ErrInvalidDirectiveArg)
	}
	return b, nil
}
