// SPDX-License-Identifier: MIT

package fibervisor

import (
	"strconv"
	"time"
)

// Grace returns the stop grace fv gives this attempt, from FV_GRACE_MS as Read found it, and true. fv's door sets
// FV_GRACE_MS for every leaf (door.rs::leaf_grace in the mx repository), so it is false when the process is not under
// fv, under an fv older than mx 335936bd (21 Nov 2026), or when the variable holds text that is not fv's. A grace of 0
// means fv kills immediately after the stop signal. While it is false the grace is unknown, not zero.
//
// FV_GRACE_MS is read as fv writes it: ASCII decimal digits, at least one, with no sign, space or unit, a number of
// milliseconds that a time.Duration holds. Any other text, such as -5, +5 or 4s, gives 0 and false, never a guess.
func (s Supervision) Grace() (time.Duration, bool) {
	return s.grace.d, s.grace.known
}

// The two bounds of DrainFor, in the rule that mx's `mx new` template states as drainFor.
const (
	drainMargin = 500 * time.Millisecond // what a drain leaves of fv's grace before fv's kill
	drainFloor  = 100 * time.Millisecond // the shortest drain a known grace gets
)

// DrainFor returns how long a service that wants to drain for want should drain, so that fv's kill never lands in the
// middle of the drain: pass it as server.StartConfig.GracefulTimeout. A drain that ends first lets the service report
// a forced stop itself, as exit 2, where fv would otherwise record a SIGKILL.
//
// With the grace unknown (Grace reports false), DrainFor returns want as given, with the meaning want has in
// StartConfig: 0 is 10 s. With the grace known, it returns the grace less 500 ms, and never less than 100 ms, or
// want when that is shorter: a positive want is never lengthened. Under a known grace it never returns 0 or less: a
// zero GracefulTimeout means 10 s, which is past fv's kill, and a negative one stops nothing, so a want of 0 or less
// is read as no want and gets the grace less 500 ms.
//
// A grace of 600 ms or less gives a want of 100 ms or more a drain of 100 ms: fv's default grace of 500 ms leaves
// the drain 398 ms of margin. At a grace of about 100 ms or less fv's kill comes first, and the service's exit 2 is
// never reported.
func (s Supervision) DrainFor(want time.Duration) time.Duration {
	if !s.grace.known {
		return want
	}
	room := max(s.grace.d-drainMargin, drainFloor)
	if want > 0 {
		return min(want, room)
	}
	return room
}

// stopGrace is the grace Read found: known is false when FV_GRACE_MS was unset or not fv's text, and then d is 0.
type stopGrace struct {
	d     time.Duration
	known bool
}

// graceOf returns the grace text names in milliseconds, unknown when text is not decimal digits or names more
// milliseconds than a time.Duration holds.
func graceOf(text string) stopGrace {
	if text == "" {
		return stopGrace{}
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return stopGrace{}
		}
	}
	ms, err := strconv.ParseInt(text, 10, 64)
	// A value a Duration cannot hold is not guessed; fv's MAX_GRACE (24h) is far below it.
	if err != nil || ms > int64(time.Duration(1<<63-1)/time.Millisecond) {
		return stopGrace{}
	}
	return stopGrace{d: time.Duration(ms) * time.Millisecond, known: true}
}
