// Package shares bounds how much of something one holder has at once, so a single sandbox or person can't take it all
package shares

import (
	"net"
	"sync"
)

// Shares counts what each holder has in use
type Shares struct {
	max  int
	mu   sync.Mutex
	used map[string]int
}

func New(maxPerHolder int) *Shares {
	return &Shares{max: maxPerHolder, used: map[string]int{}}
}

// Acquire reserves one unit for the holder, returning false when it already has its share
// The caller calls release once it is done with the unit
func (s *Shares) Acquire(holder string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used[holder] >= s.max {
		return nil, false
	}
	s.used[holder]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.used[holder]--
		// A holder without anything in use is forgotten, so the map doesn't grow with everyone who ever held something
		if s.used[holder] == 0 {
			delete(s.used, holder)
		}
	}, true
}

// Source is the holder of a connection, which is the address it comes from without the port
func Source(conn net.Conn) string {
	source := conn.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(source); err == nil {
		return host
	}
	return source
}
