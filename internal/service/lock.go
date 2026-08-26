package service

import "sync"

// keyedLock provides per-key mutual exclusion with reference counting so that
// locks for keys no longer in use release their map entries. This lets
// different manifests resolve concurrently while the same manifest (same hash)
// serializes to guarantee deterministic idempotency.
type keyedLock struct {
	mu    sync.Mutex
	locks map[string]*lockEntry
}

type lockEntry struct {
	mu   sync.Mutex
	refs int
}

// newKeyedLock constructs an empty keyedLock.
func newKeyedLock() *keyedLock {
	return &keyedLock{locks: map[string]*lockEntry{}}
}

// lock acquires the per-key mutex, returning an unlock function.
func (k *keyedLock) lock(key string) func() {
	k.mu.Lock()
	e, ok := k.locks[key]
	if !ok {
		e = &lockEntry{}
		k.locks[key] = e
	}
	e.refs++
	k.mu.Unlock()

	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		k.mu.Lock()
		e.refs--
		if e.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}
