package main

import (
	"hash/fnv"
	"sync"
	"sync/atomic"
	"time"
)

type item struct {
	key      string
	value    []byte
	expireAt int64

	level int
	slot  int
	prev  *item
	next  *item
}

func (it *item) expired(now int64) bool {
	return it.expireAt > 0 && now >= it.expireAt
}

type shard struct {
	mu    sync.RWMutex
	items map[string]*item
	wheel *timeWheel
}

type store struct {
	shards [shardCount]*shard
	count  atomic.Int64
}

func newStore() *store {
	now := time.Now().UnixNano()
	s := &store{}
	for i := range s.shards {
		s.shards[i] = &shard{
			items: make(map[string]*item),
			wheel: newTimeWheel(now),
		}
	}
	return s
}

func (s *store) startJanitor(stop <-chan struct{}) {
	for _, sh := range s.shards {
		go func(sh *shard) {
			ticker := time.NewTicker(wheelConfig[0])
			defer ticker.Stop()
			for {
				select {
				case now := <-ticker.C:
					sh.cleanup(now.UnixNano(), &s.count)
				case <-stop:
					return
				}
			}
		}(sh)
	}
}

func (sh *shard) cleanup(now int64, count *atomic.Int64) {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	sh.wheel.advance(now, func(it *item) {
		cur, ok := sh.items[it.key]
		if ok && cur == it && it.expired(now) {
			delete(sh.items, it.key)
			count.Add(-1)
		}
	})
}

func (s *store) Set(key string, value []byte, ttl time.Duration) {
	s.set(key, value, ttl, true)
}

func (s *store) SetOwned(key string, value []byte, ttl time.Duration) {
	s.set(key, value, ttl, false)
}

func (s *store) set(key string, value []byte, ttl time.Duration, cloneValue bool) {
	sh := s.shardFor(key)
	now := time.Now().UnixNano()

	sh.mu.Lock()
	defer sh.mu.Unlock()

	it, exists := sh.items[key]
	if !exists {
		it = &item{key: key, level: -1, slot: -1}
		sh.items[key] = it
		s.count.Add(1)
	} else {
		sh.wheel.remove(it)
	}

	if cloneValue {
		it.value = append([]byte(nil), value...)
	} else {
		it.value = value
	}
	if ttl > 0 {
		it.expireAt = now + int64(ttl)
		sh.wheel.add(it, now)
	} else {
		it.expireAt = 0
		it.level = -1
		it.slot = -1
		it.prev = nil
		it.next = nil
	}
}

func (s *store) Get(key string) ([]byte, bool) {
	value, ok := s.getView(key)
	if !ok {
		return nil, false
	}
	return append([]byte(nil), value...), true
}

func (s *store) getView(key string) ([]byte, bool) {
	sh := s.shardFor(key)
	now := time.Now().UnixNano()

	sh.mu.RLock()
	it, ok := sh.items[key]
	if !ok {
		sh.mu.RUnlock()
		return nil, false
	}
	if !it.expired(now) {
		value := it.value
		sh.mu.RUnlock()
		return value, true
	}
	sh.mu.RUnlock()

	sh.mu.Lock()
	defer sh.mu.Unlock()
	it, ok = sh.items[key]
	if ok && it.expired(now) {
		sh.wheel.remove(it)
		delete(sh.items, key)
		s.count.Add(-1)
	}
	return nil, false
}

func (s *store) Delete(key string) bool {
	sh := s.shardFor(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	it, ok := sh.items[key]
	if !ok {
		return false
	}
	sh.wheel.remove(it)
	delete(sh.items, key)
	s.count.Add(-1)
	return true
}

func (s *store) Len() int64 {
	return s.count.Load()
}

func (s *store) shardFor(key string) *shard {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return s.shards[h.Sum32()%shardCount]
}
