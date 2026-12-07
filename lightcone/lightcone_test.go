package lightcone_test

import (
	"errors"
	"math"
	"testing"

	"github.com/janearc/celestial/lightcone"
	"github.com/janearc/celestial/si"
)

const julianYearSeconds = 365.25 * 24 * 60 * 60

func TestStationaryNinetyThousandLightYears(t *testing.T) {
	delay := 90_000 * julianYearSeconds
	origin := lightcone.Vec3{12 * si.Speed, -3 * si.Speed, 0}
	emitter := origin
	emitter[2] = delay * si.Speed
	reception := lightcone.Event{EpochSeconds: julianYearSeconds, Position: origin}
	got, err := lightcone.Retarded(reception, stationary(emitter), delay)
	if err != nil {
		t.Fatal(err)
	}
	if got.LookbackSeconds != delay || got.Emission.Position != emitter ||
		got.Emission.EpochSeconds != reception.EpochSeconds-delay ||
		got.Direction != (lightcone.Vec3{0, 0, 1}) {
		t.Fatalf("unexpected stationary observation: %+v", got)
	}
}

func TestReciprocalMovingObservations(t *testing.T) {
	// At reception A is at x=0 and B at x=cD. B moves toward A
	// at 0.2c, so cτ = cD + 0.2cτ for the ray seen from A.
	// A moves toward B at 0.1c, so cτ = cD + 0.1cτ from B.
	separation := 90_000 * julianYearSeconds
	a := func(epoch float64) (lightcone.Vec3, error) {
		return lightcone.Vec3{0.1 * si.Speed * epoch, 0, 0}, nil
	}
	b := func(epoch float64) (lightcone.Vec3, error) {
		return lightcone.Vec3{si.Speed * (separation - 0.2*epoch), 0, 0}, nil
	}
	tests := []struct {
		name      string
		receive   lightcone.Trajectory
		emit      lightcone.Trajectory
		delay     float64
		direction lightcone.Vec3
	}{
		{"seen from A", a, b, separation / 0.8, lightcone.Vec3{1, 0, 0}},
		{"seen from B", b, a, separation / 0.9, lightcone.Vec3{-1, 0, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkObservation(t, tt.receive, tt.emit, tt.delay, tt.direction)
		})
	}
}

func checkObservation(t *testing.T, receive, emit lightcone.Trajectory,
	delay float64, direction lightcone.Vec3) {
	t.Helper()
	position, _ := receive(0)
	got, err := lightcone.Retarded(lightcone.Event{Position: position}, emit, 2*delay)
	if err != nil {
		t.Fatal(err)
	}
	wantPosition, _ := emit(got.Emission.EpochSeconds)
	if math.Abs(got.LookbackSeconds-delay) > 0.002 ||
		got.Direction != direction ||
		got.Emission.EpochSeconds != -got.LookbackSeconds ||
		got.Emission.Position != wantPosition {
		t.Fatalf("got %+v, want %.9g seconds toward %v", got, delay, direction)
	}
}

func TestCoincidentReception(t *testing.T) {
	reception := lightcone.Event{EpochSeconds: 10, Position: lightcone.Vec3{5, 0, 0}}
	got, err := lightcone.Retarded(reception, stationary(reception.Position), 1)
	if err != nil || got != (lightcone.Observation{Emission: reception}) {
		t.Fatalf("got %+v, %v for a coincident event", got, err)
	}
}

func TestOutsideLookback(t *testing.T) {
	_, err := lightcone.Retarded(lightcone.Event{},
		stationary(lightcone.Vec3{2 * si.Speed, 0, 0}), 1)
	if !errors.Is(err, lightcone.ErrOutsideLookback) {
		t.Fatalf("got %v, want lookback error", err)
	}
}

func TestTrajectoryError(t *testing.T) {
	unavailable := errors.New("trajectory unavailable")
	source := func(epoch float64) (lightcone.Vec3, error) {
		if epoch == 0 || epoch == -8 {
			return lightcone.Vec3{si.Speed, 0, 0}, nil
		}
		return lightcone.Vec3{}, unavailable
	}
	_, err := lightcone.Retarded(lightcone.Event{}, source, 8)
	if !errors.Is(err, unavailable) {
		t.Fatalf("got %v, want trajectory error", err)
	}
}

func TestUnrepresentableEpoch(t *testing.T) {
	_, err := lightcone.Retarded(lightcone.Event{EpochSeconds: 1e20},
		stationary(lightcone.Vec3{si.Speed, 0, 0}), 1)
	if err == nil {
		t.Fatal("accepted a lookback shorter than epoch resolution")
	}
}

func TestInvalidInputs(t *testing.T) {
	source := stationary(lightcone.Vec3{si.Speed, 0, 0})
	tests := []struct {
		reception lightcone.Event
		source    lightcone.Trajectory
		limit     float64
	}{
		{lightcone.Event{}, nil, 1},
		{lightcone.Event{}, source, 0},
		{lightcone.Event{}, source, math.Inf(1)},
		{lightcone.Event{EpochSeconds: math.NaN()}, source, 1},
		{lightcone.Event{}, stationary(lightcone.Vec3{math.NaN(), 0, 0}), 1},
	}
	for _, tt := range tests {
		if _, err := lightcone.Retarded(tt.reception, tt.source, tt.limit); err == nil {
			t.Errorf("accepted invalid input: %+v", tt)
		}
	}
}

func stationary(position lightcone.Vec3) lightcone.Trajectory {
	return func(float64) (lightcone.Vec3, error) {
		return position, nil
	}
}
