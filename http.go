package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	storedResponse = []byte(`{"status":"stored"}` + "\n")
	okResponse     = []byte(`{"status":"ok"}` + "\n")
)

type server struct {
	store *store
	ring  *hashRing
	self  string
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		writeBytes(w, http.StatusOK, "application/json", okResponse)
	case r.URL.Path == "/stats":
		writeStats(w, s.store.Len())
	case strings.HasPrefix(r.URL.Path, "/cache/"):
		s.handleCache(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) handleCache(w http.ResponseWriter, r *http.Request) {
	key, withTTL, ok := parseCachePath(r.URL.Path)
	if !ok {
		http.Error(w, "path must be /cache/{key} or /cache/{key}/ttl", http.StatusBadRequest)
		return
	}
	if s.forwardIfNeeded(w, r, key) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		if withTTL {
			http.NotFound(w, r)
			return
		}
		value, ok := s.store.getView(key)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(value)
	case http.MethodPost:
		s.handlePost(w, r, key, withTTL)
	case http.MethodPut:
		http.Error(w, "use POST /cache/{key} or POST /cache/{key}/ttl", http.StatusMethodNotAllowed)
	case http.MethodDelete:
		if withTTL {
			http.NotFound(w, r)
			return
		}
		if s.store.Delete(key) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *server) handlePost(w http.ResponseWriter, r *http.Request, key string, withTTL bool) {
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
	s.store.SetOwned(key, body, ttl)
	writeBytes(w, http.StatusOK, "application/json", storedResponse)
}

func (s *server) forwardIfNeeded(w http.ResponseWriter, r *http.Request, key string) bool {
	if r.Header.Get("X-Cache-Internal") == "1" {
		return false
	}
	owner := s.ring.Owner(key)
	if owner == "" || owner == s.self {
		return false
	}

	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBodySize))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return true
	}
	defer r.Body.Close()

	target, err := url.JoinPath(owner, r.URL.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return true
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return true
	}
	req.Header = r.Header.Clone()
	req.Header.Set("X-Cache-Internal", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return true
	}
	defer resp.Body.Close()

	for name, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
	return true
}

func parseCachePath(path string) (key string, withTTL bool, ok bool) {
	const prefix = "/cache/"
	if !strings.HasPrefix(path, prefix) || len(path) == len(prefix) {
		return "", false, false
	}
	rest := path[len(prefix):]
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		key = rest
	} else {
		key = rest[:slash]
		withTTL = rest[slash+1:] == "ttl"
		if !withTTL {
			return "", false, false
		}
	}
	if key == "" {
		return "", false, false
	}
	if !strings.ContainsAny(key, "%+") {
		return key, withTTL, true
	}
	unescaped, err := url.PathUnescape(key)
	if err != nil || unescaped == "" || strings.Contains(unescaped, "/") {
		return "", false, false
	}
	return unescaped, withTTL, true
}

func ttlFromRequest(r *http.Request) (time.Duration, error) {
	raw := r.URL.Query().Get("ttl")
	if raw == "" {
		raw = r.Header.Get("X-TTL")
	}
	if raw == "" || raw == "0" {
		return 0, nil
	}

	ttl, err := time.ParseDuration(raw)
	if err == nil {
		if ttl < 0 {
			return 0, errors.New("ttl must be non-negative")
		}
		return ttl, nil
	}

	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid ttl %q; use Go duration like 5s or integer seconds", raw)
	}
	if seconds < 0 {
		return 0, errors.New("ttl must be non-negative")
	}
	return time.Duration(seconds) * time.Second, nil
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBodySize))
}

func writeBytes(w http.ResponseWriter, status int, contentType string, value []byte) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(value)
}

func writeStats(w http.ResponseWriter, keys int64) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, `{"keys":%d}`+"\n", keys)
}
