package memory

import (
	"container/list"
	"sync"
)

// EVictor handles LRU eviction for memory management
type Evictor struct {
	maxEntries int
	cache      *list.List
	items      map[string]*list.Element
	mu         sync.RWMutex
}

// CacheItem represents an item in the cache
type CacheItem struct {
	Key   string
	Value interface{}
	Size  int64
}

// NewEvictor creates a new LRU evictor
func NewEvictor(maxEntries int) *Evictor {
	return &Evictor{
		maxEntries: maxEntries,
		cache:      list.New(),
		items:      make(map[string]*list.Element),
	}
}

// Add adds an item to the cache
func (e *Evictor) Add(key string, value interface{}, size int64) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Check if key already exists
	if elem, exists := e.items[key]; exists {
		e.cache.MoveToFront(elem)
		elem.Value.(*CacheItem).Value = value
		elem.Value.(*CacheItem).Size = size
		return
	}

	// Create new item
	item := &CacheItem{
		Key:   key,
		Value: value,
		Size:  size,
	}

	// Add to front
	elem := e.cache.PushFront(item)
	e.items[key] = elem

	// Evict if necessary
	for e.cache.Len() > e.maxEntries {
		e.evictOldest()
	}
}

// Get retrieves an item from the cache
func (e *Evictor) Get(key string) (interface{}, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if elem, exists := e.items[key]; exists {
		e.cache.MoveToFront(elem)
		return elem.Value.(*CacheItem).Value, true
	}

	return nil, false
}

// Remove removes an item from the cache
func (e *Evictor) Remove(key string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if elem, exists := e.items[key]; exists {
		e.cache.Remove(elem)
		delete(e.items, key)
	}
}

// Clear clears the entire cache
func (e *Evictor) Clear() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.cache = list.New()
	e.items = make(map[string]*list.Element)
}

// Len returns the number of items in the cache
func (e *Evictor) Len() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cache.Len()
}

// evictOldest removes the oldest item from the cache
func (e *Evictor) evictOldest() {
	elem := e.cache.Back()
	if elem != nil {
		item := elem.Value.(*CacheItem)
		delete(e.items, item.Key)
		e.cache.Remove(elem)
	}
}

// GetStats returns cache statistics
func (e *Evictor) GetStats() *EvictorStats {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var totalSize int64
	for _, item := range e.items {
		totalSize += item.Value.(*CacheItem).Size
	}

	return &EvictorStats{
		Entries:   e.cache.Len(),
		TotalSize: totalSize,
		MaxSize:   e.maxEntries,
	}
}

// EvictorStats holds evictor statistics
type EvictorStats struct {
	Entries   int   `json:"entries"`
	TotalSize int64 `json:"total_size"`
	MaxSize   int   `json:"max_size"`
}
