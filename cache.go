// Package main implements turath-mcp: fast MCP access to the turath.io corpus.
package main

import (
	"sync"
	"time"
)

// entry is one cached value with an expiry.
type entry struct {
	exp time.Time
	val any
}

// TTLCache is a bounded in-memory TTL store. Oldest ~10% of entries are
// evicted at max size to keep memory bounded. Safe for concurrent use.
type TTLCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	max     int
	store   map[string]entry
	order   []string
	hits    int64
	misses  int64
}

// NewTTLCache creates a cache with the given default TTL and max entries.
func NewTTLCache(ttl time.Duration, max int) *TTLCache {
	return &TTLCache{ttl: ttl, max: max, store: make(map[string]entry, 1024)}
}

// Get returns the cached value, or nil on miss/expiry.
func (c *TTLCache) Get(key string) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.store[key]
	if !ok {
		c.misses++
		return nil
	}
	if time.Now().After(e.exp) {
		delete(c.store, key)
		c.misses++
		return nil
	}
	c.hits++
	return e.val
}

// Set stores a value with the default TTL (or ttlOverride when > 0).
func (c *TTLCache) Set(key string, val any, ttlOverride time.Duration) {
	ttl := c.ttl
	if ttlOverride > 0 {
		ttl = ttlOverride
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.store) >= c.max {
		n := c.max / 10
		if n < 1 {
			n = 1
		}
		for i := 0; i < n && len(c.order) > 0; i++ {
			k := c.order[0]
			c.order = c.order[1:]
			delete(c.store, k)
		}
	}
	if _, ok := c.store[key]; !ok {
		c.order = append(c.order, key)
	}
	c.store[key] = entry{exp: time.Now().Add(ttl), val: val}
}

// Stats returns cache counters for turath_status.
func (c *TTLCache) Stats() (entries int, hits, misses int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.store), c.hits, c.misses
}
