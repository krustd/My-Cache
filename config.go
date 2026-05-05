package main

import "strings"

const (
	defaultAddr = ":8080"
	shardCount  = 256
	maxBodySize = 64 << 20
)

var nodeConfig = struct {
	Addr  string
	Self  string
	Peers []string
}{
	Addr:  defaultAddr,
	Self:  "http://127.0.0.1:8080",
	Peers: nil,
}

func defaultPublicURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	return "http://" + addr
}
