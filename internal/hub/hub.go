package hub

import "sync"

type Hub[T any] struct {
	subscribers map[chan T]struct{}
	lock        sync.RWMutex
}

func New[T any]() *Hub[T] {
	return &Hub[T]{
		subscribers: make(map[chan T]struct{}),
	}
}

func (h *Hub[T]) Subscribe(buffer int) chan T {
	ch := make(chan T, buffer)
	h.lock.Lock()
	h.subscribers[ch] = struct{}{}
	h.lock.Unlock()
	return ch
}

func (h *Hub[T]) Unsubscribe(ch chan T) {
	h.lock.Lock()
	delete(h.subscribers, ch)
	close(ch)
	h.lock.Unlock()
}

func (h *Hub[T]) Publish(msg T) {
	h.lock.RLock()
	defer h.lock.RUnlock()
	for ch := range h.subscribers {
		select {
		case ch <- msg:
		default:
			// Full: drop the oldest. Never block, the subscriber may drain ch meanwhile.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- msg:
			default:
			}
		}
	}
}
