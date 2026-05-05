package main

import (
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
)

type hashRing struct {
	replicas int
	keys     []uint32
	nodes    map[uint32]string
	unique   []string
}

func newHashRing(nodes ...string) *hashRing {
	r := &hashRing{
		replicas: 64,
		nodes:    make(map[uint32]string),
	}
	seen := make(map[string]struct{})
	for _, node := range nodes {
		node = strings.TrimRight(strings.TrimSpace(node), "/")
		if node == "" {
			continue
		}
		if _, ok := seen[node]; ok {
			continue
		}
		seen[node] = struct{}{}
		r.unique = append(r.unique, node)
		for i := 0; i < r.replicas; i++ {
			key := hashString(node + "#" + strconv.Itoa(i))
			r.keys = append(r.keys, key)
			r.nodes[key] = node
		}
	}
	sort.Slice(r.keys, func(i, j int) bool { return r.keys[i] < r.keys[j] })
	sort.Strings(r.unique)
	return r
}

func (r *hashRing) Owner(key string) string {
	if len(r.keys) == 0 {
		return ""
	}
	h := hashString(key)
	idx := sort.Search(len(r.keys), func(i int) bool { return r.keys[i] >= h })
	if idx == len(r.keys) {
		idx = 0
	}
	return r.nodes[r.keys[idx]]
}

func (r *hashRing) Nodes() []string {
	return append([]string(nil), r.unique...)
}

func hashString(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}
