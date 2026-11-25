package main

import (
	"testing"
	"time"
)

func TestCacheSetGet(t *testing.T) {
	c := NewTTLCache(time.Minute, 8)
	c.Set("k", "v", 0)
	if got := c.Get("k"); got != "v" {
		t.Fatalf("Get = %v, want v", got)
	}
	entries, hits, misses := c.Stats()
	if entries != 1 || hits != 1 || misses != 0 {
		t.Fatalf("stats = entries %d hits %d misses %d, want 1/1/0", entries, hits, misses)
	}
}

func TestCacheExpiry(t *testing.T) {
	c := NewTTLCache(time.Minute, 8)
	c.Set("short", 1, 10*time.Millisecond)
	time.Sleep(25 * time.Millisecond)
	if got := c.Get("short"); got != nil {
		t.Fatalf("expired value still returned: %v", got)
	}
	entries, _, misses := c.Stats()
	if entries != 0 || misses != 1 {
		t.Fatalf("stats = entries %d misses %d, want 0/1", entries, misses)
	}
}

func TestCacheEvictsOldestAtMax(t *testing.T) {
	c := NewTTLCache(time.Minute, 10)
	for i := 0; i < 10; i++ {
		c.Set(string(rune('a'+i)), i, 0)
	}
	c.Set("overflow", 99, 0)
	entries, _, _ := c.Stats()
	if entries != 10 {
		t.Fatalf("entries = %d, want 10 after eviction", entries)
	}
	if got := c.Get("a"); got != nil {
		t.Fatalf("oldest entry should be evicted, got %v", got)
	}
	if got := c.Get("overflow"); got != 99 {
		t.Fatalf("new entry = %v, want 99", got)
	}
}

func TestCacheOverwriteKeepsOneEntry(t *testing.T) {
	c := NewTTLCache(time.Minute, 8)
	c.Set("k", 1, 0)
	c.Set("k", 2, 0)
	if got := c.Get("k"); got != 2 {
		t.Fatalf("Get = %v, want 2 after overwrite", got)
	}
	entries, _, _ := c.Stats()
	if entries != 1 {
		t.Fatalf("entries = %d, want 1", entries)
	}
}

func TestCacheTTLOverride(t *testing.T) {
	c := NewTTLCache(time.Hour, 8)
	c.Set("fast", "x", 5*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if got := c.Get("fast"); got != nil {
		t.Fatalf("ttl override ignored, got %v", got)
	}
	c.Set("slow", "y", 0)
	if got := c.Get("slow"); got != "y" {
		t.Fatalf("default ttl entry lost: %v", got)
	}
}
