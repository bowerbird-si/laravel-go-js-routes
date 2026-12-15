package jsroutes

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// GenerateFilesOptions configures GenerateFiles (matching PHP's
// Tighten\Ziggy\CommandRouteGenerator / `php artisan ziggy:generate`).
type GenerateFilesOptions struct {
	// Path overrides Config.OutputPath (default "resources/js/ziggy.js").
	// Directories receive "/ziggy" automatically, and ".js", ".ts", or ".d.ts"
	// suffixes are normalized matching PHP's CommandRouteGenerator.
	Path string

	// Types enables generating a TypeScript declaration file (.d.ts) alongside
	// the JavaScript file (matching `--types`).
	Types bool

	// TypesPath overrides the TypeScript declaration file path (matching
	// `--types=path/to/file.d.ts` or Config.TypesPath). Setting TypesPath
	// implies Types = true.
	TypesPath string

	// TypesOnly generates only the TypeScript declaration file without writing
	// the JavaScript file (matching `--types-only`).
	TypesOnly bool

	// Realpath treats Path and TypesPath as pre-resolved paths rather than
	// confining them inside baseDir (matching `--realpath`).
	Realpath bool

	// URL overrides the base URL (matching `--url`). Relative paths such as
	// "/foo/bar" are resolved against Config.URL.
	URL string

	// Groups restricts output to one or more named groups (matching `--group`).
	// A nil slice means unset; a non-nil empty slice matches zero routes.
	Groups []string

	// HasGroups marks an explicit group selector even when Groups is empty, so
	// an explicit empty group list never widens to default routes.
	HasGroups bool

	// Only restricts output to routes matching these patterns (matching `--only`).
	// Setting both Only (or HasOnly) and Except (or HasExcept) returns
	// ErrConflictingFilters.
	Only    []string
	HasOnly bool

	// Except excludes routes matching these patterns (matching `--except`).
	Except    []string
	HasExcept bool
}

// GenerateResult reports the files written by GenerateFiles.
type GenerateResult struct {
	// JSPath is the written JavaScript file path, or "" when TypesOnly is true.
	JSPath string
	// TypesPath is the written TypeScript declaration file path, or "" when
	// types were not requested.
	TypesPath string
}

// GenerateFiles writes Ziggy's JavaScript and/or TypeScript declaration files,
// matching Tighten\Ziggy\CommandRouteGenerator.
//
// Both destination paths, parent directories, leaf targets, and formatted
// contents are validated and staged before either destination is replaced, and
// destination collisions (including through aliased/symlinked parent
// directories in Realpath mode) are rejected with ErrInvalidPath.
//
// When opts.Realpath is false, output paths are resolved relative to baseDir
// and confined using os.Root, stepping directory handles component-by-component
// and rejecting parent-directory traversal ("..") and symbolic links. Writes
// are performed atomically via a temporary file in the target directory
// followed by sync and rename.
func GenerateFiles(baseDir string, routes []Route, cfg Config, opts GenerateFilesOptions) (GenerateResult, error) {
	hasOnly := opts.HasOnly || opts.Only != nil
	hasExcept := opts.HasExcept || opts.Except != nil
	if hasOnly && hasExcept {
		return GenerateResult{}, ErrConflictingFilters
	}

	zOpts := []Option{WithConfig(cfg)}
	if opts.URL != "" {
		zOpts = append(zOpts, WithURL(opts.URL))
	}
	if opts.HasGroups || opts.Groups != nil {
		zOpts = append(zOpts, WithGroups(opts.Groups...))
	}
	if hasExcept {
		zOpts = append(zOpts, WithExcept(opts.Except...))
	} else if hasOnly {
		zOpts = append(zOpts, WithOnly(opts.Only...))
	}

	z, err := New(routes, zOpts...)
	if err != nil {
		return GenerateResult{}, err
	}

	rawPath := opts.Path
	if rawPath == "" {
		rawPath = cfg.OutputPath
	}
	if rawPath == "" {
		rawPath = DefaultOutputPath
	}
	if err := validatePathInput(rawPath); err != nil {
		return GenerateResult{}, err
	}

	wantJS := !opts.TypesOnly
	wantTypes := opts.Types || opts.TypesPath != "" || opts.TypesOnly

	// Format all requested outputs up front so a custom formatter error never
	// leaves partial writes on disk.
	var jsContent, typesContent string
	if wantJS {
		jsContent, err = z.File()
		if err != nil {
			return GenerateResult{}, err
		}
	}
	if wantTypes {
		typesContent, err = z.Types()
		if err != nil {
			return GenerateResult{}, err
		}
	}

	if !opts.Realpath {
		if baseDir == "" {
			return GenerateResult{}, fmt.Errorf("%w: base directory is required when Realpath is false", ErrInvalidPath)
		}
		return generateFilesConfined(baseDir, cfg, opts, rawPath, wantJS, jsContent, wantTypes, typesContent)
	}
	return generateFilesRealpath(cfg, opts, rawPath, wantJS, jsContent, wantTypes, typesContent)
}

