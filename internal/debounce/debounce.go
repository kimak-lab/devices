// Package debounce coalesces bursts of triggers into a single function call, so
// that a storm of D-Bus signals or uevents causes only one state refresh.
package debounce

import (
	"sync"
	"time"
)

// maxWait limits how long a steady stream of triggers can postpone the call.
// Without it, a Bluetooth scan in a busy place would never refresh the state.
const maxWait = time.Second

// Debouncer delays a function call until triggers stop arriving, or until
// maxWait has passed since the first of them.
type Debouncer struct {
	delay time.Duration
	fn    func()

	// running keeps calls from overlapping, so that a slow one cannot publish
	// an older state after a newer one. It holds one value during a call.
	running chan struct{}

	mu    sync.Mutex
	timer *time.Timer // Nil if no call is pending.
	first time.Time   // When the pending call was first triggered.
	seq   uint64      // Identifies the pending call.
}

// New returns a Debouncer that calls fn once delay has passed since the last
// Trigger.
func New(delay time.Duration, fn func()) *Debouncer {
	return &Debouncer{delay: delay, fn: fn, running: make(chan struct{}, 1)}
}

// Trigger schedules the function call. It postpones a call already pending, but
// not beyond maxWait.
func (d *Debouncer) Trigger() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.timer == nil {
		d.first = now
	} else {
		d.timer.Stop()
	}
	wait := max(0, min(d.delay, d.first.Add(maxWait).Sub(now)))
	d.seq++
	seq := d.seq
	d.timer = time.AfterFunc(wait, func() { d.fire(seq) })
}

// fire runs the call with the given number, unless it was replaced or stopped
// just as its timer expired.
func (d *Debouncer) fire(seq uint64) {
	d.mu.Lock()
	current := d.timer != nil && d.seq == seq
	if current {
		d.timer = nil
	}
	d.mu.Unlock()
	if !current {
		return
	}
	d.running <- struct{}{}
	defer func() { <-d.running }()
	d.fn()
}

// Stop cancels the pending call, if any.
func (d *Debouncer) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}
