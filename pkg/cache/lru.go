package cache

import (
	"container/list"
	"fmt"
	"sync"
	"time"

	"wbtest/pkg/logger"
	"wbtest/pkg/metric"
)

const (
	_removePreallocSize = 10
)

type evictedItem[K comparable, V any] struct {
	key   K
	value V
}

type LRUCache[K comparable, V any] struct {
	cache   map[K]*list.Element
	lruList *list.List
	mutex   sync.Mutex
	log     logger.Logger
	metrics metric.Cache

	capacity        int
	cleanupInterval time.Duration
	cleanupStop     chan struct{}
	onEvicted       func(key K, value V)
}

type entry[K comparable, V any] struct {
	key     K
	value   V
	expires time.Time
}

func NewLRUCache[K comparable, V any](
	capacity int,
	log logger.Logger,
	metrics metric.Cache,
) (*LRUCache[K, V], error) {
	if capacity <= 0 {
		return nil, fmt.Errorf("cache.NewLRUCache: capacity must be positive, got %d", capacity)
	}
	return &LRUCache[K, V]{
		capacity: capacity,
		cache:    make(map[K]*list.Element),
		lruList:  list.New(),
		log:      log,
		metrics:  metrics,
	}, nil
}

func (c *LRUCache[K, V]) Get(key K) (V, bool) {
	var zero V

	c.mutex.Lock()

	elem, ok := c.cache[key]
	if !ok {
		c.metrics.Miss("order")
		c.mutex.Unlock()
		return zero, false
	}

	entry, ok := elem.Value.(*entry[K, V])
	if !ok {
		c.log.Errorw("cache contains value of unexpected type",
			"type", fmt.Sprintf("%T", elem.Value),
		)
		evicted, hasEvicted := c.removeElementLocked(elem)
		c.metrics.Miss("order")
		c.metrics.Size("order", c.lruList.Len())
		onEvicted := c.onEvicted
		c.mutex.Unlock()
		if hasEvicted && onEvicted != nil {
			onEvicted(evicted.key, evicted.value)
		}
		return zero, false
	}

	if !entry.expires.IsZero() && time.Now().After(entry.expires) {
		evicted, hasEvicted := c.removeElementLocked(elem)
		c.metrics.Miss("order")
		c.metrics.Size("order", c.lruList.Len())
		onEvicted := c.onEvicted
		c.mutex.Unlock()
		if hasEvicted && onEvicted != nil {
			onEvicted(evicted.key, evicted.value)
		}
		return zero, false
	}

	c.lruList.MoveToFront(elem)
	c.metrics.Hit("order")
	value := entry.value
	c.mutex.Unlock()

	return value, true
}

func (c *LRUCache[K, V]) Put(key K, value V, ttl time.Duration) {
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}

	c.mutex.Lock()

	if elem, ok := c.cache[key]; ok {
		if entry, exist := elem.Value.(*entry[K, V]); exist {
			c.lruList.MoveToFront(elem)
			entry.value = value
			entry.expires = expires
			c.mutex.Unlock()
			return
		}
		c.lruList.Remove(elem)
		delete(c.cache, key)
	}

	var evicted evictedItem[K, V]
	var hasEvicted bool

	if c.lruList.Len() >= c.capacity {
		evicted, hasEvicted = c.removeOldestLocked()
	}

	e := &entry[K, V]{
		key:     key,
		value:   value,
		expires: expires,
	}
	elem := c.lruList.PushFront(e)
	c.cache[key] = elem
	c.metrics.Size("order", c.lruList.Len())
	onEvicted := c.onEvicted
	c.mutex.Unlock()

	if hasEvicted && onEvicted != nil {
		onEvicted(evicted.key, evicted.value)
	}
}

func (c *LRUCache[K, V]) Has(key K) bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	elem, ok := c.cache[key]
	if !ok {
		return false
	}
	entry, ok := elem.Value.(*entry[K, V])
	if !ok {
		return false
	}
	return entry.expires.IsZero() || time.Now().Before(entry.expires)
}

