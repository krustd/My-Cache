package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func BenchmarkStoreSet(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Set(fmt.Sprintf("key-%d", i), value, 0)
	}
}

func BenchmarkStoreSetTTL(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")
	ttl := time.Minute

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Set(fmt.Sprintf("key-%d", i), value, ttl)
	}
}

func BenchmarkStoreSetTTLPrecomputedKeys(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")
	ttl := time.Minute
	keys := makeBenchmarkKeys(b.N)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Set(keys[i], value, ttl)
	}
}

func BenchmarkStoreGet(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")
	for i := 0; i < 100_000; i++ {
		s.Set(fmt.Sprintf("key-%d", i), value, 0)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.Get(fmt.Sprintf("key-%d", i%100_000))
	}
}

func BenchmarkStoreGetPrecomputedKeys(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")
	keys := makeBenchmarkKeys(100_000)
	for i := range keys {
		s.Set(keys[i], value, 0)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.Get(keys[i%len(keys)])
	}
}

func BenchmarkStoreDelete(b *testing.B) {
	s := newStore()
	value := []byte("hello benchmark")
	for i := 0; i < b.N; i++ {
		s.Set(fmt.Sprintf("key-%d", i), value, 0)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Delete(fmt.Sprintf("key-%d", i))
	}
}

func BenchmarkRawTimeWheelAdd(b *testing.B) {
	now := time.Now().UnixNano()
	wheel := newTimeWheel(now)
	items := make([]item, b.N)
	expireAt := now + int64(time.Minute)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items[i].key = "k"
		items[i].expireAt = expireAt
		items[i].level = -1
		items[i].slot = -1
		wheel.add(&items[i], now)
	}
}

func makeBenchmarkKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	return keys
}

func BenchmarkRawTimeWheelSlotInsert(b *testing.B) {
	now := time.Now().UnixNano()
	wheel := newTimeWheel(now)
	items := make([]item, b.N)
	levelIdx := 1
	slotIdx := 42
	slot := &wheel.levels[levelIdx].slots[slotIdx]

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		it := &items[i]
		it.level = levelIdx
		it.slot = slotIdx
		it.prev = nil
		it.next = slot.head
		if slot.head != nil {
			slot.head.prev = it
		}
		slot.head = it
	}
}

func BenchmarkRawTimeWheelAddRemove(b *testing.B) {
	now := time.Now().UnixNano()
	wheel := newTimeWheel(now)
	items := make([]item, b.N)
	expireAt := now + int64(time.Minute)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items[i].key = "k"
		items[i].expireAt = expireAt
		items[i].level = -1
		items[i].slot = -1
		wheel.add(&items[i], now)
		wheel.remove(&items[i])
	}
}

func BenchmarkRawTimeWheelAdvanceExpired(b *testing.B) {
	const batchSize = 1024
	expired := 0

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now := time.Now().UnixNano()
		wheel := newTimeWheel(now)
		items := make([]item, batchSize)
		expireAt := now + int64(wheelConfig[0])
		for j := range items {
			items[j].key = "k"
			items[j].expireAt = expireAt
			items[j].level = -1
			items[j].slot = -1
			wheel.add(&items[j], now)
		}
		wheel.advance(expireAt, func(*item) {
			expired++
		})
	}
	b.StopTimer()
	if expired != b.N*batchSize {
		b.Fatalf("expected %d expired items, got %d", b.N*batchSize, expired)
	}
}

func BenchmarkHTTPDistributedPost(b *testing.B) {
	handler := newBenchmarkHandler()
	body := "hello benchmark"

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("POST", fmt.Sprintf("/cache/key-%d", i), strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}
}

func BenchmarkHTTPDistributedGet(b *testing.B) {
	handler := newBenchmarkHandler()
	for i := 0; i < 100_000; i++ {
		req := httptest.NewRequest("POST", fmt.Sprintf("/cache/key-%d", i), strings.NewReader("hello benchmark"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", fmt.Sprintf("/cache/key-%d", i%100_000), nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}
}

func BenchmarkHTTPLocalPost(b *testing.B) {
	handler := newLocalBenchmarkHandler()
	body := "hello benchmark"

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("POST", fmt.Sprintf("/cache/key-%d", i), strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}
}

func BenchmarkHTTPLocalGet(b *testing.B) {
	handler := newLocalBenchmarkHandler()
	for i := 0; i < 100_000; i++ {
		req := httptest.NewRequest("POST", fmt.Sprintf("/cache/key-%d", i), strings.NewReader("hello benchmark"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", fmt.Sprintf("/cache/key-%d", i%100_000), nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}
}

func newBenchmarkHandler() *server {
	cache := newStore()
	return &server{
		store: cache,
		ring:  newHashRing("http://example.test"),
		self:  "http://example.test",
	}
}

type localBenchmarkHandler struct {
	store *store
}

func newLocalBenchmarkHandler() *localBenchmarkHandler {
	return &localBenchmarkHandler{store: newStore()}
}

func (h *localBenchmarkHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		writeBytes(w, http.StatusOK, "application/json", okResponse)
	case r.URL.Path == "/stats":
		writeStats(w, h.store.Len())
	case strings.HasPrefix(r.URL.Path, "/cache/"):
		h.handleCache(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *localBenchmarkHandler) handleCache(w http.ResponseWriter, r *http.Request) {
	key, withTTL, ok := parseCachePath(r.URL.Path)
	if !ok {
		http.Error(w, "path must be /cache/{key} or /cache/{key}/ttl", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if withTTL {
			http.NotFound(w, r)
			return
		}
		value, ok := h.store.getView(key)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(value)
	case http.MethodPost:
		var ttl time.Duration
		if withTTL {
			var err error
			ttl, err = ttlFromRequest(r)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if ttl <= 0 {
				http.Error(w, "ttl is required for /cache/{key}/ttl", http.StatusBadRequest)
				return
			}
		}
		body, err := readBody(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h.store.SetOwned(key, body, ttl)
		writeBytes(w, http.StatusOK, "application/json", storedResponse)
	case http.MethodDelete:
		if withTTL {
			http.NotFound(w, r)
			return
		}
		if h.store.Delete(key) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
