// Package hub fans server-sent events out to every connected browser.
package hub

import "sync"

// DefaultBuffer is how many messages a subscriber can fall behind before its
// oldest messages are dropped.
const DefaultBuffer = 64

// Message is one server-sent event.
type Message struct {
	Event string // SSE event name
	Data  []byte // JSON payload, written as the SSE data line
}

// Subscriber receives messages on C until it unsubscribes or the hub closes.
type Subscriber struct {
	C       chan Message
	mu      sync.Mutex
	dropped int
}

// Dropped reports how many messages were dropped because the subscriber was slow.
func (s *Subscriber) Dropped() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

// Hub broadcasts messages to all subscribers. A slow subscriber loses its
// oldest messages instead of holding up the others.
type Hub struct {
	mu     sync.Mutex
	subs   map[*Subscriber]struct{}
	buffer int
	closed bool
}

func New(buffer int) *Hub {
	if buffer <= 0 {
		buffer = DefaultBuffer
	}
	return &Hub{subs: make(map[*Subscriber]struct{}), buffer: buffer}
}

// Subscribe registers a new subscriber. After Close it returns a subscriber
// whose channel is already closed.
func (h *Hub) Subscribe() *Subscriber {
	s := &Subscriber{C: make(chan Message, h.buffer)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(s.C)
		return s
	}
	h.subs[s] = struct{}{}
	return s
}

// Unsubscribe removes a subscriber and closes its channel.
func (h *Hub) Unsubscribe(s *Subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[s]; ok {
		delete(h.subs, s)
		close(s.C)
	}
}

// Publish sends m to every subscriber without blocking.
func (h *Hub) Publish(m Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.C <- m:
			continue
		default:
		}
		// Full: drop the oldest message to make room for the newest.
		select {
		case <-s.C:
			s.mu.Lock()
			s.dropped++
			s.mu.Unlock()
		default:
		}
		select {
		case s.C <- m:
		default:
		}
	}
}

// Count returns the number of current subscribers.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close closes every subscriber channel, ending their streams.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for s := range h.subs {
		close(s.C)
		delete(h.subs, s)
	}
}