func (c *LRUCache[K, V]) Len() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.lruList.Len()
}

func (c *LRUCache[K, V]) Capacity() int {
	return c.capacity
}

func (c *LRUCache[K, V]) Purge() {
	var evicted []evictedItem[K, V]

	c.mutex.Lock()
	for key, elem := range c.cache {
		if entry, ok := elem.Value.(*entry[K, V]); ok {
			evicted = append(evicted, evictedItem[K, V]{key, entry.value})
		}
	}
	c.lruList.Init()
	clear(c.cache)
	c.metrics.Size("order", 0)
	onEvicted := c.onEvicted
	c.mutex.Unlock()

	if onEvicted != nil {
		for _, item := range evicted {
			onEvicted(item.key, item.value)
		}
	}
}

func (c *LRUCache[K, V]) StartCleanup(interval time.Duration) {
	c.mutex.Lock()
	if c.cleanupStop != nil {
		close(c.cleanupStop)
	}
	c.cleanupInterval = interval
	stopCh := make(chan struct{})
	c.cleanupStop = stopCh
	c.mutex.Unlock()

	go c.runCleanup(interval, stopCh)
}

func (c *LRUCache[K, V]) StopCleanup() {
	c.mutex.Lock()
	if c.cleanupStop != nil {
		close(c.cleanupStop)
		c.cleanupStop = nil
	}
	c.mutex.Unlock()
}

func (c *LRUCache[K, V]) runCleanup(interval time.Duration, stopCh <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.cleanupExpired()
		case <-stopCh:
			return
		}
	}
}

func (c *LRUCache[K, V]) cleanupExpired() {
	c.mutex.Lock()

	now := time.Now()
	toRemove := make([]*list.Element, 0, _removePreallocSize)

	for _, elem := range c.cache {
		entry, ok := elem.Value.(*entry[K, V])
		if !ok {
			continue
		}
		if entry.expires.IsZero() {
			continue
		}
		if now.After(entry.expires) {
			toRemove = append(toRemove, elem)
		}
	}

	evicted := make([]evictedItem[K, V], 0, len(toRemove))
	for _, elem := range toRemove {
		if item, ok := c.removeElementLocked(elem); ok {
			evicted = append(evicted, item)
		}
	}

	remaining := c.lruList.Len()
	if len(evicted) > 0 {
		c.metrics.Size("order", remaining)
	}

	onEvicted := c.onEvicted
	c.mutex.Unlock()

	if onEvicted != nil {
		for _, item := range evicted {
			onEvicted(item.key, item.value)
		}
	}

	if len(evicted) > 0 {
		c.log.Infow("cache cleanup completed",
			"removed", len(evicted),
			"remaining", remaining,
		)
	}
}

func (c *LRUCache[K, V]) removeOldestLocked() (evictedItem[K, V], bool) {
	elem := c.lruList.Back()
	if elem == nil {
		return evictedItem[K, V]{}, false
	}
	return c.removeElementLocked(elem)
}

// removeElementLocked must be called with mutex held.
// Returns the evicted item; caller fires onEvicted after releasing lock.
func (c *LRUCache[K, V]) removeElementLocked(elem *list.Element) (evictedItem[K, V], bool) {
	c.lruList.Remove(elem)
	entry, ok := elem.Value.(*entry[K, V])
	if !ok {
		c.log.Errorw("cache contains value of unexpected type",
			"type", fmt.Sprintf("%T", elem.Value),
		)
		return evictedItem[K, V]{}, false
	}
	delete(c.cache, entry.key)
	c.metrics.Eviction("order", "lru")
	return evictedItem[K, V]{key: entry.key, value: entry.value}, true
}

func (c *LRUCache[K, V]) SetOnEvicted(onEvicted func(key K, value V)) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.onEvicted = onEvicted
}
