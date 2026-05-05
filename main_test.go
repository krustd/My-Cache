package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStoreSetGetDelete(t *testing.T) {
	s := newStore()

	s.Set("name", []byte("cache"), 0)
	value, ok := s.Get("name")
	if !ok {
		t.Fatal("expected key to exist")
	}
	if string(value) != "cache" {
		t.Fatalf("expected cache, got %q", string(value))
	}

	if !s.Delete("name") {
		t.Fatal("expected delete to return true")
	}
	if _, ok := s.Get("name"); ok {
		t.Fatal("expected key to be absent after delete")
	}
}

func TestStoreTTLExpires(t *testing.T) {
	s := newStore()

	s.Set("short", []byte("lived"), 20*time.Millisecond)
	if _, ok := s.Get("short"); !ok {
		t.Fatal("expected key before ttl")
	}

	time.Sleep(40 * time.Millisecond)
	if _, ok := s.Get("short"); ok {
		t.Fatal("expected key to expire")
	}
}

func TestHTTPPostVariants(t *testing.T) {
	cache := newStore()
	srv := httptest.NewServer(&server{
		store: cache,
		ring:  newHashRing("http://example.test"),
		self:  "http://example.test",
	})
	defer srv.Close()

	post(t, srv.URL+"/cache/plain", "forever")
	assertGet(t, srv.URL+"/cache/plain", "forever")

	post(t, srv.URL+"/cache/temp/ttl?ttl=20ms", "soon")
	assertGet(t, srv.URL+"/cache/temp", "soon")

	time.Sleep(40 * time.Millisecond)
	resp, err := http.Get(srv.URL + "/cache/temp")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after ttl, got %d", resp.StatusCode)
	}
}

func post(t *testing.T, url, body string) {
	t.Helper()
	resp, err := http.Post(url, "application/octet-stream", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, data)
	}
}

func assertGet(t *testing.T, url, expected string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != expected {
		t.Fatalf("expected %q, got %q", expected, string(data))
	}
}
