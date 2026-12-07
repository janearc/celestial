// Package lightcone finds the emission event seen at a specified reception
// event in vacuum, in a shared inertial frame in flat spacetime.
package lightcone

import (
	"errors"
	"fmt"
	"math"

	"github.com/janearc/celestial/si"
)

// Vec3 contains Cartesian components in frame axis order. An Event or
// Trajectory uses metres, and Observation.Direction is dimensionless.
type Vec3 [3]float64

// Event is a position in metres and a coordinate epoch in continuous seconds.
// The caller chooses the origin of space and time.
type Event struct {
	EpochSeconds float64
	Position     Vec3
}

// Trajectory returns the source position in metres at a coordinate epoch in
// seconds. It must describe a continuous, strictly subluminal worldline in
// the reception event's frame. Retarded assumes this property across the
// search interval because position samples alone cannot establish it.
type Trajectory func(epochSeconds float64) (Vec3, error)

// Observation describes the past light cone's intersection with the source.
type Observation struct {
	Emission        Event
	LookbackSeconds float64
	// Direction is the unit vector from the receiver at reception to the
	// source at emission, in the input frame. It is zero when coincident
	// and carries no transformation into the receiver's rest frame.
	Direction Vec3
}

// ErrOutsideLookback indicates that the interval ends before reaching the
// emission event.
var ErrOutsideLookback = errors.New("emission outside lookback interval")

// Retarded finds the unique vacuum emission event for reception. The source
// must be evaluable throughout the interval, including both endpoints. The
// receiver's position is fixed at reception for the entire solve.
//
// Epochs and maxLookbackSeconds use float64 seconds. This supports intervals
// of many millennia at the precision of the input coordinates and epochs.
// Use an epoch origin near the events if fine time resolution matters.
//
// The result includes no gravity, propagation medium, or aberration.
func Retarded(reception Event, source Trajectory,
	maxLookbackSeconds float64) (Observation, error) {
	if !finite(reception.EpochSeconds) || source == nil ||
		!finite(maxLookbackSeconds) || maxLookbackSeconds <= 0 {
		return Observation{}, errors.New(
			"invalid reception, trajectory, or lookback")
	}
	recent, err := sampleAt(reception, source, reception.EpochSeconds)
	if err != nil {
		return Observation{}, err
	}
	if recent.observation.Emission.Position == reception.Position {
		return recent.observation, nil
	}
	oldest, err := earliestEpoch(reception.EpochSeconds, maxLookbackSeconds)
	if err != nil {
		return Observation{}, err
	}
	old, err := sampleAt(reception, source, oldest)
	if err != nil {
		return Observation{}, err
	}
	if old.residual > 0 {
		return Observation{}, ErrOutsideLookback
	}
	return bisect(reception, source, old, recent)
}

// earliestEpoch rounds within the requested search interval.
func earliestEpoch(reception, limit float64) (float64, error) {
	oldest := reception - limit
	if !finite(oldest) {
		return 0, errors.New("earliest epoch overflows float64")
	}
	// Round toward reception when subtraction would exceed the bound.
	if reception-oldest > limit {
		oldest = math.Nextafter(oldest, reception)
	}
	if oldest == reception {
		return 0, errors.New("lookback is below epoch resolution")
	}
	return oldest, nil
}

type sample struct {
	observation Observation
	residual    float64
}

// sampleAt compares vacuum travel time with elapsed coordinate time.
func sampleAt(reception Event, source Trajectory,
	epoch float64) (sample, error) {
	position, err := source(epoch)
	if err != nil {
		return sample{}, fmt.Errorf(
			"source at epoch %g s: %w", epoch, err)
	}
	offset := Vec3{position[0] - reception.Position[0],
		position[1] - reception.Position[1],
		position[2] - reception.Position[2]}
	distance := math.Hypot(math.Hypot(offset[0], offset[1]), offset[2])
	if !finite(distance) {
		return sample{}, fmt.Errorf(
			"non-finite separation at epoch %g s", epoch)
	}
	lookback := reception.EpochSeconds - epoch
	observation := Observation{
		Emission:        Event{EpochSeconds: epoch, Position: position},
		LookbackSeconds: lookback,
		Direction:       direction(offset, distance),
	}
	// Source einstein-1905-moving-bodies, §3: x² + y² + z² = c²t².
	// Translate the origin to reception and take the positive travel time.
	return sample{observation, distance/si.Speed - lookback}, nil
}

// direction normalizes a separation when the events differ in position.
func direction(offset Vec3, length float64) Vec3 {
	if length == 0 {
		return Vec3{}
	}
	return Vec3{offset[0] / length, offset[1] / length, offset[2] / length}
}

// bisect narrows a bracket until it finds a root or adjacent epochs.
func bisect(reception Event, source Trajectory,
	old, recent sample) (Observation, error) {
	for old.residual != 0 && recent.residual != 0 {
		first := old.observation.Emission.EpochSeconds
		last := recent.observation.Emission.EpochSeconds
		mid := first + (last-first)/2
		if mid == first || mid == last {
			break
		}
		trial, err := sampleAt(reception, source, mid)
		if err != nil {
			return Observation{}, err
		}
		if trial.residual <= 0 {
			old = trial
		} else {
			recent = trial
		}
	}
	if math.Abs(old.residual) <= math.Abs(recent.residual) {
		return old.observation, nil
	}
	if recent.observation.LookbackSeconds == 0 {
		return Observation{}, errors.New("emission is below epoch resolution")
	}
	return recent.observation, nil
}

// finite reports whether value is a real, finite float64.
func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
