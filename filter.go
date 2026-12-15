package jsroutes

import (
	"fmt"
	"strings"
)

// MatchPattern reports whether name matches pattern using Laravel's Str::is
// wildcard rules: '*' matches zero or more bytes (including '.', '/', and
// newlines), and every other byte matches literally.
//
// Matching splits on '*' and scans segments left-to-right using KMP
// (Knuth-Morris-Pratt), guaranteeing O(len(pattern) + len(name)) worst-case
// time and zero regular-expression backtracking.
func MatchPattern(pattern, name string) bool {
	if pattern == name {
		return true
	}
	if pattern == "" {
		return false
	}

	firstStar := strings.IndexByte(pattern, '*')
	if firstStar == -1 {
		return false
	}

	// Prefix before the first '*' must match at the start of name.
	prefix := pattern[:firstStar]
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := name[len(prefix):]

	// Suffix after the last '*' must match at the end of the remaining bytes
	// (checked after consuming prefix so prefix and suffix never overlap).
	lastStar := strings.LastIndexByte(pattern, '*')
	suffix := pattern[lastStar+1:]
	if !strings.HasSuffix(rest, suffix) {
		return false
	}
	middle := rest[:len(rest)-len(suffix)]

	// Match every literal segment between the first and last '*' greedily
	// left-to-right.
	segStart := firstStar + 1
	for segStart < lastStar {
		nextStar := strings.IndexByte(pattern[segStart:lastStar], '*')
		var seg string
		if nextStar == -1 {
			seg = pattern[segStart:lastStar]
			segStart = lastStar
		} else {
			seg = pattern[segStart : segStart+nextStar]
			segStart += nextStar + 1
		}
		if seg == "" {
			continue
		}
		idx := kmpIndex(middle, seg)
		if idx == -1 {
			return false
		}
		middle = middle[idx+len(seg):]
	}
	return true
}

// kmpIndex returns the index of the first instance of needle in haystack, or
// -1 if needle is not present, in strict O(len(haystack) + len(needle))
// worst-case time.
func kmpIndex(haystack, needle string) int {
	m := len(needle)
	if m == 0 {
		return 0
	}
	n := len(haystack)
	if m > n {
		return -1
	}
	if m == 1 {
		return strings.IndexByte(haystack, needle[0])
	}

	lps := make([]int, m)
	for i, length := 1, 0; i < m; {
		if needle[i] == needle[length] {
			length++
			lps[i] = length
			i++
		} else if length > 0 {
			length = lps[length-1]
		} else {
			lps[i] = 0
			i++
		}
	}

	for i, j := 0, 0; i < n; {
		if haystack[i] == needle[j] {
			i++
			j++
			if j == m {
				return i - m
			}
		} else if j > 0 {
			j = lps[j-1]
		} else {
			i++
		}
	}
	return -1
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
// routes).
//
// When patterns is non-empty and every pattern starts with '!', matching routes
// (against pattern[1:]) are rejected regardless of include, matching PHP's
// Tighten\Ziggy\Ziggy::filter().
func filterEntries(routes []NamedRoute, patterns []string, include bool) []NamedRoute {
	if len(patterns) == 0 {
		if include {
			return nil
		}
		out := make([]NamedRoute, len(routes))
		copy(out, routes)
		return out
	}

	// Check whether all patterns start with '!' first (matches PHP Ziggy::filter
	// for both include=true and include=false).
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

	// Inclusion mode with positive or mixed positive/negative patterns: must
	// not match any '!negated' pattern AND must match at least one positive
	// pattern.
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

func applyConfigFilters(routes []NamedRoute, cfg Config, hasGroups bool, groups []string) ([]NamedRoute, error) {
	if cfg.Only != nil && cfg.Except != nil {
		return nil, ErrConflictingFilters
	}

	if hasGroups || len(groups) > 0 {
		if len(groups) == 0 {
			// Explicitly empty group selection matches zero routes rather than
			// falling back to default or unfiltered routes.
			return nil, nil
		}
		var combined []string
		for _, g := range groups {
			if g == "" {
				return nil, fmt.Errorf("%w: empty group name", ErrUnknownGroup)
			}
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
