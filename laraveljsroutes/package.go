package laraveljsroutes

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	jsroutes "github.com/bowerbird-si/laravel-go-js-routes"
)

// JSONContentType is the media type served by JSONResponse and ServeJSON.
const JSONContentType = "application/json"

// PackageOption configures the Laravel for Go package created by New.
type PackageOption func(*packageConfig)

type packageConfig struct {
	cfg    *jsroutes.Config
	source RouteSource
}

// WithConfig overrides the environment-loaded jsroutes.Config for the package.
func WithConfig(cfg jsroutes.Config) PackageOption {
	return func(p *packageConfig) {
		copied := cfg.Clone()
		p.cfg = &copied
	}
}

// WithRouteSource overrides the RouteSource read by the package. When omitted,
// the package automatically captures the application's *routing.Router.
func WithRouteSource(source RouteSource) PackageOption {
	return func(p *packageConfig) {
		p.source = source
	}
}

// Service exposes the registered Ziggy configuration and live application
// RouteSource inside HTTP handlers, commands, and views.
type Service struct {
	mu       sync.RWMutex
	source   RouteSource
	cfg      jsroutes.Config
	basePath string
}

func (s *Service) setSource(source RouteSource) {
	s.mu.Lock()
	s.source = source
	s.mu.Unlock()
}

// Source returns the bound RouteSource.
func (s *Service) Source() RouteSource {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.source
}

// Config returns a copy of the service's jsroutes.Config.
func (s *Service) Config() jsroutes.Config {
	return s.cfg.Clone()
}

// Ziggy builds a *jsroutes.Ziggy snapshot from the application's routes using
// the service's Config plus any per-call options.
func (s *Service) Ziggy(opts ...jsroutes.Option) (*jsroutes.Ziggy, error) {
	allOpts := make([]jsroutes.Option, 0, len(opts)+1)
	allOpts = append(allOpts, jsroutes.WithConfig(s.cfg))
	allOpts = append(allOpts, opts...)
	return FromSource(s.Source(), allOpts...)
}

// ZiggyForRequest builds a *jsroutes.Ziggy snapshot using req's origin
// (scheme, host, and port) as the base URL, matching Ziggy's request-aware
// subdomain and port behaviour.
func (s *Service) ZiggyForRequest(req *web.Request, opts ...jsroutes.Option) (*jsroutes.Ziggy, error) {
	allOpts := make([]jsroutes.Option, 0, len(opts)+2)
	allOpts = append(allOpts, jsroutes.WithConfig(s.cfg))
	if reqURL := RequestURL(req); reqURL != "" {
		allOpts = append(allOpts, jsroutes.WithURL(reqURL))
	}
	allOpts = append(allOpts, opts...)
	return FromSource(s.Source(), allOpts...)
}

// BladeRouteGenerator creates a fresh per-render *jsroutes.BladeRouteGenerator
// for the current application routes.
func (s *Service) BladeRouteGenerator() (*jsroutes.BladeRouteGenerator, error) {
	src := s.Source()
	if isNilRouteSource(src) {
		return nil, ErrNilRouter
	}
	return jsroutes.NewBladeRouteGenerator(ConvertRoutes(src.Routes()), s.cfg), nil
}

// From retrieves the registered *Service from a Laravel application or request
// context.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// RequestURL returns the normalized base URL (scheme, host, and optional port)
// of req, or "" if req is nil.
func RequestURL(req *web.Request) string {
	if req == nil {
		return ""
	}
	return strings.TrimRight(req.Root(), "/")
}

// JSONResponse returns a 200 OK *web.Response containing z's JSON payload.
func JSONResponse(z *jsroutes.Ziggy) (*web.Response, error) {
	if z == nil {
		return nil, errors.New("laraveljsroutes: ziggy instance is nil")
	}
	raw, err := z.ToJSON()
	if err != nil {
		return nil, err
	}
	header := http.Header{}
	header.Set("Content-Type", JSONContentType)
	return &web.Response{
		Status: http.StatusOK,
		Header: header,
		Body:   []byte(raw),
	}, nil
}

// ServeJSON registers a GET route on router at path that serves Ziggy's JSON
// route payload using the incoming request's origin (subdomain and port).
func ServeJSON(router *routing.Router, path string, cfg jsroutes.Config, opts ...jsroutes.Option) error {
	if router == nil {
		return ErrNilRouter
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	baseCfg := cfg.Clone()
	extraOpts := slices.Clone(opts)

	router.Get(path, func(req *web.Request) *web.Response {
		callOpts := make([]jsroutes.Option, 0, len(extraOpts)+2)
		callOpts = append(callOpts, jsroutes.WithConfig(baseCfg))
		if reqURL := RequestURL(req); reqURL != "" {
			callOpts = append(callOpts, jsroutes.WithURL(reqURL))
		}
		callOpts = append(callOpts, extraOpts...)
		z, err := FromSource(router, callOpts...)
		if err != nil {
			return web.Fail(err)
		}
		res, err := JSONResponse(z)
		if err != nil {
			return web.Fail(err)
		}
		return res
	})
	return nil
}

// New returns a laravel.Package (equivalent to Tighten\Ziggy\ZiggyServiceProvider)
// that captures the application's router, registers *Service, registers the
// ziggy:generate console command, and provides a "routes" html/template helper.
func New(opts ...PackageOption) laravel.Package {
	var p packageConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&p)
		}
	}
	return packageRegistration{cfg: p}
}

type packageRegistration struct {
	cfg packageConfig
}

