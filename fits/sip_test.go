package fits_test

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/janearc/celestial/fits"
)

// The numbers the SIP tests write, each defined by the cards that carry
// them or by the hand working in the test that uses them.
const (
	pixelsOut  = 10       // defined: along the first axis from the reference pixel
	pixelsUp   = 20       // defined: along the second axis from it
	sipOrder   = 2        // defined: the order of the worked polynomials
	cubicOrder = 3        // defined: the order of the cubic example
	lowOrder   = 1        // defined: an order below the least the paper allows
	highOrder  = 10       // defined: an order above the most the paper allows
	smallest   = 2e-5     // defined: the made pair's A_2_0, and AP_2_0 its negative
	smaller    = 1.5e-5   // defined: the made pair's B_0_2, and BP_0_2 its negative
	quadraticX = 61.1     // defined: where the plain grid has the quadratic example
	quadraticY = 71.4     // defined: its second axis
	everyTermX = 61.8     // defined: where the plain grid has the every-term example
	everyTermY = 70.73    // defined: its second axis
	cubicX     = 61.14    // defined: where the plain grid has the cubic example
	cubicY     = 71.08    // defined: its second axis
	reverseX   = 60.99799 // defined: the pixel the reverse example finds, along
	cutoutSide = 29       // defined: the real cutout's pixels a side
	firstPixel = 1.0      // defined: the standard counts pixels from one
	cutoutDeg  = 0.4      // defined: twenty pixels of the alternate B's 0.02 degrees
)

// The alternate systems the tests write, each defined by its cards.
const (
	shiftedX   = 20  // defined: B's reference pixel, along
	shiftedY   = 30  // defined: B's reference pixel, up
	shiftedLon = 200 // defined: B's reference longitude
	shiftedLat = 30  // defined: B's reference latitude
	farLon     = 99  // defined: the longitude of the alternate B in the second header
)

// tangent is the cards of a TAN grid at 10, 0 under a key, a hundredth
// of a degree a pixel with east to the left, whose CTYPEs end as given.
func tangent(key, ending string) []string {
	return []string{card("CTYPE1"+key, "'RA---TAN"+ending+"'"),
		card("CTYPE2"+key, "'DEC--TAN"+ending+"'"),
		card("CRPIX1"+key, "51"), card("CRPIX2"+key, "51"),
		card("CRVAL1"+key, "10"), card("CRVAL2"+key, "0"),
		card("CDELT1"+key, "-0.01"), card("CDELT2"+key, "0.01")}
}

// coefficients are cards of a SIP polynomial: its order, and the terms
// given as pairs of a card's name and its value.
func coefficients(name string, order int, terms ...string) []string {
	cards := []string{card(name+"_ORDER", fmt.Sprint(order))}
	for i := firstTerm; i < len(terms); i += pair {
		cards = append(cards, card(name+"_"+terms[i], terms[i+oneTerm]))
	}
	return cards
}

// The pairs a polynomial's terms are given in, each defined.
const (
	pair      = 2 // defined: a term is its name and its value
	firstTerm = 0 // defined: the first term's name is the first given
	oneTerm   = 1 // defined: a term's value comes after its name
)

// plain is a TAN grid with no distortion, from the cards of tangent.
func plain(t *testing.T) *fits.Sky {
	t.Helper()
	header := headerOf(t, tangent("", "")...)
	sky, err := fits.SkyOf(header)
	if err != nil {
		t.Fatal(err)
	}
	return sky
}

// distorted is a SIP grid of the cards of tangent and the SIP cards
// given, or the test stops.
func distorted(t *testing.T, more ...[]string) *fits.Sky {
	t.Helper()
	cards := tangent("", "-SIP")
	for _, each := range more {
		cards = append(cards, each...)
	}
	header := headerOf(t, cards...)
	sky, err := fits.SkyOf(header)
	if err != nil {
		t.Fatal(err)
	}
	return sky
}

// example is a SIP example worked by hand: its polynomials, and where
// the plain grid has the pixel they put the worked pixel at.
type example struct {
	cards [][]string
	x, y  float64
}

