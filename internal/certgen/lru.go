package certgen

import (
	"container/list"
	"crypto/tls"
	"sync"
	"time"
)

type cacheEntry struct {
	cert        *tls.Certificate
	expiresAt   int64
	listElement *list.Element
}

// certLRUCache is an LRU cache of TLS certificates. An expired certificate stays until Get
// finds it or the LRU order evicts it. There is deliberately no background cleanup: every proxy
// start creates a new cache, and a cleanup goroutine with no way to stop it would keep the old
// one in memory for good.
type certLRUCache struct {
	sync.Mutex

	// maxSize is the maximum number of certificates the cache can store.
	maxSize int
	// list is the doubly linked list used for LRU eviction.
	list *list.List
	// cache is the map of host to certificate.
	cache map[string]cacheEntry
}

func newCertLRUCache(maxSize int) *certLRUCache {
	return &certLRUCache{
		cache:   make(map[string]cacheEntry),
		list:    list.New(),
		maxSize: maxSize,
	}
}

// Get returns the certificate for the given host, or nil if it is not cached.
func (c *certLRUCache) Get(host string) *tls.Certificate {
	c.Lock()
	defer c.Unlock()

	entry, ok := c.cache[host]
	if !ok {
		return nil
	}
	if time.Now().Unix() > entry.expiresAt {
		c.list.Remove(entry.listElement)
		delete(c.cache, host)
		return nil
	}

	c.list.MoveToFront(entry.listElement)

	return entry.cert
}

// Put adds the certificate for the given host to the cache.
func (c *certLRUCache) Put(host string, expiresAt time.Time, cert *tls.Certificate) {
	c.Lock()
	defer c.Unlock()

	if e, ok := c.cache[host]; ok {
		c.list.MoveToFront(e.listElement)
		c.cache[host] = cacheEntry{
			cert:        cert,
			expiresAt:   expiresAt.Unix(),
			listElement: e.listElement,
		}
		return
	}

	if c.list.Len() >= c.maxSize {
		// Evict the least recently used host.
		e := c.list.Back()
		c.list.Remove(e)
		delete(c.cache, e.Value.(string))
	}

	listElement := c.list.PushFront(host)
	c.cache[host] = cacheEntry{
		cert:        cert,
		expiresAt:   expiresAt.Unix(),
		listElement: listElement,
	}
}
