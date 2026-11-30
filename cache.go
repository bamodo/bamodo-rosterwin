package main

import (
	"sync"
	"time"
)

// maxCachedResults bounds the number of derived results kept in memory. Each
// distinct combination of request kind and item parameters takes one slot.
const maxCachedResults = 64

// snapshot is one read of the Uninstall registry keys with its lookup indexes.
// It is never modified after creation.
type snapshot struct {
	gen     uint64
	taken   time.Time
	entries []entry
	byID    map[string]*entry
	byName  map[string]*entry
}

type cachedResult struct {
	gen   uint64
	hkcu  bool
	value any
}

// inventoryCache keeps one registry snapshot per HKCU setting and the results
// derived from it, keyed by request kind and effective item parameters.
type inventoryCache struct {
	load func(searchHKCU bool) []entry
	now  func() time.Time

	// refreshMu serializes registry reads, so concurrent requests on an expired
	// snapshot trigger one read instead of one each.
	refreshMu sync.Mutex

	mu        sync.Mutex
	gen       uint64
	snapshots map[bool]*snapshot
	results   map[string]cachedResult
}

func newInventoryCache(load func(searchHKCU bool) []entry, now func() time.Time) *inventoryCache {
	return &inventoryCache{
		load:      load,
		now:       now,
		snapshots: make(map[bool]*snapshot, 2),
		results:   make(map[string]cachedResult),
	}
}

func (c *inventoryCache) freshSnapshot(searchHKCU bool, ttl time.Duration) *snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	s := c.snapshots[searchHKCU]
	if s != nil && c.now().Sub(s.taken) < ttl {
		return s
	}

	return nil
}

// snapshot returns a registry snapshot younger than ttl, reading the registry
// when the current one is older.
func (c *inventoryCache) snapshot(searchHKCU bool, ttl time.Duration) *snapshot {
	cur := c.freshSnapshot(searchHKCU, ttl)
	if cur != nil {
		return cur
	}

	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	// Another request may have refreshed the snapshot while this one waited.
	cur = c.freshSnapshot(searchHKCU, ttl)
	if cur != nil {
		return cur
	}

	ents := c.load(searchHKCU)
	s := &snapshot{
		taken:   c.now(),
		entries: ents,
		byID:    make(map[string]*entry, len(ents)),
		byName:  make(map[string]*entry, len(ents)),
	}
	for i := range ents {
		s.byID[determineUniqueID(ents[i])] = &ents[i]
		s.byName[ents[i].Name] = &ents[i]
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.gen++
	s.gen = c.gen
	c.snapshots[searchHKCU] = s

	// Results built from the replaced snapshot can never be returned again.
	for k, r := range c.results {
		if r.hkcu == searchHKCU {
			delete(c.results, k)
		}
	}

	return s
}

// result returns the cached value of kind for opt, or builds it from the
// current snapshot. A cached value is reused only while the snapshot it was
// built from is still the current one.
func (c *inventoryCache) result(kind string, opt options, build func(*snapshot) (any, error)) (any, error) {
	s := c.snapshot(opt.SearchHKCU, opt.CacheTTL)
	key := opt.resultKey(kind)

	c.mu.Lock()
	r, ok := c.results[key]
	c.mu.Unlock()

	if ok && r.gen == s.gen {
		return r.value, nil
	}

	value, err := build(s)
	if err != nil {
		return nil, err
	}

	c.store(key, cachedResult{gen: s.gen, hkcu: opt.SearchHKCU, value: value})

	return value, nil
}

func (c *inventoryCache) store(key string, r cachedResult) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cur := c.snapshots[r.hkcu]
	if cur == nil || cur.gen != r.gen {
		return
	}

	_, exists := c.results[key]
	if !exists && len(c.results) >= maxCachedResults {
		c.evictOldest()
	}

	c.results[key] = r
}

func (c *inventoryCache) evictOldest() {
	var (
		oldestKey string
		oldestGen uint64
		found     bool
	)

	for k, r := range c.results {
		if !found || r.gen < oldestGen {
			oldestKey, oldestGen, found = k, r.gen, true
		}
	}

	if found {
		delete(c.results, oldestKey)
	}
}