// examples are the worked examples, each by hand.
func examples() map[string]example {
	quadratic := example{[][]string{
		coefficients("A", sipOrder, "2_0", "0.001"),
		coefficients("B", sipOrder, "1_1", "0.002")}, quadraticX,
		quadraticY}
	every := example{[][]string{
		coefficients("A", sipOrder, "0_0", "0.3", "1_0", "0.01", "0_1",
			"0.02"),
		coefficients("B", sipOrder, "0_0", "-0.4", "1_0", "0.003", "0_1",
			"0.005")}, everyTermX, everyTermY}
	cubic := example{[][]string{
		coefficients("A", cubicOrder, "3_0", "0.0001", "1_2", "0.00001"),
		coefficients("B", cubicOrder, "0_3", "0.00001")}, cubicX, cubicY}
	return map[string]example{"quadratic": quadratic, "every term": every,
		"cubic": cubic}
}

// SIP's A and B take a pixel's offset from the reference pixel to its
// distortion, and the sum of both goes through the pixel matrix. Here the
// worked pixel is 10 along and 20 up from the reference pixel, so at
// 61, 71, and each example has the distortion worked by hand: the pixel
// lands where the plain grid puts the pixel moved by it.
//
// Quadratic: A_2_0 is 0.001 and B_1_1 is 0.002. f is 0.001 times 10
// squared, 0.1. g is 0.002 times 10 times 20, 0.4. So 61, 71 lies where
// the plain grid has 61.1, 71.4.
//
// Every term: A_0_0 0.3, A_1_0 0.01, A_0_1 0.02 give 0.3 plus 0.1 plus
// 0.4, 0.8. B_0_0 -0.4, B_1_0 0.003, B_0_1 0.005 give -0.4 plus 0.03
// plus 0.1, -0.27. So 61, 71 lies where the plain grid has 61.8, 70.73.
//
// Cubic: A_3_0 0.0001 is 0.0001 times 1000, 0.1. A_1_2 0.00001 is 0.00001
// times 10 times 400, 0.04. B_0_3 0.00001 is 0.00001 times 8000, 0.08.
// So f is 0.14 and g is 0.08, and 61, 71 lies where the plain grid has
// 61.14, 71.08. A_2_1 0.00001 would be 0.00001 times 100 times 20, 0.02,
// and is here to be zero: the first axis's power goes with the first
// number of a card's name.
func TestSIPIsAddedToThePixelOffsetsBeforeTheMatrix(t *testing.T) {
	within := picked(t, "degree-rounding")
	for why, each := range examples() {
		sip := distorted(t, each.cards...)
		wantLon, wantLat := plain(t).Place(each.x, each.y)
		lon, lat := sip.Place(centre+pixelsOut, centre+pixelsUp)
		if !near(lon, wantLon, within) || !near(lat, wantLat, within) {
			t.Errorf("%s: %v, %v; want %v, %v", why, lon, lat, wantLon,
				wantLat)
		}
	}
}

// Anti-test: terms past the order are not read. A_3_0 is here beside an
// A_ORDER of 2, and the pixel lies where the quadratic example puts it.
func TestTermsPastTheOrderAreNotRead(t *testing.T) {
	within := picked(t, "degree-rounding")
	across := coefficients("A", sipOrder, "2_0", "0.001", "3_0", "5",
		"2_1", "5")
	up := coefficients("B", sipOrder, "1_1", "0.002", "0_3", "5")
	sip := distorted(t, across, up)
	wantLon, wantLat := plain(t).Place(quadraticX, quadraticY)
	lon, lat := sip.Place(centre+pixelsOut, centre+pixelsUp)
	if !near(lon, wantLon, within) || !near(lat, wantLat, within) {
		t.Errorf("%v, %v; want %v, %v", lon, lat, wantLon, wantLat)
	}
}

// AP and BP take the offset the matrix undoes to the pixel's, as the
// paper's equations 5 and 6 have it. Worked: A_2_0 0.001 with AP_2_0
// -0.001, and B and BP of no terms. The plain grid's 61.1, 71.4 is 10.1
// along and 20.4 up. u is 10.1 plus AP_2_0 times 10.1 squared, 10.1 less
// 0.001 times 102.01, 9.99799, and v is 20.4. So the pixel is 60.99799,
// 71.4.
func TestPixelAppliesTheReverseCoefficients(t *testing.T) {
	within := picked(t, "pixel-rounding")
	sip := distorted(t, coefficients("A", sipOrder, "2_0", "0.001"),
		coefficients("B", sipOrder),
		coefficients("AP", sipOrder, "2_0", "-0.001"),
		coefficients("BP", sipOrder))
	lon, lat := plain(t).Place(quadraticX, quadraticY)
	x, y, seen := sip.Pixel(lon, lat)
	if !seen || !near(x, reverseX, within) || !near(y, quadraticY, within) {
		t.Errorf("%v, %v, %v", x, y, seen)
	}
}

