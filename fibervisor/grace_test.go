// SPDX-License-Identifier: MIT

package fibervisor_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"code.jonnify.com/mx-echo/v7/fibervisor"
)

// setGrace puts FV_GRACE_MS in the environment for the rest of the test, or unsets it when set is false.
func setGrace(t *testing.T, value string, set bool) {
	t.Helper()
	t.Setenv("FV_GRACE_MS", value)
	if !set {
		if err := os.Unsetenv("FV_GRACE_MS"); err != nil {
			t.Fatal(err)
		}
	}
}

// checkGrace returns an error unless d and ok are what Grace owes: want and true when the grace is known, 0 among
// them, else 0 and false, the grace unknown rather than guessed.
func checkGrace(want time.Duration, known bool, d time.Duration, ok bool) error {
	if !known {
		want = 0
	}
	if ok != known || d != want {
		return fmt.Errorf("Grace() = %v, %v, want %v, %v", d, ok, want, known)
	}
	return nil
}

func TestGrace(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  time.Duration
		known bool
	}{
		{"fv's default grace", "500", true, 500 * time.Millisecond, true},
		{"the row's grace", "4000", true, 4 * time.Second, true},
		{"one millisecond", "1", true, time.Millisecond, true},
		{"zero: fv kills right after the stop signal", "0", true, 0, true},
		{"a leading zero, still decimal digits", "0400", true, 400 * time.Millisecond, true},
		{"the largest a Duration holds", "9223372036854", true, 9223372036854 * time.Millisecond, true},

		{"unset: not under fv", "", false, 0, false},
		{"set and empty", "", true, 0, false},
		{"negative", "-5", true, 0, false},
		{"a sign", "+5", true, 0, false},
		{"a duration's text", "4s", true, 0, false},
		{"a leading space", " 4000", true, 0, false},
		{"a trailing newline", "4000\n", true, 0, false},
		{"a fraction", "1.5", true, 0, false},
		{"more than a Duration holds", "9223372036855", true, 0, false},
		{"more than an int64", "99999999999999999999", true, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			leaf(fvTrace, fvAttempt).set(t)
			setGrace(t, tt.value, tt.set)
			s, ok := fibervisor.Read()
			if !ok {
				t.Fatalf("Read() = %+v, false under fv's leaf environment", s)
			}
			d, ok := s.Grace()
			if err := checkGrace(tt.want, tt.known, d, ok); err != nil {
				t.Errorf("%v, with FV_GRACE_MS=%q set=%v", err, tt.value, tt.set)
			}
		})
	}
}

func TestGraceNotSupervised(t *testing.T) {
	env{}.set(t)
	setGrace(t, "4000", true)
	s, ok := fibervisor.Read()
	if ok {
		t.Fatalf("Read() = %+v, true with no fv attempt", s)
	}
	d, ok := s.Grace()
	if err := checkGrace(0, false, d, ok); err != nil {
		t.Errorf("%v: a grace from a process fv does not hold", err)
	}
	d, ok = fvOwn.Grace()
	if err := checkGrace(0, false, d, ok); err != nil {
		t.Errorf("%v: a hand-built Supervision claims a grace", err)
	}
}

// TestGraceReadOnce holds the grace to the value Read found: a later change of the environment does not reach it.
func TestGraceReadOnce(t *testing.T) {
	leaf(fvTrace, fvAttempt).set(t)
	setGrace(t, "4000", true)
	s, _ := fibervisor.Read()
	setGrace(t, "", false)
	d, ok := s.Grace()
	if err := checkGrace(4*time.Second, true, d, ok); err != nil {
		t.Error(err)
	}
}

