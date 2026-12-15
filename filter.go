package jsroutes

import (
	"fmt"
	"strings"
)

// MatchPattern reports whether name matches pattern using Laravel's Str::is
// wildcard rules: '*' matches zero or more of any byte (including '.', '/',
// and newlines), and all other characters match literally.
//
// Matching runs in linear memory without regular-expression compilation or
// exponential backtracking.
func MatchPattern(pattern, name string) bool {
	if pattern == name {
		return true
	}
	if pattern == "" {
		return false
	}

	pi, ni := 0, 0
	starIdx := -1
	matchIdx := 0

	for ni < len(name) {
		if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = ni
			pi++
		} else if pi < len(pattern) && pattern[pi] == name[ni] {
			pi++
			ni++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			ni = matchIdx
		} else {
			return false
		}
	}

	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if MatchPattern(p, name) {
			return true
		}
	}
	return false
}

// filterEntries filters routes by patterns following Ziggy::filter semantics,
// failing closed on empty include lists (an empty include list matches zero
// routes rather than all routes).
func filterEntries(routes []NamedRoute, patterns []string, include bool) []NamedRoute {
	if len(patterns) == 0 {
		if include {
			return nil
		}
		out := make([]NamedRoute, len(routes))
		copy(out, routes)
		return out
	}

	// Exclusion mode (e.g. config.Except or Filter(patterns, false)).
	if !include {
		out := make([]NamedRoute, 0, len(routes))
		for _, r := range routes {
			if !matchAny(patterns, r.Name) {
				out = append(out, r)
			}
		}
		return out
	}

	// Inclusion mode: check whether all patterns are negated ('!pattern').
	allNegated := true
	for _, p := range patterns {
		if !strings.HasPrefix(p, "!") {
			allNegated = false
			break
		}
	}

	if allNegated {
		out := make([]NamedRoute, 0, len(routes))
		for _, r := range routes {
			rejected := false
			for _, p := range patterns {
				if MatchPattern(p[1:], r.Name) {
					rejected = true
					break
				}
			}
			if !rejected {
				out = append(out, r)
			}
		}
		return out
	}

	// Mixed or positive-only patterns: must not match any '!negated' pattern
	// AND must match at least one positive pattern.
	out := make([]NamedRoute, 0, len(routes))
	for _, r := range routes {
		excluded := false
		matched := false
		for _, p := range patterns {
			if strings.HasPrefix(p, "!") {
				if MatchPattern(p[1:], r.Name) {
					excluded = true
					break
				}
			} else if MatchPattern(p, r.Name) {
				matched = true
			}
		}
		if !excluded && matched {
			out = append(out, r)
		}
	}
	return out
}

func applyConfigFilters(routes []NamedRoute, cfg Config, groups []string) ([]NamedRoute, error) {
	if cfg.Only != nil && cfg.Except != nil {
		return nil, ErrConflictingFilters
	}

	if len(groups) > 0 {
		var combined []string
		for _, g := range groups {
			patterns, ok := cfg.Groups[g]
			if !ok {
				return nil, fmt.Errorf("%w: %q", ErrUnknownGroup, g)
			}
			combined = append(combined, patterns...)
		}
		return filterEntries(routes, combined, true), nil
	}

	if cfg.Except != nil {
		return filterEntries(routes, cfg.Except, false), nil
	}
	if cfg.Only != nil {
		return filterEntries(routes, cfg.Only, true), nil
	}

	out := make([]NamedRoute, len(routes))
	copy(out, routes)
	return out, nil
}
