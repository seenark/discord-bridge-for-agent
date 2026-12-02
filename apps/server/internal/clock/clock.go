// Package clock is the only source of time and timers for Relay. Production
// code uses Real; tests use Fake and advance time by hand.
package clock

import (
	"sync/atomic"
	"time"
)

// Clock supplies the current time and one-shot timers. Debounce windows,
// lease expiry, session expiry and retention all go through it.
type Clock interface {
	Now() time.Time
	// AfterFunc runs f in its own goroutine (Real) or synchronously inside
	// Advance (Fake) once d has elapsed.
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is a stoppable, resettable one-shot timer.
type Timer interface {
	// Stop prevents the timer from firing. It reports whether the call
	// stopped a pending timer.
	Stop() bool
	// Reset reschedules the timer to fire d from now. It reports whether the
	// timer was still pending.
	Reset(d time.Duration) bool
}

// Real is the wall clock.
type Real struct{}

func (Real) Now() time.Time { return time.Now() }

func (Real) AfterFunc(d time.Duration, f func()) Timer {
	return time.AfterFunc(d, f)
}

// Every calls f each interval until the returned stop function is called.
// The next tick is scheduled after f returns, so ticks never overlap.
func Every(c Clock, interval time.Duration, f func()) (stop func()) {
	var stopped atomic.Bool
	var timer Timer
	timer = c.AfterFunc(interval, func() {
		if stopped.Load() {
			return
		}
		f()
		if !stopped.Load() {
			timer.Reset(interval)
		}
	})
	return func() {
		stopped.Store(true)
		timer.Stop()
	}
}
