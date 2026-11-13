package elements

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// iron56 is an iron 56 atom as the research data has it, whole.
func iron56() isotope {
	return isotope{number: 56, daltons: 55.93493554, percent: whole}
}

// Anti-test: every refusal fires, each for its own reason, and a refused
// element weighs nothing.
func TestEveryRefusalFires(test *testing.T) {
	far, none0, over, short := iron56(), iron56(), iron56(), iron56()
	far.daltons = 54
	none0.percent = none
	over.percent = 101
	short.percent = 99
	for why, nuclides := range map[string][]isotope{
		"no isotopes":     nil,
		"54 daltons":      {far},
		"0 percent":       {none0},
		"101 percent":     {over},
		"make 99 percent": {short},
	} {
		mean, err := meanOf(nuclides)
		if err == nil || mean != none {
			test.Errorf("%s was taken: %v", why, mean)
			continue
		}
		if !strings.Contains(err.Error(), why) {
			test.Errorf("%s said %q", why, err)
		}
	}
}

// Every isotope the package lists is in the research data, mass and
// share, and every element's shares make the whole.
func TestEveryListedIsotopeIsRead(test *testing.T) {
	for _, each := range stable() {
		if _, err := meanOf(isotopesOf(each)); err != nil {
			test.Errorf("%s: %v", each.symbol, err)
		}
	}
}

// The weighted mean lies between the lightest and heaviest isotope,
// whatever the shares, so long as they make the whole.
func TestTheMeanLiesAmongItsIsotopes(test *testing.T) {
	rapid.Check(test, func(trial *rapid.T) {
		count := rapid.IntRange(1, 6).Draw(trial, "isotopes")
		cuts := make([]float64, count-1)
		for i := range cuts {
			cuts[i] = rapid.Float64Range(0.001, 99.999).Draw(trial, "cut")
		}
		cuts = append(cuts, none, whole)
		slices.Sort(cuts)
		nuclides := make([]isotope, count)
		lightest, heaviest := 1e9, none
		for i := range nuclides {
			share := cuts[i+1] - cuts[i]
			if share <= none {
				trial.Skip("two cuts at one place")
			}
			number := rapid.IntRange(1, 250).Draw(trial, "mass number")
			// an atom a little under or over its mass number, as real
			// atoms are, and never a whole dalton away.
			offset := rapid.Float64Range(-0.999, 0.999).Draw(trial,
				"offset")
			mass := float64(number) + offset
			nuclides[i] = isotope{number: number, daltons: mass,
				percent: share}
			lightest, heaviest = min(lightest, mass), max(heaviest, mass)
		}
		mean, err := meanOf(nuclides)
		if err != nil {
			trial.Fatalf("refused: %v", err)
		}
		if mean < lightest-1e-9 || mean > heaviest+1e-9 {
			trial.Fatalf("mean %v outside %v to %v", mean, lightest,
				heaviest)
		}
	})
}
