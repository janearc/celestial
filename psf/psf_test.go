package psf_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/janearc/celestial/psf"
	"github.com/janearc/puzzlemouth/numbers"
	"pgregory.net/rapid"
)

// The numbers the tests' shapes and tiles are made with.
const (
	side      = 33                  // defined: SPHEREx's ePSF, 33 samples a side
	over      = 5                   // defined: and five to a pixel
	middle    = 16                  // defined: its middle sample, half of 32
	spread    = 0.8                 // picked: a gaussian's sigma, in pixels, near SPHEREx's
	tileSide  = 17                  // defined: a tile 17 pixels a side, as SPHEREx cutouts
	centre    = 8                   // defined: the tile's middle pixel
	pixels    = tileSide * tileSide // defined: a tile's pixels
	noisy     = 2000                // picked: the noisy tiles the errors are judged over
	brightest = 1e5                 // picked: the most light a drawn star has
	darkest   = 10                  // picked: the least
	deepest   = 50                  // picked: the most background a drawn tile has
	variance  = 4                   // picked: every pixel's variance in the noisy tiles
	apart     = 1.5                 // picked: the least two drawn stars stand apart, in pixels
	wander    = 3                   // picked: how far a drawn star wanders from the middle
	seed      = 7                   // picked: the noisy tiles' seed, so a run repeats
	nothing   = 0                   // defined: no light, no stars
)

// picked is a picked number from the tests' numbers file.
func picked(test testing.TB, name string) float64 {
	test.Helper()
	raw, err := os.ReadFile("testdata/numbers.yaml")
	if err != nil {
		test.Fatal(err)
	}
	held, err := numbers.Read("numbers.yaml", raw)
	if err != nil {
		test.Fatal(err)
	}
	number, err := held.Get(name)
	if err != nil {
		test.Fatal(err)
	}
	return number.Value()
}

// gaussian is a round gaussian shape of a sigma in pixels, sampled as
// SPHEREx's ePSF is.
func gaussian(test testing.TB, sigma float64) *psf.Shape {
	test.Helper()
	samples := make([]float64, side*side)
	for j := range side {
		for i := range side {
			dx := float64(i-middle) / over
			dy := float64(j-middle) / over
			samples[j*side+i] = math.Exp(-(dx*dx + dy*dy) /
				(2 * sigma * sigma))
		}
	}
	shape, err := psf.ShapeOf(samples, side, over)
	if err != nil {
		test.Fatal(err)
	}
	return shape
}

// shared is a shape's shares summed over every pixel about a star at a
// place within a pixel of a pixel's centre.
func shared(shape *psf.Shape, x, y float64) float64 {
	reach := int(math.Ceil(shape.Reach())) + 1
	total := 0.0
	for j := -reach; j <= reach; j++ {
		for i := -reach; i <= reach; i++ {
			total += shape.Share(float64(i)-x, float64(j)-y)
		}
	}
	return total
}

// the test: wherever a star falls within a pixel, the shares of its
// light over the pixels sum to the whole star; past the shape's reach a
// pixel's share is none.
func TestAStarsSharesAreTheWholeStar(test *testing.T) {
	shape := gaussian(test, spread)
	within := picked(test, "share-sum")
	rapid.Check(test, func(draw *rapid.T) {
		x := rapid.Float64Range(-0.5, 0.5).Draw(draw, "x")
		y := rapid.Float64Range(-0.5, 0.5).Draw(draw, "y")
		if got := shared(shape, x, y); math.Abs(got-1) > within {
			draw.Errorf("a star at %g, %g shares %v of itself", x, y, got)
		}
	})
	past := shape.Reach() + 0.01
	for _, at := range [][2]float64{{past, 0}, {0, -past}, {-past, past}} {
		if got := shape.Share(at[0], at[1]); got != nothing {
			test.Errorf("a pixel %v from the star shares %v", at, got)
		}
	}
}

