package resources

import "sync"

// Cache is a thread-safe in-memory asset cache keyed by canonical string ID.
type Cache struct {
	mu      sync.RWMutex
	entries map[string]any
}

// NewCache creates an empty Cache.
func NewCache() *Cache {
	return &Cache{
		entries: make(map[string]any),
	}
}

// Get retrieves a cached asset by key.
func (c *Cache) Get(key string) (any, bool) {
	c.mu.RLock()
	v, ok := c.entries[key]
	c.mu.RUnlock()
	return v, ok
}

// Put inserts or replaces an asset in the cache.
func (c *Cache) Put(key string, val any) {
	c.mu.Lock()
	c.entries[key] = val
	c.mu.Unlock()
}

// GetOrLoad returns the cached entry for key, or invokes load and caches the
// result if load succeeds.
func (c *Cache) GetOrLoad(key string, load func() (any, error)) (any, error) {
	if v, ok := c.Get(key); ok {
		return v, nil
	}
	val, err := load()
	if err != nil {
		return nil, err
	}
	c.Put(key, val)
	return val, nil
}

// Evict removes key from the cache.
func (c *Cache) Evict(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// Clear empties the cache.
func (c *Cache) Clear() {
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// Len returns the number of cached assets.
func (c *Cache) Len() int {
	c.mu.RLock()
	n := len(c.entries)
	c.mu.RUnlock()
	return n
}