func TestGraceViolation(t *testing.T) {
	for _, bad := range []struct {
		name  string
		want  time.Duration
		known bool
		d     time.Duration
		ok    bool
	}{
		{"-5 read as a known grace", 0, false, -5 * time.Millisecond, true},
		{"-5 read as a known zero", 0, false, 0, true},
		{"fv's default guessed for an unset grace", 0, false, 500 * time.Millisecond, true},
		{"a value returned with false", 0, false, 4 * time.Second, false},
		{"a known zero reported unknown", 0, true, 0, false},
		{"a known zero read as fv's default", 0, true, 500 * time.Millisecond, true},
		{"seconds read for milliseconds", 4 * time.Second, true, 4000 * time.Second, true},
		{"a known grace reported unknown", 4 * time.Second, true, 0, false},
	} {
		if checkGrace(bad.want, bad.known, bad.d, bad.ok) == nil {
			t.Errorf("%s passed the check", bad.name)
		}
	}
}

// drainOf reads the supervision of an attempt whose environment holds FV_GRACE_MS as value, or holds none when set is
// false, and returns what DrainFor gives for want.
func drainOf(t *testing.T, value string, set bool, want time.Duration) time.Duration {
	t.Helper()
	leaf(fvTrace, fvAttempt).set(t)
	setGrace(t, value, set)
	s, ok := fibervisor.Read()
	if !ok {
		t.Fatalf("Read() = %+v, false under fv's leaf environment", s)
	}
	return s.DrainFor(want)
}

func TestDrainFor(t *testing.T) {
	const want = 3 * time.Second
	tests := []struct {
		name  string
		value string
		set   bool
		want  time.Duration
		drain time.Duration
	}{
		{"unset: the grace is unknown, the want stands", "", false, want, want},
		{"not fv's text: the grace is unknown, the want stands", "4s", true, want, want},
		{"4000 ms leaves room for the whole want", "4000", true, want, want},
		{"exactly the want and the margin", "3500", true, want, want},
		{"one millisecond short of the want and the margin", "3499", true, want, 2999 * time.Millisecond},
		{"1000 ms: the grace less the margin", "1000", true, want, 500 * time.Millisecond},
		{"600 ms: the grace less the margin is the floor", "600", true, want, 100 * time.Millisecond},
		{"599 ms: below the floor, the floor", "599", true, want, 100 * time.Millisecond},
		{"500 ms, fv's default: the floor", "500", true, want, 100 * time.Millisecond},
		{"100 ms: the floor", "100", true, want, 100 * time.Millisecond},
		{"0: fv kills at once, the floor", "0", true, want, 100 * time.Millisecond},
		{"a want of 0 is a want of nothing: the grace less the margin", "4000", true, 0, 3500 * time.Millisecond},
		{"a negative want is no want: the grace less the margin", "4000", true, -time.Nanosecond, 3500 * time.Millisecond},
		{"a want of 0 with a short grace: the floor", "500", true, 0, 100 * time.Millisecond},
		{"a short want is never lengthened to the floor", "400", true, 50 * time.Millisecond, 50 * time.Millisecond},
		{"a short want with a grace that holds it", "4000", true, 50 * time.Millisecond, 50 * time.Millisecond},
		{"a want of the floor's size under the floor's grace", "500", true, 100 * time.Millisecond, 100 * time.Millisecond},
		{"a want of 1 ns with a grace of 0", "0", true, time.Nanosecond, time.Nanosecond},
		{"unknown grace, a want of 0: as StartConfig reads it", "", false, 0, 0},
		{"unknown grace, a negative want: as given", "", false, -time.Nanosecond, -time.Nanosecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := drainOf(t, tt.value, tt.set, tt.want); got != tt.drain {
				t.Errorf("DrainFor(%v) = %v with FV_GRACE_MS=%q set=%v, want %v", tt.want, got, tt.value, tt.set, tt.drain)
			}
		})
	}
}

func TestDrainForNotSupervised(t *testing.T) {
	env{}.set(t)
	setGrace(t, "1000", true)
	s, _ := fibervisor.Read()
	if got := s.DrainFor(3 * time.Second); got != 3*time.Second {
		t.Errorf("DrainFor(3s) = %v with no fv attempt, want 3s: the grace is not known", got)
	}
	if got := fvOwn.DrainFor(3 * time.Second); got != 3*time.Second {
		t.Errorf("DrainFor(3s) = %v for a hand-built Supervision, want 3s", got)
	}
}