func (p packageRegistration) Register(app *laravel.Registrar) error {
	var (
		cfg jsroutes.Config
		err error
	)
	if p.cfg.cfg != nil {
		cfg = p.cfg.cfg.Clone()
		if cfg.URL == "" && app.Config() != nil && app.Config().App.URL != "" {
			cfg.URL = app.Config().App.URL
		}
		err = cfg.Validate()
	} else {
		cfg, err = LoadConfig(app.Env(), app.Config())
	}
	if err != nil {
		return err
	}

	basePath := "."
	if app.Config() != nil && app.Config().App.BasePath != "" {
		basePath = app.Config().App.BasePath
	}

	svc := &Service{
		source:   p.cfg.source,
		cfg:      cfg,
		basePath: basePath,
	}

	if isNilRouteSource(svc.source) {
		app.Bare(func(rt *routing.Router, _ *config.Config) {
			svc.setSource(rt)
		})
	}

	app.Services(svc)
	app.Commands(&generateCommand{svc: svc})
	app.ViewFuncs(func(_ context.Context) template.FuncMap {
		gen := (*jsroutes.BladeRouteGenerator)(nil)
		return template.FuncMap{
			"routes": func(args ...any) (template.HTML, error) {
				if gen == nil {
					var gErr error
					gen, gErr = svc.BladeRouteGenerator()
					if gErr != nil {
						return "", gErr
					}
				}
				var gOpts jsroutes.GenerateOptions
				if len(args) > 2 {
					return "", errors.New("laraveljsroutes: routes helper expects at most 2 arguments (group, nonce)")
				}
				if len(args) > 0 && args[0] != nil {
					groupArg, ok := args[0].(string)
					if !ok {
						return "", errors.New("laraveljsroutes: routes helper group argument must be a string or nil")
					}
					gOpts.HasGroups = true
					groups := splitCSV(groupArg)
					if len(groups) == 0 {
						return "", fmt.Errorf("%w: empty group name", jsroutes.ErrUnknownGroup)
					}
					gOpts.Groups = groups
				}
				if len(args) > 1 && args[1] != nil {
					nonceArg, ok := args[1].(string)
					if !ok {
						return "", errors.New("laraveljsroutes: routes helper nonce argument must be a string or nil")
					}
					gOpts.Nonce = nonceArg
				}
				html, gErr := gen.Generate(gOpts)
				if gErr != nil {
					return "", gErr
				}
				return template.HTML(html), nil
			},
		}
	})

	return nil
}

// typesFlag supports --types (boolean), --types=false, and --types=path.d.ts,
// matching PHP's ziggy:generate --types option.
type typesFlag struct {
	enabled bool
	path    string
}

func (f *typesFlag) String() string {
	if !f.enabled {
		return "false"
	}
	if f.path != "" {
		return f.path
	}
	return "true"
}

func (f *typesFlag) IsBoolFlag() bool { return true }

func (f *typesFlag) Set(val string) error {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "false", "0":
		f.enabled = false
		f.path = ""
	case "true", "1", "":
		f.enabled = true
		f.path = ""
	default:
		f.enabled = true
		f.path = val
	}
	return nil
}

type optionalCSVFlag struct {
	set    bool
	values []string
}

func (f *optionalCSVFlag) String() string {
	return strings.Join(f.values, ",")
}

func (f *optionalCSVFlag) Set(val string) error {
	f.set = true
	f.values = append(f.values, splitCSV(val)...)
	return nil
}

type generateCommand struct {
	svc       *Service
	types     typesFlag
	typesOnly bool
	realpath  bool
	url       string
	groups    optionalCSVFlag
	only      optionalCSVFlag
	except    optionalCSVFlag
}

func (*generateCommand) Name() string { return "ziggy:generate" }

func (*generateCommand) Description() string {
	return "Generate a JavaScript file containing Ziggy's routes and configuration."
}

func (*generateCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{
			Name:        "PATH",
			Description: "Path to the generated JavaScript file (default: resources/js/ziggy.js)",
			Required:    false,
		},
	}
}

func (c *generateCommand) Flags(flags *flag.FlagSet) {
	flags.Var(&c.types, "types", "Generate a TypeScript declaration file (optional path)")
	flags.BoolVar(&c.typesOnly, "types-only", false, "Generate only a TypeScript declaration file")
	flags.BoolVar(&c.realpath, "realpath", false, "Treat provided output paths as pre-resolved paths")
	flags.StringVar(&c.url, "url", "", "Override the base URL or pathname")
	flags.Var(&c.groups, "group", "Generate routes for the named group(s)")
	flags.Var(&c.only, "only", "Comma-separated route name patterns to include")
	flags.Var(&c.except, "except", "Comma-separated route name patterns to exclude")
}

func (c *generateCommand) Run(ctx context.Context, out *console.Console) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	src := c.svc.Source()
	if isNilRouteSource(src) {
		return ErrNilRouter
	}

	opts := jsroutes.GenerateFilesOptions{
		Types:     c.types.enabled,
		TypesPath: c.types.path,
		TypesOnly: c.typesOnly,
		Realpath:  c.realpath,
		URL:       c.url,
	}
	if c.groups.set {
		opts.HasGroups = true
		if len(c.groups.values) == 0 {
			return fmt.Errorf("%w: empty --group flag", jsroutes.ErrUnknownGroup)
		}
		opts.Groups = c.groups.values
	}
	if len(out.Args) > 0 {
		opts.Path = out.Args[0]
	}
	if c.only.set {
		opts.HasOnly = true
		opts.Only = c.only.values
	}
	if c.except.set {
		opts.HasExcept = true
		opts.Except = c.except.values
	}

	if _, err := jsroutes.GenerateFiles(c.svc.basePath, ConvertRoutes(src.Routes()), c.svc.cfg, opts); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out.Stdout(), "Files generated!")
	return err
}
