package psf

import (
	"fmt"
	"math"
)

// Star is a star at a place known before the fit, and its shape there.
// The place is in the tile's pixels: the first pixel's centre is at
// x 0, y 0, x counting across a row and y up the rows.
type Star struct {
	X, Y  float64
	Shape *Shape
}

// Tile is a few pixels of an image about some stars: each pixel's value
// and its variance, row by row from y 0 with x varying fastest, and the
// pixels the fit leaves out. Ignored may be nil, leaving none out.
type Tile struct {
	Width, Height int
	Pixels        []float64
	Variance      []float64
	Ignored       []bool
	Stars         []Star
}

// Fitted is what a tile's fit found: each star's light, in the pixels'
// unit summed over every pixel, and its error; the background, a
// pixel's worth, and its error; how many pixels the fit used, and its
// chi-squared over them.
//
// Err is why a tile was refused, and the rest is then empty.
type Fitted struct {
	Fluxes, Errors              []float64
	Background, BackgroundError float64
	Used                        int
	ChiSquared                  float64
	Err                         error
}

// singular is the least a pivot of the solve may be beside the largest
// diagonal before the stars and the background are taken to be past
// telling apart. It's picked: float64 keeps about sixteen digits, and a
// pivot twelve below the largest has kept four of them.
const singular = 1e-12

// Fit is each tile's fit, in the tiles' order. Each tile is solved
// apart from the others, so one refused leaves the rest whole.
func Fit(tiles []Tile) []Fitted {
	fitted := make([]Fitted, len(tiles))
	for at, tile := range tiles {
		fitted[at] = fitOne(tile)
	}
	return fitted
}

// fitOne is one tile's fit: every used pixel weighted by one over its
// variance, the stars' shares and a background of one a pixel the
// columns, solved through the normal equations by Cholesky.
func fitOne(tile Tile) Fitted {
	if err := tile.whole(); err != nil {
		return Fitted{Err: err}
	}
	unknowns := len(tile.Stars) + oneMore
	normal := make([]float64, unknowns*unknowns)
	right := make([]float64, unknowns)
	row := make([]float64, unknowns)
	lit := make([]bool, len(tile.Stars))
	used := none
	tile.each(func(x, y int, value, weight float64) {
		tile.columns(x, y, row, lit)
		for i := range unknowns {
			right[i] += weight * row[i] * value
			for j := range unknowns {
				normal[i*unknowns+j] += weight * row[i] * row[j]
			}
		}
		used++
	})
	for at, shone := range lit {
		if !shone {
			err := fmt.Errorf("%w: star %d gives no light to a "+
				"pixel the fit uses", errRefused, at)
			return Fitted{Err: err}
		}
	}
	if used < unknowns {
		return Fitted{Err: fmt.Errorf("%w: %d pixels for %d unknowns",
			errRefused, used, unknowns)}
	}
	return tile.solved(normal, right, used)
}

// oneMore is the background's column beside the stars'. It's defined.
const oneMore = 1

// whole refuses a tile whose parts do not agree: pixels or variances
// not filling it, ignored pixels not filling it when given, no stars,
// or a star with no shape.
func (tile Tile) whole() error {
	pixels := tile.Width * tile.Height
	if tile.Width <= none || tile.Height <= none ||
		len(tile.Pixels) != pixels || len(tile.Variance) != pixels {
		return fmt.Errorf("%w: a tile of %d by %d with %d pixels and "+
			"%d variances", errRefused, tile.Width, tile.Height,
			len(tile.Pixels), len(tile.Variance))
	}
	if tile.Ignored != nil && len(tile.Ignored) != pixels {
		return fmt.Errorf("%w: %d pixels ignored or not, of %d",
			errRefused, len(tile.Ignored), pixels)
	}
	if len(tile.Stars) == none {
		return fmt.Errorf("%w: a tile with no stars", errRefused)
	}
	for at, star := range tile.Stars {
		if star.Shape == nil {
			return fmt.Errorf("%w: star %d has no shape",
				errRefused, at)
		}
	}
	return nil
}

