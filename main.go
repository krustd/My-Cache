package main

import (
	"log"
	"net/http"
	"strings"
)

func main() {
	cache := newStore()
	stop := make(chan struct{})
	cache.startJanitor(stop)
	defer close(stop)

	cfg := nodeConfig
	if cfg.Self == "" {
		cfg.Self = defaultPublicURL(cfg.Addr)
	}
	nodes := append(cfg.Peers, cfg.Self)
	ring := newHashRing(nodes...)

	log.Printf("my-cache listening on %s", cfg.Addr)
	log.Printf("self=%s nodes=%s", cfg.Self, strings.Join(ring.Nodes(), ","))
	log.Fatal(http.ListenAndServe(cfg.Addr, &server{store: cache, ring: ring, self: cfg.Self}))
}
