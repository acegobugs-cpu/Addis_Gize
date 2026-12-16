package services

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"app/internal/domain/entities"
)

func TestLiveSessionService_SubscribeAndBroadcast(t *testing.T) {
	svc := NewLiveSessionService(nil, nil)

	ch1, unsub1 := svc.Subscribe()
	ch2, unsub2 := svc.Subscribe()
	defer unsub2()

	evt := entities.LiveEvent{
		Type:    entities.LiveEventSessionStarted,
		Payload: json.RawMessage(`{"id":"11111111-1111-1111-1111-111111111111"}`),
	}

	svc.broadcast(evt)

	for i, ch := range []<-chan entities.LiveEvent{ch1, ch2} {
		select {
		case got := <-ch:
			if got.Type != evt.Type || string(got.Payload) != string(evt.Payload) {
				t.Fatalf("subscriber %d got %+v, want %+v", i, got, evt)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d timed out waiting for event", i)
		}
	}

	// Unsubscribe must be idempotent and close the channel.
	unsub1()
	unsub1()

	if _, open := <-ch1; open {
		t.Fatal("expected ch1 to be closed after unsubscribe")
	}

	// Broadcasting after unsub1 should still deliver to ch2 without panicking.
	evt2 := entities.LiveEvent{
		Type:    entities.LiveEventSessionEnded,
		Payload: json.RawMessage(`{"id":"11111111-1111-1111-1111-111111111111"}`),
	}
	svc.broadcast(evt2)

	select {
	case got := <-ch2:
		if got.Type != evt2.Type {
			t.Fatalf("subscriber 2 got %q, want %q", got.Type, evt2.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("subscriber 2 timed out waiting for second event")
	}
}

func TestLiveSessionService_BroadcastDropsSlowClientWithoutBlocking(t *testing.T) {
	svc := NewLiveSessionService(nil, nil)

	slowCh, unsubSlow := svc.Subscribe()
	defer unsubSlow()
	fastCh, unsubFast := svc.Subscribe()
	defer unsubFast()

	// Fill slowCh buffer (capacity 32) plus one more to trigger drop.
	for i := 0; i < 40; i++ {
		svc.broadcast(entities.LiveEvent{
			Type:    entities.LiveEventSessionStarted,
			Payload: json.RawMessage(`{"seq":1}`),
		})
	}

	if len(slowCh) != 32 {
		t.Fatalf("expected slowCh buffer to cap at 32, got %d", len(slowCh))
	}
	if len(fastCh) != 32 {
		t.Fatalf("expected fastCh buffer to also receive 32 events, got %d", len(fastCh))
	}
}

func TestLiveSessionService_ConcurrentSubscribeUnsubscribe(t *testing.T) {
	svc := NewLiveSessionService(nil, nil)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, unsub := svc.Subscribe()
			svc.broadcast(entities.LiveEvent{
				Type:    entities.LiveEventSessionEnded,
				Payload: json.RawMessage(`{"id":"test"}`),
			})
			unsub()
		}()
	}
	wg.Wait()

	svc.mu.RLock()
	remaining := len(svc.clients)
	svc.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("expected 0 remaining clients, got %d", remaining)
	}
}
