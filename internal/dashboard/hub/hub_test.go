package hub

import "testing"

func TestPublishFansOut(t *testing.T) {
	h := New(4)
	a, b := h.Subscribe(), h.Subscribe()
	h.Publish(Message{Event: "badpod", Data: []byte(`1`)})

	for name, s := range map[string]*Subscriber{"a": a, "b": b} {
		select {
		case m := <-s.C:
			if m.Event != "badpod" || string(m.Data) != "1" {
				t.Fatalf("%s got %+v", name, m)
			}
		default:
			t.Fatalf("%s got nothing", name)
		}
	}
}

func TestSlowSubscriberDropsOldest(t *testing.T) {
	h := New(2)
	slow, fast := h.Subscribe(), h.Subscribe()
	for _, d := range []string{"1", "2", "3"} {
		h.Publish(Message{Event: "e", Data: []byte(d)})
		<-fast.C // fast keeps up
	}

	got := []string{string((<-slow.C).Data), string((<-slow.C).Data)}
	if got[0] != "2" || got[1] != "3" {
		t.Fatalf("slow subscriber got %v, want [2 3]", got)
	}
	if slow.Dropped() != 1 {
		t.Fatalf("dropped = %d, want 1", slow.Dropped())
	}
	if fast.Dropped() != 0 {
		t.Fatalf("fast subscriber dropped %d", fast.Dropped())
	}
}

func TestUnsubscribeAndClose(t *testing.T) {
	h := New(1)
	a, b := h.Subscribe(), h.Subscribe()
	h.Unsubscribe(a)
	if _, ok := <-a.C; ok {
		t.Fatal("unsubscribed channel should be closed")
	}
	h.Unsubscribe(a) // second call is harmless
	if h.Count() != 1 {
		t.Fatalf("count = %d, want 1", h.Count())
	}

	h.Close()
	if _, ok := <-b.C; ok {
		t.Fatal("Close should close remaining channels")
	}
	h.Publish(Message{Event: "after-close"}) // must not panic
	if _, ok := <-h.Subscribe().C; ok {
		t.Fatal("subscribe after Close should return a closed channel")
	}
}
