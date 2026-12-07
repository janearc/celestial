package main

import (
	"math"
	"strconv"
	"testing"
)

func TestSeparationAtAzimuthWrap(t *testing.T) {
	if got := separation(horizontal{359.999, 0}, horizontal{0.001, 0}); math.Abs(got-7.2) > 1e-7 {
		t.Fatalf("separation = %g arcsec, want 7.2", got)
	}
	if got := separation(horizontal{0, 90}, horizontal{180, 90}); got > 1e-7 {
		t.Fatalf("zenith separation = %g arcsec, want zero", got)
	}
}

func TestRoundTripClockOperands(t *testing.T) {
	parts := [...]float64{2457754.5, 0.0007775925925926, 2457754, math.Nextafter(0.5007775925925926, 1)}
	delta := ((parts[0] - parts[2]) + (parts[1] - parts[3])) * secondsPerDay * 1e6
	if delta == 0 {
		t.Fatal("test needs a nonzero clock difference")
	}
	fields := roundTripNumbers(parts[0], parts[1], parts[2], parts[3], delta)
	var parsed [5]float64
	for i, field := range fields {
		var err error
		parsed[i], err = strconv.ParseFloat(field, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	recomputed := ((parsed[0] - parsed[2]) + (parsed[1] - parsed[3])) * secondsPerDay * 1e6
	if recomputed != delta || parsed[4] != delta {
		t.Fatalf("recomputed %g and reported %g, want %g microseconds", recomputed, parsed[4], delta)
	}
}