// each gives every pixel the fit uses its place, value and weight: one
// over its variance. A pixel ignored, or whose value or variance is not
// a number, or whose variance is none or less, is not used.
func (tile Tile) each(use func(x, y int, value, weight float64)) {
	for y := range tile.Height {
		for x := range tile.Width {
			at := y*tile.Width + x
			value, variance := tile.Pixels[at], tile.Variance[at]
			if tile.Ignored != nil && tile.Ignored[at] {
				continue
			}
			weighable := finite(variance) && variance > none
			if !finite(value) || !weighable {
				continue
			}
			use(x, y, value, whole/variance)
		}
	}
}

// columns fills a pixel's row of the fit: each star's share of its
// light there, then one for the background. It marks a star lit when
// its share is not none.
func (tile Tile) columns(x, y int, row []float64, lit []bool) {
	for at, star := range tile.Stars {
		share := star.Shape.Share(float64(x)-star.X, float64(y)-star.Y)
		row[at] = share
		lit[at] = lit[at] || share != none
	}
	row[len(tile.Stars)] = whole
}

// solved is the fit from its normal equations: the unknowns, their
// errors from the inverse's diagonal, and the chi-squared over the
// pixels used. It refuses equations past solving.
func (tile Tile) solved(normal, right []float64, used int) Fitted {
	unknowns := len(right)
	factor, err := cholesky(normal, unknowns)
	if err != nil {
		return Fitted{Err: err}
	}
	found := through(factor, unknowns, right)
	spreads := make([]float64, unknowns)
	unit := make([]float64, unknowns)
	for i := range unknowns {
		clear(unit)
		unit[i] = whole
		spreads[i] = math.Sqrt(through(factor, unknowns, unit)[i])
	}
	stars := len(tile.Stars)
	fitted := Fitted{Fluxes: found[:stars], Errors: spreads[:stars],
		Background: found[stars], BackgroundError: spreads[stars],
		Used: used}
	row := make([]float64, unknowns)
	lit := make([]bool, stars)
	tile.each(func(x, y int, value, weight float64) {
		tile.columns(x, y, row, lit)
		var model float64
		for i := range unknowns {
			model += row[i] * found[i]
		}
		fitted.ChiSquared += weight * (value - model) * (value - model)
	})
	return fitted
}

// cholesky is the lower factor L of a symmetric matrix, L times its
// transpose. It refuses a matrix whose pivot falls to singular beside
// the largest diagonal, or below: the stars and the background cannot
// be told apart.
func cholesky(matrix []float64, size int) ([]float64, error) {
	var largest float64
	for i := range size {
		largest = math.Max(largest, matrix[i*size+i])
	}
	factor := make([]float64, size*size)
	for j := range size {
		pivot := matrix[j*size+j]
		for k := range j {
			pivot -= factor[j*size+k] * factor[j*size+k]
		}
		if !(pivot > singular*largest) {
			return nil, fmt.Errorf("%w: the stars and the "+
				"background cannot be told apart", errRefused)
		}
		factor[j*size+j] = math.Sqrt(pivot)
		for i := j + oneMore; i < size; i++ {
			sum := matrix[i*size+j]
			for k := range j {
				sum -= factor[i*size+k] * factor[j*size+k]
			}
			factor[i*size+j] = sum / factor[j*size+j]
		}
	}
	return factor, nil
}

// through is the solution of L L^T x = b, forward through L and back
// through its transpose.
func through(factor []float64, size int, right []float64) []float64 {
	forward := make([]float64, size)
	for i := range size {
		sum := right[i]
		for k := range i {
			sum -= factor[i*size+k] * forward[k]
		}
		forward[i] = sum / factor[i*size+i]
	}
	back := make([]float64, size)
	for i := size - oneMore; i >= none; i-- {
		sum := forward[i]
		for k := i + oneMore; k < size; k++ {
			sum -= factor[k*size+i] * back[k]
		}
		back[i] = sum / factor[i*size+i]
	}
	return back
}

// finite is whether a number is neither infinite nor not a number.
func finite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, none)
}
