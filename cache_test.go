package main

import (
	"fmt"
	"testing"
	"time"
)

type fakeRegistry struct {
	reads   map[bool]int
	entries []entry
}

func (f *fakeRegistry) load(searchHKCU bool) []entry {
	f.reads[searchHKCU]++

	return append([]entry(nil), f.entries...)
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestCache() (*inventoryCache, *fakeRegistry, *fakeClock) {
	reg := &fakeRegistry{
		reads:   map[bool]int{},
		entries: []entry{{Name: "Alpha"}, {Name: "Beta"}, {Name: "Beta Update"}},
	}
	clock := &fakeClock{t: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}

	return newInventoryCache(reg.load, clock.now), reg, clock
}

func cachedCount(t *testing.T, c *inventoryCache, opt options) int {
	t.Helper()

	v, err := c.result(kindCount, opt, func(s *snapshot) (any, error) {
		return countEntries(s.entries, opt), nil
	})
	if err != nil {
		t.Fatalf("result: %s", err.Error())
	}

	n, ok := v.(int)
	if !ok {
		t.Fatalf("cached value has type %T, want int", v)
	}

	return n
}

func TestCacheKeysResultsByParameters(t *testing.T) {
	c, reg, _ := newTestCache()
	base := newPluginConfig().Default.baseOptions(nil, nil)

	all := cachedCount(t, c, base)
	filtered := cachedCount(t, c, base.withParams([]string{"exclude=Update"}))
	again := cachedCount(t, c, base)

	if all != 3 || filtered != 2 || again != 3 {
		t.Errorf("counts = %d, %d, %d; want 3, 2, 3", all, filtered, again)
	}

	if reg.reads[false] != 1 {
		t.Errorf("registry read %d times within one lifetime, want 1", reg.reads[false])
	}
}

func TestCacheExpiresWithTTL(t *testing.T) {
	c, reg, clock := newTestCache()
	opt := newPluginConfig().Default.baseOptions(nil, nil).withParams([]string{"cachettl=60s"})

	if n := cachedCount(t, c, opt); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}

	reg.entries = append(reg.entries, entry{Name: "Gamma"})

	clock.t = clock.t.Add(59 * time.Second)
	if n := cachedCount(t, c, opt); n != 3 {
		t.Errorf("count before expiry = %d, want cached 3", n)
	}

	clock.t = clock.t.Add(time.Second)
	if n := cachedCount(t, c, opt); n != 4 {
		t.Errorf("count after expiry = %d, want 4", n)
	}

	if reg.reads[false] != 2 {
		t.Errorf("registry reads = %d, want 2", reg.reads[false])
	}
}

func TestCacheSeparatesHKCU(t *testing.T) {
	c, reg, _ := newTestCache()
	base := newPluginConfig().Default.baseOptions(nil, nil)

	cachedCount(t, c, base)
	cachedCount(t, c, base.withParams([]string{"hkcu=true"}))
	cachedCount(t, c, base)

	if reg.reads[false] != 1 || reg.reads[true] != 1 {
		t.Errorf("reads = %v, want one per HKCU setting", reg.reads)
	}
}

func TestCacheIsBounded(t *testing.T) {
	c, _, _ := newTestCache()
	base := newPluginConfig().Default.baseOptions(nil, nil)

	for i := range maxCachedResults * 2 {
		cachedCount(t, c, base.withParams([]string{fmt.Sprintf("exclude=^x%d", i)}))
	}

	if n := len(c.results); n > maxCachedResults {
		t.Errorf("cache holds %d results, limit %d", n, maxCachedResults)
	}
}

func TestCacheDropsResultsOfReplacedSnapshot(t *testing.T) {
	c, _, clock := newTestCache()
	base := newPluginConfig().Default.baseOptions(nil, nil)

	cachedCount(t, c, base)
	cachedCount(t, c, base.withParams([]string{"exclude=Update"}))

	clock.t = clock.t.Add(base.CacheTTL)
	cachedCount(t, c, base)

	if n := len(c.results); n != 1 {
		t.Errorf("cache holds %d results after refresh, want 1", n)
	}
}
