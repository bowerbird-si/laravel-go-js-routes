package jsroutes

import "sync"

// RouteCache caches compiled route slices across requests and clears them on
// demand, matching Tighten\Ziggy\Ziggy::clearRoutes() without process-global
// mutable state.
//
// RouteCache deep-copies routes on both ingress and egress so callers cannot
// mutate nested slices or maps retained inside the cache. RouteCache is safe
// for concurrent use by multiple goroutines.
type RouteCache struct {
	mu     sync.RWMutex
	loaded bool
	routes []Route
}

// NewRouteCache returns an empty RouteCache.
func NewRouteCache() *RouteCache {
	return &RouteCache{}
}

// Get returns a deep copy of the cached route snapshot if populated, or calls
// build once to populate the cache and returns a deep copy of the result.
func (c *RouteCache) Get(build func() []Route) []Route {
	c.mu.RLock()
	if c.loaded {
		copied := CloneRoutes(c.routes)
		c.mu.RUnlock()
		return copied
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		if build != nil {
			c.routes = CloneRoutes(build())
		} else {
			c.routes = nil
		}
		c.loaded = true
	}
	return CloneRoutes(c.routes)
}

// Clear discards the cached routes so the next Get call rebuilds them
// (equivalent to Tighten\Ziggy\Ziggy::clearRoutes()).
func (c *RouteCache) Clear() {
	c.mu.Lock()
	c.loaded = false
	c.routes = nil
	c.mu.Unlock()
}
