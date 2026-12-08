package resources

import (
	"errors"
	"sync"
)

// DefaultStreamWorkers matches the original engine's 2-thread async file
// streaming pool (doc 01 §9, doc 07 §4, doc 08 M4).
const DefaultStreamWorkers = 2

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

// ErrStreamerClosed is returned when Submit is called after Close.
var ErrStreamerClosed = errors.New("resources: async streamer is closed")

// StreamResult represents a completed background asset load ready to be
// committed on the main thread at a deterministic tick boundary (doc 07 §4).
type StreamResult struct {
	Key   string
	Value any
	Err   error
}

type streamJob struct {
	key  string
	load func() (any, error)
	done chan StreamResult
}

// Streamer executes asset loads across a fixed pool of worker goroutines
// (default 2) and delivers completed results through a channel polled at tick
// boundaries (doc 07 §4, S04 §7).
type Streamer struct {
	cache   *Cache
	workers int
	jobs    chan streamJob
	ready   chan StreamResult

	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

// NewStreamer starts a background streaming pool with workers goroutines
// (defaults to DefaultStreamWorkers = 2 if workers <= 0).
func NewStreamer(workers int, cache *Cache) *Streamer {
	if workers <= 0 {
		workers = DefaultStreamWorkers
	}
	if cache == nil {
		cache = NewCache()
	}
	s := &Streamer{
		cache:   cache,
		workers: workers,
		jobs:    make(chan streamJob, 128),
		ready:   make(chan StreamResult, 128),
	}
	for i := 0; i < workers; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	return s
}

func (s *Streamer) worker() {
	defer s.wg.Done()
	for job := range s.jobs {
		var res StreamResult
		if v, hit := s.cache.Get(job.key); hit {
			res = StreamResult{Key: job.key, Value: v}
		} else {
			val, err := job.load()
			if err == nil {
				s.cache.Put(job.key, val)
			}
			res = StreamResult{Key: job.key, Value: val, Err: err}
		}
		job.done <- res
		close(job.done)
		s.ready <- res
	}
}

// Workers returns the configured worker goroutine count.
func (s *Streamer) Workers() int {
	return s.workers
}

// Submit queues an asynchronous load for key and returns a channel that yields
// its StreamResult once complete. Completed results are also queued for
// PollReady at tick boundaries.
func (s *Streamer) Submit(key string, load func() (any, error)) (<-chan StreamResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrStreamerClosed
	}
	done := make(chan StreamResult, 1)
	s.jobs <- streamJob{key: key, load: load, done: done}
	return done, nil
}

// PollReady non-blockingly drains all completed StreamResults currently
// waiting in the ready queue so the main simulation thread can integrate them
// deterministically at a tick boundary (doc 07 §4).
func (s *Streamer) PollReady() []StreamResult {
	var out []StreamResult
	for {
		select {
		case r := <-s.ready:
			out = append(out, r)
		default:
			return out
		}
	}
}

// Close stops accepting new jobs and waits for all in-flight worker goroutines
// to finish cleanly.
func (s *Streamer) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.jobs)
	s.mu.Unlock()
	s.wg.Wait()
}
