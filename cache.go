package jsroutes

import (
	"slices"
	"sync"
)

// RouteCache caches compiled route slices across requests and clears them on
// demand, matching Tighten\Ziggy\Ziggy::clearRoutes() without process-global
// mutable state.
//
// RouteCache is safe for concurrent use by multiple goroutines.
type RouteCache struct {
	mu     sync.RWMutex
	loaded bool
	routes []Route
}

// NewRouteCache returns an empty RouteCache.
func NewRouteCache() *RouteCache {
	return &RouteCache{}
}

// Get returns the cached route snapshot if populated, or calls build once to
// populate the cache and returns a defensive copy of the routes.
func (c *RouteCache) Get(build func() []Route) []Route {
	c.mu.RLock()
	if c.loaded {
		copied := slices.Clone(c.routes)
		c.mu.RUnlock()
		return copied
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		if build != nil {
			c.routes = slices.Clone(build())
		} else {
			c.routes = nil
		}
		c.loaded = true
	}
	return slices.Clone(c.routes)
}

// Clear discards the cached routes so the next Get call rebuilds them
// (equivalent to Tighten\Ziggy\Ziggy::clearRoutes()).
func (c *RouteCache) Clear() {
	c.mu.Lock()
	c.loaded = false
	c.routes = nil
	c.mu.Unlock()
}