// the anti-test: a shape is refused for an even side, a side under
// three, an oversampling under one, samples that do not fill the side,
// a sample not a number or infinite, and samples summing to none.
func TestAShapeThatCannotBeIsRefused(test *testing.T) {
	ones := func(count int) []float64 {
		samples := make([]float64, count)
		for at := range samples {
			samples[at] = 1
		}
		return samples
	}
	broken := ones(9)
	broken[4] = math.NaN()
	endless := ones(9)
	endless[2] = math.Inf(1)
	cancelled := ones(9)
	cancelled[0] = -8
	cases := []struct {
		samples    []float64
		side, over int
		says       string
	}{
		{ones(16), 4, 1, "a side of 4"},
		{ones(1), 1, 1, "a side of 1"},
		{ones(9), 3, 0, "an oversampling of 0"},
		{ones(8), 3, 1, "8 samples for a side of 3"},
		{broken, 3, 1, "a sample of NaN"},
		{endless, 3, 1, "a sample of +Inf"},
		{cancelled, 3, 1, "samples summing to 0"},
	}
	for _, each := range cases {
		_, err := psf.ShapeOf(each.samples, each.side, each.over)
		refusedSaying(test, err, each.says)
	}
}

// refusedSaying fails the test unless err is a refusal saying so.
func refusedSaying(test testing.TB, err error, said string) {
	test.Helper()
	if !errors.Is(err, psf.Refused()) || !strings.Contains(err.Error(),
		said) {
		test.Errorf("refused with %v, not saying %q", err, said)
	}
}

// made is a tile made from stars of known light over a known background,
// every pixel's variance the same, and noise drawn from it when a source
// of randomness is given.
func made(stars []psf.Star, lights []float64, background float64,
	noise *rand.Rand) psf.Tile {
	tile := psf.Tile{Width: tileSide, Height: tileSide, Stars: stars,
		Pixels: make([]float64, pixels), Variance: make([]float64, pixels)}
	for y := range tileSide {
		for x := range tileSide {
			value := background
			for at, star := range stars {
				share := star.Shape.Share(float64(x)-star.X,
					float64(y)-star.Y)
				value += lights[at] * share
			}
			if noise != nil {
				value += noise.NormFloat64() * math.Sqrt(variance)
			}
			tile.Pixels[y*tileSide+x] = value
			tile.Variance[y*tileSide+x] = variance
		}
	}
	return tile
}

// the test: without noise, the fit finds every drawn star's light and
// the background that made the tile, each star wherever it falls and
// however near another, so long as they stand apart.
func TestAFitFindsTheLightThatMadeTheTile(test *testing.T) {
	shape := gaussian(test, spread)
	within := picked(test, "recovered")
	rapid.Check(test, func(draw *rapid.T) {
		count := rapid.IntRange(1, 3).Draw(draw, "stars")
		var stars []psf.Star
		var lights []float64
		for len(stars) < count {
			x := centre + rapid.Float64Range(-wander, wander).Draw(draw, "x")
			y := centre + rapid.Float64Range(-wander, wander).Draw(draw, "y")
			if !standsApart(stars, x, y) {
				continue
			}
			stars = append(stars, psf.Star{X: x, Y: y, Shape: shape})
			lights = append(lights, rapid.Float64Range(darkest,
				brightest).Draw(draw, "light"))
		}
		background := rapid.Float64Range(-deepest, deepest).Draw(draw,
			"background")
		fitted := psf.Fit([]psf.Tile{made(stars, lights, background,
			nil)})[0]
		if fitted.Err != nil {
			draw.Fatal(fitted.Err)
		}
		for at, light := range lights {
			if miss := math.Abs(fitted.Fluxes[at] - light); miss >
				within*light {
				draw.Errorf("star %d of light %g found as %g", at, light,
					fitted.Fluxes[at])
			}
		}
		if miss := math.Abs(fitted.Background - background); miss >
			within*lights[0] {
			draw.Errorf("background %g found as %g", background,
				fitted.Background)
		}
	})
}

// standsApart is whether a place stands apart from every star placed.
func standsApart(stars []psf.Star, x, y float64) bool {
	for _, star := range stars {
		if math.Hypot(star.X-x, star.Y-y) < apart {
			return false
		}
	}
	return true
}

