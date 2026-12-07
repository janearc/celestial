// Bajor-lightcone-map writes a synthetic two-way Webb pointing map as HTML.
package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"os"

	"github.com/janearc/celestial/lightcone"
	"github.com/janearc/celestial/si"
)

const (
	secondsPerYear      = 31557600
	metresPerLY         = si.Speed * secondsPerYear
	initialSeparationLY = 90000
	overviewLYPerUnit   = 145
	detailLYPerUnit     = 0.9
)

//go:embed map.html
var page string

type telescope struct {
	name                              string
	radiusLY, speedKMPerSecond, phase float64
}

var bajor, idiran = initialOrbits()

// initialOrbits places the two telescopes on their synthetic circular orbits.
func initialOrbits() (telescope, telescope) {
	bajor := telescope{name: "Bajor JWST", radiusLY: 43500, speedKMPerSecond: 230}
	idiran := telescope{name: "Idiran JWST", radiusLY: 47000, speedKMPerSecond: 220}
	// At T = 0 the y coordinates match and the x positions differ by
	// 90,000 ly.
	bajorX := (idiran.radiusLY*idiran.radiusLY - bajor.radiusLY*bajor.radiusLY -
		initialSeparationLY*initialSeparationLY) / (2 * initialSeparationLY)
	y := math.Sqrt(bajor.radiusLY*bajor.radiusLY - bajorX*bajorX)
	bajor.phase = math.Atan2(y, bajorX)
	idiran.phase = math.Atan2(y, bajorX+initialSeparationLY)
	return bajor, idiran
}

// angularRate returns the orbital rate in radians per second.
func (t telescope) angularRate() float64 {
	return t.speedKMPerSecond * 1000 / (t.radiusLY * metresPerLY)
}

// position evaluates a telescope at one inertial-frame epoch.
func (t telescope) position(epochSeconds float64) (lightcone.Vec3, error) {
	radius := t.radiusLY * metresPerLY
	sin, cos := math.Sincos(t.phase + t.angularRate()*epochSeconds)
	return lightcone.Vec3{radius * cos, radius * sin, 0}, nil
}

type point struct {
	X, Y float64
}

type endpoint struct {
	Overview, Detail point
	Coordinate       string
}

type instrument struct {
	Name                                   string
	Current, Emission                      endpoint
	EmissionEpoch, Delay                   float64
	PointingDegrees                        float64
	OverviewOrbitRadius, DetailOrbitRadius float64
	OrbitDegrees, ArcLengthLY              float64
}

type observationRow struct {
	Receiver, Source instrument
}

type epoch struct {
	Index         int
	SeparationLY  float64
	Label         string
	Bajor, Idiran instrument
}

// project maps a galactocentric point onto the diagram plane.
func project(p lightcone.Vec3, xOrigin, yOrigin, lyPerUnit float64) point {
	return point{xOrigin + p[0]/metresPerLY/lyPerUnit, yOrigin - p[1]/metresPerLY/lyPerUnit}
}

// locate locates a point on the overview and relative to an inset anchor.
func locate(p, anchor lightcone.Vec3) endpoint {
	delta := lightcone.Vec3{p[0] - anchor[0], p[1] - anchor[1], p[2] - anchor[2]}
	return endpoint{
		Overview:   project(p, 450, 400, overviewLYPerUnit),
		Detail:     project(delta, 206, 135, detailLYPerUnit),
		Coordinate: fmt.Sprintf("(%+.1f, %+.1f)", p[0]/metresPerLY, p[1]/metresPerLY),
	}
}

// buildEpoch solves both directions of the light exchange at an epoch.
func buildEpoch(index int, offsetYears float64) (epoch, error) {
	seconds := offsetYears * secondsPerYear
	bNow, _ := bajor.position(seconds)
	iNow, _ := idiran.position(seconds)
	bSeesI, err := lightcone.Retarded(lightcone.Event{EpochSeconds: seconds, Position: bNow}, idiran.position, 100000*secondsPerYear)
	if err != nil {
		return epoch{}, fmt.Errorf("pointing from Bajor: %w", err)
	}
	iSeesB, err := lightcone.Retarded(lightcone.Event{EpochSeconds: seconds, Position: iNow}, bajor.position, 100000*secondsPerYear)
	if err != nil {
		return epoch{}, fmt.Errorf("pointing from Idiran: %w", err)
	}
	return epoch{
		Index: index, Label: fmt.Sprintf("T%+.0f years", offsetYears),
		SeparationLY: math.Hypot(iNow[0]-bNow[0], iNow[1]-bNow[1]) / metresPerLY,
		Bajor:        instrumentAt(bajor, bNow, iSeesB, bSeesI),
		Idiran:       instrumentAt(idiran, iNow, bSeesI, iSeesB),
	}, nil
}

// instrumentAt collects one instrument's positions, orbit arc, and pointing.
func instrumentAt(t telescope, current lightcone.Vec3, observed, sees lightcone.Observation) instrument {
	return instrument{
		Name: t.name, Current: locate(current, current), Emission: locate(observed.Emission.Position, current),
		EmissionEpoch:       observed.Emission.EpochSeconds / secondsPerYear,
		Delay:               observed.LookbackSeconds / secondsPerYear,
		PointingDegrees:     math.Atan2(sees.Direction[1], sees.Direction[0]) * 180 / math.Pi,
		OverviewOrbitRadius: t.radiusLY / overviewLYPerUnit,
		DetailOrbitRadius:   t.radiusLY / detailLYPerUnit,
		OrbitDegrees:        t.angularRate() * observed.LookbackSeconds * 180 / math.Pi,
		ArcLengthLY:         t.speedKMPerSecond * 1000 * observed.LookbackSeconds / metresPerLY,
	}
}

// run renders the self-contained map to standard output.
func run() error {
	offsets := []float64{0, 1000, 2000, 25000000, 75000000}
	epochs := make([]epoch, 0, len(offsets))
	for index, offset := range offsets {
		snapshot, err := buildEpoch(index, offset)
		if err != nil {
			return err
		}
		epochs = append(epochs, snapshot)
	}
	parsed, err := template.New("map").Funcs(template.FuncMap{
		"colour": func(name string) string {
			if name == bajor.name {
				return "bajor"
			}
			return "idiran"
		},
		"labelY": func(y float64) float64 { return y - 19 },
		"pair": func(receiver, source instrument) observationRow {
			return observationRow{Receiver: receiver, Source: source}
		},
	}).Parse(page)
	if err != nil {
		return err
	}
	return parsed.Execute(os.Stdout, epochs)
}

// main reports map generation errors.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