// checkDrain returns an error unless drain is what DrainFor owes a service that wants want when fv gives grace: a drain
// that ends before fv's kill by the margin, or the floor of 100 ms when the grace leaves less; the want itself when the
// grace holds it; never longer than a positive want; and never 0 or less under a known grace, where 0 means 10 s and a
// negative value stops nothing.
func checkDrain(grace time.Duration, known bool, want, drain time.Duration) error {
	if !known {
		if drain != want {
			return fmt.Errorf("DrainFor(%v) = %v with the grace unknown, want %v", want, drain, want)
		}
		return nil
	}
	if drain <= 0 {
		return fmt.Errorf("DrainFor(%v) = %v under a grace of %v: a drain of 0 or less is not a bound", want, drain, grace)
	}
	if want > 0 && drain > want {
		return fmt.Errorf("DrainFor(%v) = %v under a grace of %v: longer than the want", want, drain, grace)
	}
	if limit := max(grace-500*time.Millisecond, 100*time.Millisecond); drain > limit {
		return fmt.Errorf("DrainFor(%v) = %v under a grace of %v: past %v, where fv's kill lands mid-drain", want, drain, grace, limit)
	}
	if want > 0 && grace-500*time.Millisecond >= want && drain != want {
		return fmt.Errorf("DrainFor(%v) = %v under a grace of %v: shorter than the want, though the grace holds it", want, drain, grace)
	}
	return nil
}

// TestDrainForBound sweeps the graces and the wants around the rule's edges: every drain is bounded by checkDrain, whose
// invariants are that a drain ends before fv's kill, is never 0 or less under a known grace, and is never longer than a
// positive want.
func TestDrainForBound(t *testing.T) {
	wants := []time.Duration{-time.Second, -time.Nanosecond, 0, time.Nanosecond, 50 * time.Millisecond, time.Second,
		3 * time.Second, 10 * time.Second}
	for ms := 0; ms <= 12000; ms += 50 {
		for _, w := range wants {
			if err := checkDrain(time.Duration(ms)*time.Millisecond, true, w,
				drainOf(t, fmt.Sprint(ms), true, w)); err != nil {
				t.Error(err)
			}
		}
	}
	for _, w := range wants {
		if err := checkDrain(0, false, w, drainOf(t, "", false, w)); err != nil {
			t.Error(err)
		}
	}
}

func TestDrainForViolation(t *testing.T) {
	const grace = 4 * time.Second
	if err := checkDrain(grace, true, 3*time.Second, 3*time.Second); err != nil {
		t.Fatalf("the good drain does not pass: %v", err)
	}
	for _, bad := range []struct {
		name        string
		grace       time.Duration
		known       bool
		want, drain time.Duration
	}{
		{"the want past fv's kill", time.Second, true, 3 * time.Second, 3 * time.Second},
		{"the whole grace, with no margin", time.Second, true, 3 * time.Second, time.Second},
		{"a drain of 0, which StartConfig reads as 10 s", grace, true, 0, 0},
		{"a negative drain, which stops nothing", grace, true, -time.Nanosecond, -time.Nanosecond},
		{"longer than a positive want", grace, true, time.Second, 3 * time.Second},
		{"a short want lengthened to the floor", 400 * time.Millisecond, true, 50 * time.Millisecond, 100 * time.Millisecond},
		{"shorter than the want, though the grace holds it", grace, true, 3 * time.Second, time.Second},
		{"the grace guessed for an unknown grace", 0, false, 3 * time.Second, 500 * time.Millisecond},
		{"the want changed for an unknown grace", 0, false, 0, 100 * time.Millisecond},
	} {
		if checkDrain(bad.grace, bad.known, bad.want, bad.drain) == nil {
			t.Errorf("%s passed the check", bad.name)
		}
	}
}
