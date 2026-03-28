package whatsapp

import (
	"container/list"
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Deduplicator prevents processing the same WhatsApp message twice.
// Uses an in-memory LRU cache for the hot path and a DB table as fallback.
type Deduplicator struct {
	db *pgxpool.Pool

	mu       sync.Mutex
	cache    map[string]*list.Element
	order    *list.List
	capacity int
}

func NewDeduplicator(db *pgxpool.Pool, cacheCapacity int) *Deduplicator {
	return &Deduplicator{
		db:       db,
		cache:    make(map[string]*list.Element, cacheCapacity),
		order:    list.New(),
		capacity: cacheCapacity,
	}
}

// IsDuplicateLocal checks the in-memory LRU only (fast, no I/O).
// Used in the webhook handler hot path before enqueuing.
func (d *Deduplicator) IsDuplicateLocal(messageID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if elem, ok := d.cache[messageID]; ok {
		d.order.MoveToFront(elem)
		return true
	}
	return false
}

// CheckAndMark checks if a message has been processed (DB + local cache).
// If not seen before, inserts into both DB and local cache.
// Returns true if duplicate (already processed).
func (d *Deduplicator) CheckAndMark(ctx context.Context, messageID string) (bool, error) {
	// Check local cache first
	if d.IsDuplicateLocal(messageID) {
		return true, nil
	}

	// Try to insert into DB — ON CONFLICT means it already exists
	tag, err := d.db.Exec(ctx,
		`INSERT INTO wa_message_log (message_id, received_at)
		 VALUES ($1, NOW())
		 ON CONFLICT (message_id) DO NOTHING`,
		messageID,
	)
	if err != nil {
		return false, err
	}

	// If no row was inserted, it was a duplicate
	if tag.RowsAffected() == 0 {
		return true, nil
	}

	// New message — add to local cache
	d.addToCache(messageID)
	return false, nil
}

func (d *Deduplicator) addToCache(messageID string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Already in cache (race with IsDuplicateLocal)
	if _, ok := d.cache[messageID]; ok {
		return
	}

	// Evict oldest if at capacity
	if d.order.Len() >= d.capacity {
		oldest := d.order.Back()
		if oldest != nil {
			delete(d.cache, oldest.Value.(string))
			d.order.Remove(oldest)
		}
	}

	elem := d.order.PushFront(messageID)
	d.cache[messageID] = elem
}