type stagedConfinedWrite struct {
	dir    *os.Root
	tmp    string
	leaf   string
	result string
}

func (s *stagedConfinedWrite) cleanup() {
	if s == nil || s.dir == nil {
		return
	}
	if s.tmp != "" {
		_ = s.dir.Remove(s.tmp)
		s.tmp = ""
	}
	_ = s.dir.Close()
	s.dir = nil
}

func stageConfinedWrite(root *os.Root, absBase, relPath, body string) (*stagedConfinedWrite, error) {
	dir, err := openConfinedDir(root, filepath.Dir(relPath))
	if err != nil {
		return nil, err
	}
	base := filepath.Base(relPath)
	if info, err := dir.Lstat(base); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			_ = dir.Close()
			return nil, fmt.Errorf("%w: symbolic link at %q", ErrPathTraversal, relPath)
		}
		if info.IsDir() {
			_ = dir.Close()
			return nil, fmt.Errorf("%w: %q is a directory", ErrInvalidPath, relPath)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		_ = dir.Close()
		return nil, err
	}

	tmp := ".ziggy-" + rand.Text() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		_ = dir.Close()
		return nil, err
	}
	_, writeErr := f.WriteString(body)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		_ = dir.Remove(tmp)
		_ = dir.Close()
		return nil, err
	}

	return &stagedConfinedWrite{
		dir:    dir,
		tmp:    tmp,
		leaf:   base,
		result: filepath.Join(absBase, relPath),
	}, nil
}

func generateFilesConfined(baseDir string, cfg Config, opts GenerateFilesOptions, rawPath string, wantJS bool, jsContent string, wantTypes bool, typesContent string) (GenerateResult, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}
	root, err := os.OpenRoot(absBase)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}
	defer root.Close()

	relPath, err := normalizeRelativePath(rawPath)
	if err != nil {
		return GenerateResult{}, err
	}
	if info, err := root.Lstat(relPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return GenerateResult{}, fmt.Errorf("%w: symbolic link at %q", ErrPathTraversal, relPath)
		}
		if info.IsDir() {
			relPath = filepath.Join(relPath, "ziggy")
		}
	}

	stem := stripJSExtension(relPath)

	var jsRel, typesRel string
	if wantJS {
		jsRel = stem + ".js"
	}
	if wantTypes {
		typesRel = stem + ".d.ts"
		if opts.TypesPath != "" {
			if err := validatePathInput(opts.TypesPath); err != nil {
				return GenerateResult{}, err
			}
			typesRel, err = normalizeRelativePath(opts.TypesPath)
			if err != nil {
				return GenerateResult{}, err
			}
		} else if cfg.TypesPath != "" {
			if err := validatePathInput(cfg.TypesPath); err != nil {
				return GenerateResult{}, err
			}
			typesRel, err = normalizeRelativePath(cfg.TypesPath)
			if err != nil {
				return GenerateResult{}, err
			}
		}
	}

	if wantJS && wantTypes && filepath.Clean(jsRel) == filepath.Clean(typesRel) {
		return GenerateResult{}, fmt.Errorf("%w: JavaScript and TypeScript outputs resolve to the same path %q", ErrInvalidPath, jsRel)
	}

	// Stage and validate BOTH destinations before replacing either file so an
	// invalid TypeScript destination (such as a directory or symlink) leaves
	// any existing JavaScript file untouched.
	var stagedJS, stagedTypes *stagedConfinedWrite
	defer func() {
		stagedJS.cleanup()
		stagedTypes.cleanup()
	}()

	if wantJS {
		stagedJS, err = stageConfinedWrite(root, absBase, jsRel, jsContent)
		if err != nil {
			return GenerateResult{}, err
		}
	}
	if wantTypes {
		stagedTypes, err = stageConfinedWrite(root, absBase, typesRel, typesContent)
		if err != nil {
			return GenerateResult{}, err
		}
	}

	var result GenerateResult
	if stagedJS != nil {
		if err := stagedJS.dir.Rename(stagedJS.tmp, stagedJS.leaf); err != nil {
			return GenerateResult{}, err
		}
		stagedJS.tmp = ""
		result.JSPath = stagedJS.result
	}
	if stagedTypes != nil {
		if err := stagedTypes.dir.Rename(stagedTypes.tmp, stagedTypes.leaf); err != nil {
			return GenerateResult{}, err
		}
		stagedTypes.tmp = ""
		result.TypesPath = stagedTypes.result
	}

	return result, nil
}

