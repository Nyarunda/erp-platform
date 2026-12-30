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

	maxPostings      = 30
	maxBatchPostings = 1000
	postingPeriod    = time.Minute
)

// limit counts the tries of each network address or user, and starts again every period.
type limit struct {
	most   int
	period time.Duration
	mu     sync.Mutex
	since  time.Time
	counts map[string]int
	now    func() time.Time
}

func newLimit(most int, period time.Duration) *limit {
	return &limit{most: most, period: period, counts: map[string]int{}, now: time.Now}
}

// start counts the try before it is checked, so that tries sent together are limited too.
func (l *limit) start(who string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); now.Sub(l.since) > l.period {
		l.since = now
		clear(l.counts)
	}
	if l.counts[who] >= l.most {
		return false
	}
	l.counts[who]++
	return true
}

func (l *limit) succeeded(who string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.counts[who] > 0 {
		l.counts[who]--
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
