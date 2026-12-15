package jsroutes

import "errors"

var (
	// ErrConflictingFilters is returned when both Only and Except route filters
	// are configured at the same time. Failing closed prevents routes excluded
	// by Except from being exposed accidentally.
	ErrConflictingFilters = errors.New("jsroutes: cannot configure both only and except route filters")

	// ErrUnknownGroup is returned when a requested route group name is not
	// defined in Config.Groups. Failing closed prevents an unknown group name
	// from exposing unfiltered routes.
	ErrUnknownGroup = errors.New("jsroutes: unknown route group")

	// ErrInvalidNonce is returned when a CSP nonce contains control characters,
	// whitespace, invalid UTF-8, or HTML attribute/tag metacharacters.
	ErrInvalidNonce = errors.New("jsroutes: invalid CSP nonce")

	// ErrInvalidRouteName is returned when a route name, parameter name, or
	// binding key contains invalid UTF-8 or a reserved JavaScript prototype key
	// (__proto__, constructor, prototype).
	ErrInvalidRouteName = errors.New("jsroutes: invalid route or parameter name")

	// ErrInvalidURL is returned when a base URL contains invalid UTF-8, control
	// characters, malformed syntax, or a disallowed URI scheme.
	ErrInvalidURL = errors.New("jsroutes: invalid base URL")

	// ErrInvalidPath is returned when an output path is empty, invalid UTF-8,
	// contains NUL bytes, or cannot be resolved safely.
	ErrInvalidPath = errors.New("jsroutes: invalid output path")

	// ErrPathTraversal is returned when a relative output path escapes the
	// configured base directory or traverses a symbolic link.
	ErrPathTraversal = errors.New("jsroutes: output path escapes base directory")
)