// madePair is a SIP grid whose A and B are quadratic and whose AP and BP
// are their negatives, or their negatives with the sign given: a pair
// that is near an inverse where the distortion is small.
func madePair(t *testing.T, sign float64) *fits.Sky {
	t.Helper()
	backAcross := strconv.FormatFloat(-sign*smallest, 'g', -1, 64)
	backUp := strconv.FormatFloat(-sign*smaller, 'g', -1, 64)
	across := coefficients("A", sipOrder, "2_0", fmt.Sprint(smallest))
	up := coefficients("B", sipOrder, "0_2", fmt.Sprint(smaller))
	acrossBack := coefficients("AP", sipOrder, "2_0", backAcross)
	upBack := coefficients("BP", sipOrder, "0_2", backUp)
	return distorted(t, across, up, acrossBack, upBack)
}

// madeSkies are the made pair and its sign flipped, for the property.
// TestAPixelComesBackThroughSIP fills them.
var madeSkies []*fits.Sky

// sipReturns is the property of TestAPixelComesBackThroughSIP, for one
// draw.
func sipReturns(t *rapid.T) {
	sky := madeSkies[firstRow]
	x := rapid.Float64Range(none, gridSide).Draw(t, "x")
	y := rapid.Float64Range(none, gridSide).Draw(t, "y")
	lon, lat := sky.Place(x, y)
	backX, backY, seen := sky.Pixel(lon, lat)
	if !seen || !near(backX, x, rounding) || !near(backY, y, rounding) {
		t.Fatalf("%v, %v came back %v, %v", x, y, backX, backY)
	}
}

// Property: where AP and BP are given, every pixel goes to the sky and
// comes back to itself within the picked rounding. Anti-test: with the
// signs of AP and BP wrong the far corner does not.
func TestAPixelComesBackThroughSIP(t *testing.T) {
	rounding = picked(t, "sip-inverse-rounding")
	madeSkies = []*fits.Sky{madePair(t, rightSign), madePair(t, wrongSign)}
	rapid.Check(t, sipReturns)
	sky := madeSkies[secondRow]
	lon, lat := sky.Place(gridSide, gridSide)
	x, y, seen := sky.Pixel(lon, lat)
	if !seen || (near(x, gridSide, rounding) && near(y, gridSide, rounding)) {
		t.Errorf("a pair with its signs wrong came back %v, %v", x, y)
	}
}

// The signs of the made pair's reverse, each defined.
const (
	rightSign = 1.0  // defined: AP and BP the negatives of A and B
	wrongSign = -1.0 // defined: AP and BP the same as A and B
)

// Anti-test: a SIP header with A and B and no AP and BP places pixels and
// cannot find one, and says so: Pixel is not seen, and Inverts is false.
// With them, both hold the other way.
func TestSIPWithNoReverseCannotFindAPixel(t *testing.T) {
	across := coefficients("A", sipOrder, "2_0", "0.001")
	sip := distorted(t, across, coefficients("B", sipOrder))
	lon, lat := sip.Place(centre, centre)
	x, y, seen := sip.Pixel(lon, lat)
	if sip.Inverts() || seen || !math.IsNaN(x) || !math.IsNaN(y) {
		t.Errorf("no reverse: %v, %v, %v, inverts %v", x, y, seen,
			sip.Inverts())
	}
	if !plain(t).Inverts() || !madePair(t, rightSign).Inverts() {
		t.Error("a grid with an inverse says it has none")
	}
}

// realSIP is the SPHEREx cutout's header, and its sky.
func realSIP(t *testing.T) (*fits.Header, *fits.Sky) {
	t.Helper()
	read := opened(t, "spherex-qr3-d2")
	sky, err := read.Sky()
	if err != nil {
		t.Fatal(err)
	}
	return read.Header(), sky
}

