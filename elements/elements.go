// Package elements is each element's mean atomic mass in solar-system
// matter: its stable isotopes' masses, as AME 2020 measures them,
// weighted by their shares of the element's atoms, as Lodders, Palme and
// Gail (2009) give them for the solar system 4.56 Ga ago.
//
// It turns abundances by number, as the Sun's are published, into
// fractions by mass. Every mass and share is read by name from the
// research data, which says where each was printed.
package elements

import (
	"fmt"
	"sync"

	"github.com/janearc/celestial/measure"
	"github.com/janearc/celestial/research"
)

// The package's own numbers, each defined or picked.
const (
	none  = 0.0 // defined: no mass, no share
	whole = 100 // defined: all of an element's atoms, in atom percent
	// carbon12 is a carbon 12 atom's mass in daltons. Defined: the dalton
	// is a twelfth of it, so it is not measured and not in the research
	// data.
	carbon12 = 12
	// nearMass is how far an atom's mass may sit from its mass number.
	// Defined by physics: binding takes under one percent, so a nuclide
	// of A nucleons weighs within one dalton of A for every A here.
	nearMass = 1
	// shareLeeway is how far an element's printed shares may sum from
	// 100. Picked: table 10 prints three to six figures, and hydrogen's
	// two shares make 100.00004.
	shareLeeway = 0.001
)

// element is one element this package weighs.
type element struct {
	symbol  string // as the periodic table writes it
	name    string // as the research data names it
	numbers []int  // its stable isotopes' mass numbers
}

// stable is the elements weighed, with their stable isotopes as Lodders,
// Palme and Gail's table 10 lists them.
func stable() []element {
	return []element{
		{symbol: "H", name: "hydrogen", numbers: []int{1, 2}},
		{symbol: "C", name: "carbon", numbers: []int{12, 13}},
		{symbol: "O", name: "oxygen", numbers: []int{16, 17, 18}},
		{symbol: "Na", name: "sodium", numbers: []int{23}},
		{symbol: "Mg", name: "magnesium", numbers: []int{24, 25, 26}},
		{symbol: "Al", name: "aluminium", numbers: []int{27}},
		{symbol: "Si", name: "silicon", numbers: []int{28, 29, 30}},
		{symbol: "S", name: "sulfur", numbers: []int{32, 33, 34, 36}},
		{symbol: "Ca", name: "calcium",
			numbers: []int{40, 42, 43, 44, 46, 48}},
		{symbol: "Ti", name: "titanium",
			numbers: []int{46, 47, 48, 49, 50}},
		{symbol: "Cr", name: "chromium",
			numbers: []int{50, 52, 53, 54}},
		{symbol: "Fe", name: "iron", numbers: []int{54, 56, 57, 58}},
		{symbol: "Ni", name: "nickel",
			numbers: []int{58, 60, 61, 62, 64}},
	}
}

// isotope is one nuclide: its mass number, mass and share of the atoms.
type isotope struct {
	number  int
	daltons float64
	percent float64
}

// isotopesOf reads an element's isotopes from the research data. Carbon
// 12's mass is the dalton's definition, not a reading.
func isotopesOf(each element) []isotope {
	nuclides := make([]isotope, len(each.numbers))
	for i, number := range each.numbers {
		daltons := float64(carbon12)
		if each.name != "carbon" || number != carbon12 {
			daltons = research.Value(fmt.Sprintf("%s-%d-daltons",
				each.name, number))
		}
		nuclides[i] = isotope{number: number, daltons: daltons,
			percent: research.Value(fmt.Sprintf("%s-%d-percent",
				each.name, number))}
	}
	return nuclides
}

// weights is every element weighed once, with why it could not be.
var weights = sync.OnceValues(func() (map[string]measure.Mass, error) {
	masses := map[string]measure.Mass{}
	for _, each := range stable() {
		daltons, err := meanOf(isotopesOf(each))
		if err != nil {
			return nil, fmt.Errorf("elements: %s: %w", each.symbol,
				err)
		}
		masses[each.symbol] = measure.Daltons(daltons)
	}
	return masses, nil
})

// Weights is each element's mean atomic mass, keyed by its symbol.
func Weights() (map[string]measure.Mass, error) {
	read, err := weights()
	if err != nil {
		return nil, err
	}
	kept := make(map[string]measure.Mass, len(read))
	for symbol, mass := range read {
		kept[symbol] = mass
	}
	return kept, nil
}

// meanOf is the isotopes' masses in daltons, weighted by their shares.
//
// meanOf refuses no isotopes, an atom more than a dalton from its mass
// number, a share outside none to all, and shares that do not make the
// whole.
func meanOf(nuclides []isotope) (float64, error) {
	if len(nuclides) == 0 {
		return none, fmt.Errorf("no isotopes")
	}
	weighted, shares := none, none
	for _, nuclide := range nuclides {
		number := float64(nuclide.number)
		if !(nuclide.daltons > number-nearMass &&
			nuclide.daltons < number+nearMass) {
			return none, fmt.Errorf("mass number %d at %v daltons",
				nuclide.number, nuclide.daltons)
		}
		if !(nuclide.percent > none && nuclide.percent <= whole) {
			return none, fmt.Errorf("mass number %d at %v percent",
				nuclide.number, nuclide.percent)
		}
		weighted += nuclide.daltons * nuclide.percent
		shares += nuclide.percent
	}
	if !(shares > whole-shareLeeway && shares < whole+shareLeeway) {
		return none, fmt.Errorf("shares that make %v percent", shares)
	}
	return weighted / shares, nil
}
