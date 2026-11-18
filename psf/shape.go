package psf

import (
	"errors"
	"fmt"
	"math"
)

// errRefused is what every refusal of the package wraps.
var errRefused = errors.New("refused")

// Refused is the error every refusal wraps, for errors.Is.
func Refused() error { return errRefused }

// The numbers a shape is read with.
const (
	leastOver = 1 // defined: the least oversampling, a sample a pixel
	halved    = 2 // defined: a side's middle is half of one less than it
	odd       = 1 // defined: what an odd side leaves over when halved
	none      = 0 // defined: no light, and no samples
	leastSide = 3 // defined: the fewest samples a side that interpolate
	whole     = 1 // defined: the whole of a weight, split between two
)

// Shape is an effective point-spread function: the share of a star's
// light a pixel records, by where the pixel's centre lies from the star,
// sampled over times finer than the pixels each way.
type Shape struct {
	samples []float64
	side    int
	over    int
	middle  float64
}

// ShapeOf is a shape from its samples: side by side of them, x varying
// fastest, then y, over samples to a pixel each way, the star at the
// middle sample. The samples are scaled to sum to one, so a star's
// light is whole however the publisher normalised them.
//
// It refuses an even side, which has no middle sample, and a side of
// under three, which cannot be interpolated. It refuses an oversampling
// below one, samples that do not fill the side, a sample that is not a
// number, and samples that sum to none or less.
//
// A sample below none is kept: a measured shape may dip there in its
// wings.
func ShapeOf(samples []float64, side, over int) (*Shape, error) {
	if side%halved != odd || side < leastSide {
		return nil, fmt.Errorf("%w: a side of %d samples, not odd and "+
			"three or more", errRefused, side)
	}
	if over < leastOver {
		return nil, fmt.Errorf("%w: an oversampling of %d", errRefused,
			over)
	}
	if len(samples) != side*side {
		return nil, fmt.Errorf("%w: %d samples for a side of %d",
			errRefused, len(samples), side)
	}
	total := 0.0
	for _, sample := range samples {
		if math.IsNaN(sample) || math.IsInf(sample, none) {
			return nil, fmt.Errorf("%w: a sample of %v", errRefused,
				sample)
		}
		total += sample
	}
	if !(total > none) {
		return nil, fmt.Errorf("%w: samples summing to %v", errRefused,
			total)
	}
	scaled := make([]float64, len(samples))
	for at, sample := range samples {
		scaled[at] = sample / total
	}
	return &Shape{samples: scaled, side: side, over: over,
		middle: float64(side-odd) / halved}, nil
}

// Reach is how far from the star, in pixels along either axis, the
// shape gives any pixel light: past it every share is none.
func (shape *Shape) Reach() float64 {
	return shape.middle / float64(shape.over)
}

// Share is the share of the star's light a pixel records whose centre
// lies dx and dy pixels from the star: the samples interpolated there,
// times the samples a pixel holds. The shares over every pixel the
// shape reaches sum to near one. Past the samples it is none.
func (shape *Shape) Share(dx, dy float64) float64 {
	over := float64(shape.over)
	x := shape.middle + dx*over
	y := shape.middle + dy*over
	last := float64(shape.side - odd)
	if !(x >= none && x <= last && y >= none && y <= last) {
		return none
	}
	return shape.between(x, y) * over * over
}

// between is the samples interpolated at a place among them, along x
// and then y between the four about it.
func (shape *Shape) between(x, y float64) float64 {
	left, below := shape.corner(x), shape.corner(y)
	across, up := x-float64(left), y-float64(below)
	at := func(i, j int) float64 { return shape.samples[j*shape.side+i] }
	lower := at(left, below)*(whole-across) + at(left+odd, below)*across
	upper := at(left, below+odd)*(whole-across) +
		at(left+odd, below+odd)*across
	return lower*(whole-up) + upper*up
}

// corner is the sample at or below a place along one axis, held off the
// last so that the one after it is a sample too.
func (shape *Shape) corner(place float64) int {
	return min(int(math.Floor(place)), shape.side-halved)
}
