package hub

import (
	"testing"
	"time"
)

func TestPublishReachesEverySubscriberAndKeepsNewest(t *testing.T) {
	hub := New[int]()
	a, b := hub.Subscribe(1), hub.Subscribe(1)

	hub.Publish(1)
	hub.Publish(2)

	if gotA, gotB := <-a, <-b; gotA != 2 || gotB != 2 {
		t.Fatalf("want both subscribers to get 2, got %d and %d", gotA, gotB)
	}
}

func TestPublishDoesNotBlockWhileSubscriberDrains(t *testing.T) {
	hub := New[int]()
	ch := hub.Subscribe(1)
	done := make(chan struct{})

	go func() {
		for range ch {
		}
	}()
	go func() {
		for i := range 2_000_000 {
			hub.Publish(i)
		}
		close(done)
	}()

	select {
	case <-done:
		hub.Unsubscribe(ch)
	case <-time.After(20 * time.Second):
		t.Fatal("Publish blocked")
	}
}
