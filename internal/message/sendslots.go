package message

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/ratelimit"
)

// DefaultMaxConcurrentSends is how many sends reach WhatsApp at once when nothing configures it.
const DefaultMaxConcurrentSends = 4

// BusyRetry is the Retry-After a send or media fetch refused by a full pool carries.
const BusyRetry = 5 * time.Second

// SendSlots bounds the sends one process admits: n reach WhatsApp at once, 2n are in flight counting the body read, and one org holds at most half.
type SendSlots struct {
	mu       sync.Mutex
	inFlight chan struct{}
	global   chan struct{}
	perOrg   int
	orgs     map[uuid.UUID]int
}

// NewSendSlots builds the pool for n concurrent sends; n below 1 means 1.
func NewSendSlots(n int) *SendSlots {
	n = max(1, n)
	return &SendSlots{inFlight: make(chan struct{}, 2*n), global: make(chan struct{}, n), perOrg: max(1, n/2), orgs: map[uuid.UUID]int{}}
}

// Org takes one of the org's in-flight slots. SECURITY: an org at its share, or a process at its in-flight cap, is refused at once, so slow uploads cannot hold every slot or exhaust memory.
func (s *SendSlots) Org(orgID uuid.UUID) (func(), error) {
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

// Send takes one of the slots that reach WhatsApp. SECURITY: taken only after the body is read, and refused at once when full, so waiting sends cannot pile up.
func (s *SendSlots) Send() (func(), error) {
	select {
	case s.global <- struct{}{}:
		return func() { <-s.global }, nil
	default:
		return nil, busySend()
	}
}

func busySend() error {
	return &ratelimit.LimitedError{Rule: "message-send", RetryAfter: BusyRetry}
}
