// Package debounce menggabungkan rentetan pemicu yang berdekatan menjadi satu
// pemanggilan fungsi. Dipakai agar badai sinyal D-Bus/uevent tidak memicu
// pembacaan ulang state berkali-kali.
package debounce

import (
	"sync"
	"time"
)

type Debouncer struct {
	mu    sync.Mutex
	delay time.Duration
	fn    func()
	timer *time.Timer
}

func New(delay time.Duration, fn func()) *Debouncer {
	return &Debouncer{delay: delay, fn: fn}
}

// Trigger menjadwalkan fn untuk dijalankan setelah delay. Pemicu baru sebelum
// delay habis akan memundurkan jadwalnya.
func (d *Debouncer) Trigger() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(d.delay, d.fn)
}

func (d *Debouncer) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
	}
}
