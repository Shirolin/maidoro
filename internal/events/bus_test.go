package events

import (
	"testing"
	"time"
)

func TestPublishFiltersByType(t *testing.T) {
	bus := NewBus()
	defer bus.Close()

	ch, cancel := bus.Subscribe("focus-only", FocusStarted)
	defer cancel()

	bus.Publish(Event{Type: BreakStarted})
	bus.Publish(Event{Type: FocusStarted, ID: "evt-keep"})

	select {
	case ev := <-ch:
		if ev.Type != FocusStarted || ev.ID != "evt-keep" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for filtered event")
	}

	select {
	case ev := <-ch:
		t.Fatalf("unexpected extra event: %+v", ev)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSlowSubscriberDoesNotBlockPublish(t *testing.T) {
	bus := NewBus()
	defer bus.Close()

	_, cancel := bus.Subscribe("slow")
	defer cancel()

	done := make(chan struct{})
	go func() {
		for i := 0; i < subscriberBuffer+8; i++ {
			bus.Publish(Event{Type: TimerPaused})
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish blocked on a full subscriber")
	}
	if bus.Dropped() == 0 {
		t.Fatal("expected dropped deliveries for a full subscriber")
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	bus := NewBus()
	defer bus.Close()

	ch, cancel := bus.Subscribe("once")
	cancel()

	bus.Publish(Event{Type: FocusStarted})
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("received event after unsubscribe")
		}
	case <-time.After(20 * time.Millisecond):
		t.Fatal("channel should be closed after unsubscribe")
	}
}
