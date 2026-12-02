package dataplane

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/ratelimit"
)

const sendBusyRetry = time.Second

type sendSlots struct {
	mu       sync.Mutex
	inFlight chan struct{}
	global   chan struct{}
	perOrg   int
	orgs     map[uuid.UUID]int
}

func newSendSlots(n int) *sendSlots {
	n = max(1, n)
	return &sendSlots{inFlight: make(chan struct{}, 2*n), global: make(chan struct{}, n), perOrg: max(1, n/2), orgs: map[uuid.UUID]int{}}
}

// SECURITY: an org at its share, or a process at its in-flight cap, is refused at once, so slow uploads cannot hold every slot or exhaust memory.
func (s *sendSlots) org(orgID uuid.UUID) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgs[orgID] >= s.perOrg {
		return nil, busySend()
	}
	select {
	case s.inFlight <- struct{}{}:
	default:
		return nil, busySend()
	}
	s.orgs[orgID]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.orgs[orgID]--
		if s.orgs[orgID] == 0 {
			delete(s.orgs, orgID)
		}
		<-s.inFlight
	}, nil
}

// SECURITY: taken only after the body is read, and refused at once when full, so waiting sends cannot pile up.
func (s *sendSlots) send() (func(), error) {
	select {
	case s.global <- struct{}{}:
		return func() { <-s.global }, nil
	default:
		return nil, busySend()
	}
}

func busySend() error {
	return &ratelimit.LimitedError{Rule: "message-send", RetryAfter: sendBusyRetry}
}
