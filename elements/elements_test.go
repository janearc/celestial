package elements_test

import (
	"math"
	"testing"

	"github.com/janearc/celestial/elements"
	"github.com/janearc/celestial/measure"
)

// inDaltons is a mass as a number of daltons.
func inDaltons(mass measure.Mass) float64 {
	return mass.Over(measure.Daltons(1))
}

// weightsOf is the package's weights, or the test stops.
func weightsOf(test *testing.T) map[string]measure.Mass {
	test.Helper()
	weights, err := elements.Weights()
	if err != nil {
		test.Fatal(err)
	}
	return weights
}

// An element of one stable isotope weighs what AME 2020 says that atom
// weighs, read straight from table I, so the sum has nothing to round.
func TestOneIsotopeIsItsOwnWeight(test *testing.T) {
	weights := weightsOf(test)
	for symbol, daltons := range map[string]float64{
		"Na": 22.9897692820, // ame-2020 table I, line 532
		"Al": 26.98153841,   // line 585
	} {
		got := inDaltons(weights[symbol])
		if math.Abs(got-daltons) > 1e-9 {
			test.Errorf("%s weighs %v daltons, want %v", symbol, got,
				daltons)
		}
	}
}

// The weights agree with the standard atomic weights to the places those
// are printed. The standard weights here are recalled, not read: IUPAC's
// abridged table, a cross-check and never the source. Terrestrial and
// solar isotopes differ by less than these places for every element here.
func TestWeightsAgreeWithTheStandardWeights(test *testing.T) {
	weights := weightsOf(test)
	for symbol, standard := range map[string]struct{ value, places float64 }{
		"H":  {1.008, 0.001},
		"C":  {12.011, 0.001},
		"O":  {15.999, 0.001},
		"Na": {22.990, 0.001},
		"Mg": {24.305, 0.001},
		"Al": {26.982, 0.001},
		"Si": {28.085, 0.001},
		"S":  {32.06, 0.01},
		"Ca": {40.078, 0.001},
		"Ti": {47.867, 0.001},
		"Cr": {51.996, 0.001},
		"Fe": {55.845, 0.001},
		"Ni": {58.693, 0.001},
	} {
		got := inDaltons(weights[symbol])
		if math.Abs(got-standard.value) > standard.places {
			test.Errorf("%s weighs %v daltons, standard %v", symbol, got,
				standard.value)
		}
	}
	if len(weights) != 13 {
		test.Errorf("%d elements weighed, want the 13 transcribed",
			len(weights))
	}
}

// Anti-test: a caller who changes the weights it was given changes no
// one else's.
func TestWeightsAreTheCallers(test *testing.T) {
	first := weightsOf(test)
	first["Fe"] = measure.Daltons(1)
	delete(first, "Ni")
	again := weightsOf(test)
	if inDaltons(again["Fe"]) < 55 {
		test.Errorf("iron changed for the next caller: %v",
			inDaltons(again["Fe"]))
	}
	if _, kept := again["Ni"]; !kept {
		test.Error("nickel went missing for the next caller")
	}
}
