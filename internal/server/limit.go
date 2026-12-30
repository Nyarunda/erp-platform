package server

import (
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	maxWrong    = 50
	wrongPeriod = 5 * time.Minute
)

// addressLimit counts wrong tries from each network address and starts again every period.
type addressLimit struct {
	mu     sync.Mutex
	since  time.Time
	counts map[string]int
	now    func() time.Time
}

func newAddressLimit() *addressLimit {
	return &addressLimit{counts: map[string]int{}, now: time.Now}
}

// start counts the try before it is checked, so that tries sent together are limited too.
func (l *addressLimit) start(address string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); now.Sub(l.since) > wrongPeriod {
		l.since = now
		clear(l.counts)
	}
	if l.counts[address] >= maxWrong {
		return false
	}
	l.counts[address]++
	return true
}

func (l *addressLimit) succeeded(address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.counts[address] > 0 {
		l.counts[address]--
	}
}

// networkAddress groups IPv6 by /64, because one customer usually holds that whole range.
func networkAddress(r *http.Request) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	address := remote.Addr().Unmap()
	if address.Is6() {
		if network, err := address.Prefix(64); err == nil {
			return network.String()
		}
	}
	return address.String()
}