// number is a header's number, or the test stops.
func number(t *testing.T, header *fits.Header, key string) float64 {
	t.Helper()
	value, err := header.Number(key)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// cardOf is a card of a header's number under a key, written whole.
func cardOf(t *testing.T, header *fits.Header, key string) string {
	t.Helper()
	value := number(t, header, key)
	return card(key, strconv.FormatFloat(value, 'g', -1, 64))
}

// A real SIP header is read. The paper's sum has a term for each pair of
// powers that add to at most the order, A_0_0 and the linear terms among
// them, and the real header gives A_0_0 and B_0_0 values. So at the
// reference pixel the distortion is not none: it is those two, and the
// place there is where the plain grid, of the header's own reference
// value and matrix, puts the pixel that far from the reference pixel.
// The sky and the plain grid are not the reference value at the
// reference pixel.
func TestARealSIPHeaderPutsTheReferencePixelWhereItsConstantsSay(t *testing.T) {
	header, sky := realSIP(t)
	cards := []string{card("CTYPE1", "'RA---TAN'"),
		card("CTYPE2", "'DEC--TAN'"), card("LONPOLE", "180")}
	for _, key := range []string{"CRPIX1", "CRPIX2", "CRVAL1", "CRVAL2",
		"PC1_1", "PC1_2", "PC2_1", "PC2_2", "CDELT1", "CDELT2"} {
		cards = append(cards, cardOf(t, header, key))
	}
	flat, err := fits.SkyOf(headerOf(t, cards...))
	if err != nil {
		t.Fatal(err)
	}
	x, y := number(t, header, "CRPIX1"), number(t, header, "CRPIX2")
	constA, constB := number(t, header, "A_0_0"), number(t, header, "B_0_0")
	within := picked(t, "degree-rounding")
	lon, lat := sky.Place(x, y)
	wantLon, wantLat := flat.Place(x+constA, y+constB)
	if !near(math.Remainder(lon-wantLon, fullTurn), none, within) ||
		!near(lat, wantLat, within) {
		t.Errorf("%v, %v; want %v, %v", lon, lat, wantLon, wantLat)
	}
	lon0, lat0 := flat.Place(x, y)
	if near(lon, lon0, within) && near(lat, lat0, within) {
		t.Errorf("the distortion at the reference pixel is none: %v, %v",
			lon, lat)
	}
}

// The real cutout's pixels go to the sky and come back through its AP and
// BP to within the picked rounding: the fit's own error, which the paper
// calls an approximation. It is held on every pixel of the 29 by 29
// cutout, far from the reference pixel.
func TestARealCutoutComesBackThroughItsReverseCoefficients(t *testing.T) {
	_, sky := realSIP(t)
	within := picked(t, "sip-real-roundtrip")
	for y := firstPixel; y <= cutoutSide; y++ {
		for x := firstPixel; x <= cutoutSide; x++ {
			lon, lat := sky.Place(x, y)
			backX, backY, seen := sky.Pixel(lon, lat)
			if !seen || !near(backX, x, within) ||
				!near(backY, y, within) {
				t.Fatalf("%v, %v came back %v, %v", x, y, backX, backY)
			}
		}
	}
}

// forwardCards are a SIP header's A and B of no terms, and the cards
// given after them.
func forwardCards(more ...[]string) [][]string {
	both := [][]string{coefficients("A", sipOrder),
		coefficients("B", sipOrder)}
	return append(both, more...)
}

// the SIP cards each refusal is held on, by the words it says.
func brokenSIP() map[string][][]string {
	rawOrder := []string{card("A_ORDER", "2.5")}
	badTerm := []string{card("A_1_1", "'x'")}
	badBack := []string{card("AP_0_1", "'x'")}
	across, up := coefficients("AP", sipOrder), coefficients("BP", sipOrder)
	return map[string][][]string{
		"no A_ORDER card": {coefficients("B", sipOrder)},
		"no B_ORDER card": {coefficients("A", sipOrder)},
		"A_ORDER is 1": {coefficients("A", lowOrder),
			coefficients("B", sipOrder)},
		"B_ORDER is 10": {coefficients("A", sipOrder),
			coefficients("B", highOrder)},
		"not a whole":      {rawOrder, coefficients("B", sipOrder)},
		"A_1_1 is":         forwardCards(badTerm),
		"no BP_ORDER card": forwardCards(across),
		"no AP_ORDER card": forwardCards(up),
		"AP_ORDER is 1": forwardCards(coefficients("AP", lowOrder),
			up),
		"AP_0_1 is": forwardCards(badBack, across, up),
	}
}

// Anti-tests: SIP that is not read is refused, by name: orders out of
// range or not whole, coefficients that are not numbers, a missing order,
// and half a reverse.
func TestSIPNotReadIsRefused(t *testing.T) {
	for want, cards := range brokenSIP() {
		all := tangent("", "-SIP")
		for _, each := range cards {
			all = append(all, each...)
		}
		_, err := fits.SkyOf(headerOf(t, all...))
		if !errors.Is(err, fits.Refused()) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// Anti-tests: SIP on one axis alone, on a CAR projection, and under an
// alternate key is refused, saying where it is read.
func TestSIPInTheWrongPlaceIsRefused(t *testing.T) {
	one := []string{card("CTYPE1", "'RA---TAN-SIP'"),
		card("CTYPE2", "'DEC--TAN'"), card("CRPIX1", "51"),
		card("CRPIX2", "51"), card("CRVAL1", "10"), card("CRVAL2", "0"),
		card("CDELT1", "-0.01"), card("CDELT2", "0.01")}
	car := []string{card("CTYPE1", "'GLON-CAR-SIP'"),
		card("CTYPE2", "'GLAT-CAR-SIP'"), card("CRPIX1", "51"),
		card("CRPIX2", "51"), card("CRVAL1", "10"), card("CRVAL2", "0"),
		card("CDELT1", "-0.01"), card("CDELT2", "0.01")}
	for _, cards := range [][]string{one, car} {
		_, err := fits.SkyOf(headerOf(t, cards...))
		refusedSaying(t, err, "SIP in")
	}
	keyed := headerOf(t, tangent("B", "-SIP")...)
	_, err := fits.SkyOfAlternate(keyed, "B")
	refusedSaying(t, err, "SIP in")
}

// alternates is a header whose primary system and alternate systems all
// differ: the primary is a TAN grid at 10, 0 whose cards are each wrong
// for the alternates, B is a TAN grid at 200, 30 in a matrix of PC and
// CDELT, C is a grid turned a quarter by CROTA2, and D is a grid whose
// matrix is a CD.
func alternates(t *testing.T) *fits.Header {
	t.Helper()
	cards := append(tangent("", ""), card("CD1_1", "0.5"),
		card("CROTA2", "45"), card("CUNIT1", "'arcsec'"),
		card("RADESYS", "'FK4'"), card("EQUINOX", "1950"),
		card("LONPOLE", "90"))
	pixelX, pixelY := fmt.Sprint(shiftedX), fmt.Sprint(shiftedY)
	valueLon, valueLat := fmt.Sprint(shiftedLon), fmt.Sprint(shiftedLat)
	cards = append(cards,
		card("CTYPE1B", "'RA---TAN'"), card("CTYPE2B", "'DEC--TAN'"),
		card("CRPIX1B", pixelX), card("CRPIX2B", pixelY),
		card("CRVAL1B", valueLon), card("CRVAL2B", valueLat),
		card("CDELT1B", "-0.02"), card("CDELT2B", "0.02"),
		card("PC1_1B", "0"), card("PC1_2B", "1"), card("PC2_1B", "1"),
		card("PC2_2B", "0"), card("CUNIT1B", "'deg'"),
		card("RADESYSB", "'ICRS'"), card("EQUINOXB", "2000"),
		card("LONPOLEB", "180"))
	cards = append(cards,
		card("CTYPE1C", "'GLON-CAR'"), card("CTYPE2C", "'GLAT-CAR'"),
		card("CRPIX1C", "51"), card("CRPIX2C", "51"),
		card("CRVAL1C", "10"), card("CRVAL2C", "0"),
		card("CDELT1C", "-0.01"), card("CDELT2C", "0.01"),
		card("CROTA2C", "90"))
	cards = append(cards,
		card("CTYPE1D", "'GLON-CAR'"), card("CTYPE2D", "'GLAT-CAR'"),
		card("CRPIX1D", "51"), card("CRPIX2D", "51"),
		card("CRVAL1D", "10"), card("CRVAL2D", "0"),
		card("CD1_1D", "0"), card("CD1_2D", "-0.01"), card("CD2_1D", "-0.01"),
		card("CD2_2D", "0"))
	return headerOf(t, cards...)
}

// skyAt is the sky of a header's alternate system of a key, or the test
// stops.
func skyAt(t *testing.T, header *fits.Header, key string) *fits.Sky {
	t.Helper()
	sky, err := fits.SkyOfAlternate(header, key)
	if err != nil {
		t.Fatal(key, err)
	}
	return sky
}

// An alternate system is read from the cards that end in its key, and
// the primary is not touched. Here the alternates' own cards are good
// and the primary's are the ones a reader would refuse, so a reader that
// took one for the other refuses or lands elsewhere. B's reference pixel
// is its reference value. Its PC turns the grid a quarter, so a pixel 20
// along its first axis lies north of it by the arctangent of 20 pixels
// at 0.02 degrees, 0.4 degrees' worth, on the same longitude. C's CROTA2
// turns its grid a quarter and D's CD does it directly, so a pixel 100
// along the row lies a degree south, as the existing tests have them.
func TestAnAlternateSystemIsReadFromItsKey(t *testing.T) {
	header := alternates(t)
	within := picked(t, "degree-rounding")
	shifted := skyAt(t, header, "B")
	lon, lat := shifted.Place(shiftedX, shiftedY)
	if !near(lon, shiftedLon, within) || !near(lat, shiftedLat, within) {
		t.Errorf("B's reference pixel: %v, %v", lon, lat)
	}
	lon, lat = shifted.Place(shiftedX+pixelsUp, shiftedY)
	slope := math.Atan(radians(cutoutDeg))
	north := shiftedLat + degrees(slope)
	if !near(lon, shiftedLon, within) || !near(lat, north, within) {
		t.Errorf("B along its row: %v, %v; want 200, %v", lon, lat, north)
	}
	byCROTA, byCD := skyAt(t, header, "C"), skyAt(t, header, "D")
	if shifted.Frame() != fits.Equatorial || byCD.Frame() != fits.Galactic {
		t.Errorf("B is %v and D is %v", shifted.Frame(), byCD.Frame())
	}
	for key, sky := range map[string]*fits.Sky{"C": byCROTA, "D": byCD} {
		lon, lat := sky.Place(centre+along, centre)
		if !near(lon, reference, within) || !near(lat, -along*step, within) {
			t.Errorf("%s along its row: %v, %v", key, lon, lat)
		}
	}
	if _, err := fits.SkyOf(header); !errors.Is(err, fits.Refused()) {
		t.Errorf("the primary, whose cards are refused, gave %v", err)
	}
}

// radians is an angle in degrees, in radians.
func radians(angle float64) float64 { return angle * math.Pi / halfTurn }

// degrees is an angle in radians, in degrees.
func degrees(angle float64) float64 { return angle * halfTurn / math.Pi }

// The primary is as it was: read with no key it is the grid its own
// cards give, whatever alternates the header holds.
func TestThePrimaryIsUntouchedByAlternates(t *testing.T) {
	cards := append(tangent("", ""), tangent("B", "")...)
	far := fmt.Sprint(farLon)
	cards = append(cards, card("CRVAL1B", far))
	header := headerOf(t, cards...)
	within := picked(t, "degree-rounding")
	primary, err := fits.SkyOf(header)
	if err != nil {
		t.Fatal(err)
	}
	lon, _ := primary.Place(centre, centre)
	altLon, _ := skyAt(t, header, "B").Place(centre, centre)
	if !near(lon, reference, within) || !near(altLon, farLon, within) {
		t.Errorf("the primary %v, the alternate %v", lon, altLon)
	}
}

// brokenKeys are the keys and systems refused, by the words said.
func brokenKeys() map[string]string {
	return map[string]string{
		"":   "not one capital letter",
		"a":  "not one capital letter",
		"AB": "not one capital letter",
		"1":  "not one capital letter",
		"@":  "not one capital letter",
		"[":  "not one capital letter",
		"Z":  "no CTYPE1Z and CTYPE2Z",
		"E":  "CUNIT1E",
		"F":  "RADESYSF",
		"G":  "equinox",
		"H":  "LONPOLE",
	}
}

// Anti-tests: a key that is not one capital letter is refused, so is a
// key whose system the header lacks, saying which cards, and so is each
// card under a key that this package refuses under none: a unit, a
// reference system, an equinox and a pole, and a real system that is not
// a sky.
func TestAnAlternateKeyOrSystemNotReadIsRefused(t *testing.T) {
	cards := tangent("", "")
	for _, key := range []string{"E", "F", "G", "H"} {
		cards = append(cards, tangent(key, "")...)
	}
	cards = append(cards, card("CUNIT1E", "'arcsec'"),
		card("RADESYSF", "'FK4'"), card("EQUINOXG", "1950"),
		card("LONPOLEH", "90"))
	header := headerOf(t, cards...)
	for key, want := range brokenKeys() {
		_, err := fits.SkyOfAlternate(header, key)
		if !errors.Is(err, fits.Refused()) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("key %q: %v, which does not say %q", key, err, want)
		}
	}
	file, err := os.Open("testdata/spherex-qr3-d2.header")
	if err != nil {
		t.Fatal(err)
	}
	spherex, err := fits.ReadHeader(file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fits.SkyOfAlternate(spherex, "A")
	refusedSaying(t, err, "LINEAR")
}

// The capital letters at the ends of the range are keys: A and Z.
func TestTheFirstAndLastLettersAreKeys(t *testing.T) {
	cards := append(tangent("A", ""), tangent("Z", "")...)
	header := headerOf(t, cards...)
	for _, key := range []string{"A", "Z"} {
		skyAt(t, header, key)
	}
}

// The data the image test's two pixels take, in bytes, defined.
const imageData = 8 // defined: two single floats

// An image gives its alternate systems as its header does: its own key's
// system, and a refusal of one that is not a sky.
func TestAnImageGivesItsAlternateSystems(t *testing.T) {
	cards := append([]string{card("SIMPLE", "T"), card("BITPIX", "-32"),
		card("NAXIS", "2"), card("NAXIS1", "2"), card("NAXIS2", "1")},
		tangent("B", "")...)
	file := fileOf(cards, make([]byte, imageData))
	read, err := fits.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	sky, err := read.SkyAlternate("B")
	if err != nil {
		t.Fatal(err)
	}
	lon, _ := sky.Place(centre, centre)
	if !near(lon, reference, picked(t, "degree-rounding")) {
		t.Errorf("the alternate's reference pixel is at %v", lon)
	}
	_, err = opened(t, "spherex-qr3-d2").SkyAlternate("A")
	refusedSaying(t, err, "LINEAR")
}

// The numbers of the ninth order example, each defined by the working.
const (
	mostSIP = 9      // defined: the most order of a polynomial
	ninthX  = 61.26  // defined: where the plain grid has the ninth order example
	ninthY  = 71.512 // defined: its second axis
)

// The orders at the ends of the paper's range are read: 2 and 9. At
// order 9 the terms of the highest powers are read and applied, worked
// by hand at the pixel 10 along and 20 up. A_9_0 1e-10 is 1e-10 times
// 10 to the 9th, 0.1. A_5_4 1e-11 is 1e-11 times 10 to the 5th times 20
// to the 4th, 1.6e10, 0.16. So f is 0.26. B_0_9 1e-12 is 1e-12 times 20
// to the 9th, 5.12e11, 0.512, and g is 0.512. So 61, 71 lies where the
// plain grid has 61.26, 71.512.
func TestTheLeastAndMostOrdersAreRead(t *testing.T) {
	sip := distorted(t, coefficients("A", mostSIP, "9_0", "1e-10", "5_4",
		"1e-11"), coefficients("B", mostSIP, "0_9", "1e-12"))
	wantLon, wantLat := plain(t).Place(ninthX, ninthY)
	lon, lat := sip.Place(centre+pixelsOut, centre+pixelsUp)
	within := picked(t, "degree-rounding")
	if !near(lon, wantLon, within) || !near(lat, wantLat, within) {
		t.Errorf("%v, %v; want %v, %v", lon, lat, wantLon, wantLat)
	}
	distorted(t, coefficients("A", sipOrder), coefficients("B", mostSIP))
	distorted(t, coefficients("A", mostSIP), coefficients("B", sipOrder))
}
