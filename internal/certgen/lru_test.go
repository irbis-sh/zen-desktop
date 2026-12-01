package certgen

import (
	"crypto/tls"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// TestPutAndGet tests that certificates can be stored in the cache and retrieved.
func TestPutAndGet(t *testing.T) {
	t.Parallel()

	cache := newCertLRUCache(100)
	cert := &tls.Certificate{}
	cache.Put("example.com", time.Now().Add(24*time.Hour), cert)
	if cache.Get("example.com") != cert {
		t.Errorf("Expected the retrieved certificate to be the same as the one put in")
	}
}

// TestPutMultipleTimes tests that certificates can be stored in the cache multiple times.
func TestPutMultipleTimes(t *testing.T) {
	t.Parallel()

	cache := newCertLRUCache(100)
	cert1 := &tls.Certificate{}
	cert2 := &tls.Certificate{}
	cache.Put("example.com", time.Now().Add(24*time.Hour), cert1)
	cache.Put("example.com", time.Now().Add(24*time.Hour), cert2)
	if cache.Get("example.com") != cert2 {
		t.Errorf("Expected the retrieved certificate to be the same as the one put in")
	}
}

// TestMultipleCerts tests that multiple certificates can be stored in the cache.
func TestMultipleCerts(t *testing.T) {
	t.Parallel()

	cache := newCertLRUCache(1000)
	certs := make([]*tls.Certificate, 1000)

	expiresAt := time.Now().Add(24 * time.Hour)
	for i := 0; i < 1000; i++ {
		certs[i] = &tls.Certificate{}
		cache.Put(fmt.Sprintf("example%d.com", i), expiresAt, certs[i])
	}

	for _, i := range rand.Perm(1000) { // #nosec G404 -- shuffles test lookup order, not used for security purposes
		if cache.Get(fmt.Sprintf("example%d.com", i)) != certs[i] {
			t.Fatalf("Expected the retrieved certificate to be the same as the one put in. Failure at index %d.", i)
		}
	}
}

// TestGetExpired tests that expired certificates are not returned.
func TestGetExpired(t *testing.T) {
	t.Parallel()

	cache := newCertLRUCache(1000)
	cert := &tls.Certificate{}
	cache.Put("example.com", time.Now().Add(-time.Hour), cert)
	if cache.Get("example.com") != nil {
		t.Errorf("Expected the retrieved certificate to be nil")
	}
}

// TestLRU tests that the LRU eviction policy works.
func TestLRU(t *testing.T) {
	t.Parallel()

	cache := newCertLRUCache(2000)

	certsToBeEvicted := make([]*tls.Certificate, 1000)
	certsToBeKept := make([]*tls.Certificate, 1000)
	expiresAt := time.Now().Add(24 * time.Hour)

	for i := 0; i < 1000; i++ {
		certsToBeEvicted[i] = &tls.Certificate{}
		cache.Put(fmt.Sprintf("%d.evict.com", i), expiresAt, certsToBeEvicted[i])
	}

	for i := 0; i < 1000; i++ {
		certsToBeKept[i] = &tls.Certificate{}
		cache.Put(fmt.Sprintf("%d.keep.com", i), expiresAt, certsToBeKept[i])
	}

	for _, i := range rand.Perm(1000) { // #nosec G404 -- shuffles test lookup order, not used for security purposes
		cache.Get(fmt.Sprintf("%d.keep.com", i))
	}

	for i := 0; i < 1000; i++ {
		cache.Put(fmt.Sprintf("%d.new.com", i), expiresAt, &tls.Certificate{})
	}

	for _, i := range rand.Perm(1000) { // #nosec G404 -- shuffles test lookup order, not used for security purposes
		if cache.Get(fmt.Sprintf("%d.evict.com", i)) != nil {
			t.Fatalf("Expected the certificate to be evicted. Failure at index %d.", i)
		}
	}

	for _, i := range rand.Perm(1000) { // #nosec G404 -- shuffles test lookup order, not used for security purposes
		if cache.Get(fmt.Sprintf("%d.keep.com", i)) != certsToBeKept[i] {
			t.Fatalf("Expected the certificate to be kept. Failure at index %d.", i)
		}
	}
}
