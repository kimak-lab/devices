package debounce

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const delay = 100 * time.Millisecond

func TestBurstCallsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		d := New(delay, func() { calls.Add(1) })
		for range 5 {
			d.Trigger()
			time.Sleep(delay / 2)
		}
		if n := calls.Load(); n != 0 {
			t.Fatalf("called %d times during the burst", n)
		}
		time.Sleep(10 * maxWait)
		if n := calls.Load(); n != 1 {
			t.Fatalf("called %d times, want 1", n)
		}
	})
}

func TestSteadyTriggersStillCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		d := New(delay, func() { calls.Add(1) })
		for start := time.Now(); time.Since(start) < 5*maxWait; time.Sleep(delay / 2) {
			d.Trigger()
		}
		if n := calls.Load(); n < 4 || n > 5 {
			t.Fatalf("called %d times in 5 × maxWait, want about one per maxWait", n)
		}
		d.Stop()
	})
}

func TestStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		d := New(delay, func() { calls.Add(1) })
		d.Stop() // Nothing pending.
		d.Trigger()
		d.Stop()
		time.Sleep(10 * maxWait)
		if n := calls.Load(); n != 0 {
			t.Fatalf("called %d times after Stop", n)
		}
		d.Trigger()
		time.Sleep(10 * maxWait)
		if n := calls.Load(); n != 1 {
			t.Fatalf("called %d times after a new trigger, want 1", n)
		}
	})
}

func TestCallsDoNotOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var active, calls atomic.Int32
		d := New(delay, func() {
			if active.Add(1) > 1 {
				t.Error("two calls ran at once")
			}
			time.Sleep(5 * delay)
			active.Add(-1)
			calls.Add(1)
		})
		d.Trigger()
		time.Sleep(2 * delay)
		d.Trigger() // While the first call is running.
		time.Sleep(20 * delay)
		if n := calls.Load(); n != 2 {
			t.Fatalf("called %d times, want 2", n)
		}
	})
}
