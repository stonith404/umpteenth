// Package connshare bounds how many connections one address holds open, so a single sandbox can't take them all
package connshare

import (
	"net"
	"sync"
)

// Shares counts the open connections of each source address
type Shares struct {
	max   int
	mu    sync.Mutex
	conns map[string]int
}

func New(maxPerSource int) *Shares {
	return &Shares{max: maxPerSource, conns: map[string]int{}}
}

// Acquire reserves a connection for the address conn comes from, returning false when that address already holds its share
// The caller calls release once when the connection is over
func (s *Shares) Acquire(conn net.Conn) (release func(), ok bool) {
	source := conn.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(source); err == nil {
		source = host
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns[source] >= s.max {
		return nil, false
	}
	s.conns[source]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.conns[source]--
		// A source without connections is forgotten, so the map only tracks sandboxes that are connected
		if s.conns[source] == 0 {
			delete(s.conns, source)
		}
	}, true
}