// the test: with noise of a known variance, the fit's misses, each over
// the error it gives, spread as a standard normal does: its errors are
// the errors it has. The chi-squared over a tile's pixels is near the
// pixels less the unknowns.
func TestAFitsErrorsAreItsMisses(test *testing.T) {
	shape := gaussian(test, spread)
	noise := rand.New(rand.NewPCG(seed, seed))
	stars := []psf.Star{{X: centre + 0.3, Y: centre - 0.2, Shape: shape},
		{X: centre + 2.1, Y: centre + 1.4, Shape: shape}}
	lights := []float64{800, 300}
	tiles := make([]psf.Tile, noisy)
	for at := range tiles {
		tiles[at] = made(stars, lights, deepest/10, noise)
	}
	var pulls, chis []float64
	for _, fitted := range psf.Fit(tiles) {
		if fitted.Err != nil {
			test.Fatal(fitted.Err)
		}
		pulls = append(pulls, (fitted.Fluxes[0]-lights[0])/fitted.Errors[0])
		chis = append(chis, fitted.ChiSquared/float64(fitted.Used-3))
	}
	mean, spreadOf := moments(pulls)
	if math.Abs(spreadOf-1) > picked(test, "pull-spread") {
		test.Errorf("the misses over their errors spread %g, not 1", spreadOf)
	}
	if math.Abs(mean) > picked(test, "pull-mean") {
		test.Errorf("the misses over their errors average %g, not 0", mean)
	}
	chiMean, _ := moments(chis)
	if math.Abs(chiMean-1) > picked(test, "pull-spread") {
		test.Errorf("the chi-squared a degree of freedom averages %g",
			chiMean)
	}
}

// moments is the mean and the spread of some numbers.
func moments(numbers []float64) (float64, float64) {
	var sum, squares float64
	for _, number := range numbers {
		sum += number
	}
	mean := sum / float64(len(numbers))
	for _, number := range numbers {
		squares += (number - mean) * (number - mean)
	}
	return mean, math.Sqrt(squares / float64(len(numbers)-1))
}

// the test: a pixel the fit is told to ignore, however wrong its value,
// changes nothing; nor does one whose variance is none or not a number.
func TestAnIgnoredPixelChangesNothing(test *testing.T) {
	shape := gaussian(test, spread)
	stars := []psf.Star{{X: centre, Y: centre, Shape: shape}}
	lights := []float64{1000}
	plain := made(stars, lights, 1, nil)
	hot := made(stars, lights, 1, nil)
	hot.Ignored = make([]bool, pixels)
	hot.Pixels[centre*tileSide+centre+1] = 1e9
	hot.Ignored[centre*tileSide+centre+1] = true
	hot.Pixels[0] = 1e9
	hot.Variance[0] = 0
	hot.Pixels[1] = -1e9
	hot.Variance[1] = math.NaN()
	fitted := psf.Fit([]psf.Tile{plain, hot})
	if fitted[1].Err != nil {
		test.Fatal(fitted[1].Err)
	}
	if fitted[1].Used != pixels-3 {
		test.Errorf("the fit used %d pixels, not %d", fitted[1].Used,
			pixels-3)
	}
	within := picked(test, "recovered") * lights[0]
	if math.Abs(fitted[1].Fluxes[0]-fitted[0].Fluxes[0]) > within {
		test.Errorf("left out, the hot pixels moved the star to %g from %g",
			fitted[1].Fluxes[0], fitted[0].Fluxes[0])
	}
}

// the anti-test: a tile is refused, alone in its batch, when two stars
// share one place, a star gives no light to a pixel used, the tile has
// no stars or a star no shape, or its parts do not fill it; the tile
// beside it in the batch is still fitted.
func TestATileThatCannotBeSolvedIsRefusedAlone(test *testing.T) {
	shape := gaussian(test, spread)
	good := made([]psf.Star{{X: centre, Y: centre, Shape: shape}},
		[]float64{100}, 0, nil)
	same := good
	same.Stars = []psf.Star{{X: centre, Y: centre, Shape: shape},
		{X: centre, Y: centre, Shape: shape}}
	away := good
	away.Stars = []psf.Star{{X: centre, Y: centre, Shape: shape},
		{X: 40, Y: 40, Shape: shape}}
	empty := good
	empty.Stars = nil
	shapeless := good
	shapeless.Stars = []psf.Star{{X: centre, Y: centre}}
	short := good
	short.Variance = good.Variance[1:]
	cases := []struct {
		tile psf.Tile
		says string
	}{
		{same, "cannot be told apart"},
		{away, "star 1 gives no light"},
		{empty, "a tile with no stars"},
		{shapeless, "star 0 has no shape"},
		{short, "variances"},
	}
	for _, each := range cases {
		fitted := psf.Fit([]psf.Tile{each.tile, good})
		refusedSaying(test, fitted[0].Err, each.says)
		if fitted[1].Err != nil || len(fitted[1].Fluxes) != 1 {
			test.Errorf("beside a refused tile, a good one fitted %+v",
				fitted[1])
		}
	}
}