type stagedDirectWrite struct {
	tmp          string
	target       string
	resolvedPath string
}

func (s *stagedDirectWrite) cleanup() {
	if s == nil || s.tmp == "" {
		return
	}
	_ = os.Remove(s.tmp)
	s.tmp = ""
}

func resolveDirectTarget(targetPath string) (string, error) {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	resolvedTarget := filepath.Join(resolvedDir, filepath.Base(targetPath))
	if info, err := os.Stat(resolvedTarget); err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("%w: %q is a directory", ErrInvalidPath, targetPath)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return resolvedTarget, nil
}

func stageDirectWrite(targetPath, resolvedTarget, body string) (*stagedDirectWrite, error) {
	dir := filepath.Dir(resolvedTarget)
	tmp := filepath.Join(dir, ".ziggy-"+rand.Text()+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	_, writeErr := f.WriteString(body)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &stagedDirectWrite{
		tmp:          tmp,
		target:       targetPath,
		resolvedPath: resolvedTarget,
	}, nil
}

func generateFilesRealpath(cfg Config, opts GenerateFilesOptions, rawPath string, wantJS bool, jsContent string, wantTypes bool, typesContent string) (GenerateResult, error) {
	targetPath := filepath.Clean(rawPath)
	if info, err := os.Stat(targetPath); err == nil && info.IsDir() {
		targetPath = filepath.Join(targetPath, "ziggy")
	}

	stem := stripJSExtension(targetPath)

	var jsPath, typesPath string
	if wantJS {
		jsPath = stem + ".js"
	}
	if wantTypes {
		typesPath = stem + ".d.ts"
		if opts.TypesPath != "" {
			if err := validatePathInput(opts.TypesPath); err != nil {
				return GenerateResult{}, err
			}
			typesPath = filepath.Clean(opts.TypesPath)
		} else if cfg.TypesPath != "" {
			if err := validatePathInput(cfg.TypesPath); err != nil {
				return GenerateResult{}, err
			}
			typesPath = filepath.Clean(cfg.TypesPath)
		}
	}

	var resolvedJS, resolvedTypes string
	var err error
	if wantJS {
		resolvedJS, err = resolveDirectTarget(jsPath)
		if err != nil {
			return GenerateResult{}, err
		}
	}
	if wantTypes {
		resolvedTypes, err = resolveDirectTarget(typesPath)
		if err != nil {
			return GenerateResult{}, err
		}
	}
	if wantJS && wantTypes && resolvedJS == resolvedTypes {
		return GenerateResult{}, fmt.Errorf("%w: JavaScript and TypeScript outputs resolve to the same path %q", ErrInvalidPath, resolvedJS)
	}

	var stagedJS, stagedTypes *stagedDirectWrite
	defer func() {
		stagedJS.cleanup()
		stagedTypes.cleanup()
	}()

	if wantJS {
		stagedJS, err = stageDirectWrite(jsPath, resolvedJS, jsContent)
		if err != nil {
			return GenerateResult{}, err
		}
	}
	if wantTypes {
		stagedTypes, err = stageDirectWrite(typesPath, resolvedTypes, typesContent)
		if err != nil {
			return GenerateResult{}, err
		}
	}

	var result GenerateResult
	if stagedJS != nil {
		if err := os.Rename(stagedJS.tmp, stagedJS.resolvedPath); err != nil {
			return GenerateResult{}, err
		}
		stagedJS.tmp = ""
		result.JSPath = stagedJS.target
	}
	if stagedTypes != nil {
		if err := os.Rename(stagedTypes.tmp, stagedTypes.resolvedPath); err != nil {
			return GenerateResult{}, err
		}
		stagedTypes.tmp = ""
		result.TypesPath = stagedTypes.target
	}

	return result, nil
}

func validatePathInput(p string) error {
	if p == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if !utf8.ValidString(p) {
		return fmt.Errorf("%w: invalid UTF-8", ErrInvalidPath)
	}
	if strings.ContainsRune(p, 0) {
		return fmt.Errorf("%w: contains NUL byte", ErrInvalidPath)
	}
	return nil
}

// normalizeRelativePath strips leading separators (matching Laravel's
// base_path('/resources/js/custom.js')) while rejecting any parent traversal
// ("..") or volume prefix.
func normalizeRelativePath(raw string) (string, error) {
	if filepath.VolumeName(raw) != "" {
		return "", fmt.Errorf("%w: volume name not allowed in relative path %q", ErrPathTraversal, raw)
	}
	slashed := strings.ReplaceAll(raw, `\`, "/")
	trimmed := strings.TrimLeft(slashed, "/")
	if trimmed == "" {
		return "", fmt.Errorf("%w: path resolves to root directory", ErrInvalidPath)
	}
	for part := range strings.SplitSeq(trimmed, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: parent directory traversal in %q", ErrPathTraversal, raw)
		}
	}
	cleaned := filepath.Clean(filepath.FromSlash(trimmed))
	if cleaned == "." || cleaned == ".." || !filepath.IsLocal(cleaned) {
		return "", fmt.Errorf("%w: path %q is outside base directory", ErrPathTraversal, raw)
	}
	return cleaned, nil
}

func stripJSExtension(p string) string {
	switch {
	case strings.HasSuffix(p, ".d.ts"):
		return strings.TrimSuffix(p, ".d.ts")
	case strings.HasSuffix(p, ".ts"):
		return strings.TrimSuffix(p, ".ts")
	case strings.HasSuffix(p, ".js"):
		return strings.TrimSuffix(p, ".js")
	default:
		return p
	}
}

// openConfinedDir steps through parent directory components inside root using
// nested os.Root handles, checking each component with Lstat to reject
// symbolic links and creating missing directories in place.
func openConfinedDir(root *os.Root, relDir string) (*os.Root, error) {
	if relDir == "" || relDir == "." {
		return root.OpenRoot(".")
	}

	parts := strings.Split(relDir, string(filepath.Separator))
	cur, err := root.OpenRoot(".")
	if err != nil {
		return nil, err
	}

	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		info, err := cur.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			if mkErr := cur.Mkdir(part, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
				_ = cur.Close()
				return nil, mkErr
			}
			info, err = cur.Lstat(part)
		}
		if err != nil {
			_ = cur.Close()
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = cur.Close()
			return nil, fmt.Errorf("%w: symbolic link at %q", ErrPathTraversal, part)
		}
		if !info.IsDir() {
			_ = cur.Close()
			return nil, fmt.Errorf("%w: %q is not a directory", ErrInvalidPath, part)
		}
		next, err := cur.OpenRoot(part)
		_ = cur.Close()
		if err != nil {
			return nil, err
		}
		cur = next
	}
	return cur, nil
}
