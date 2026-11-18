package fits

import (
	"fmt"
	"math"
)

// The numbers of the SIP convention, each defined by Shupe and others
// 2005, as the 2008 version 1.0 of the paper sets them out. The paper is
// cited-sources/shupe-sip-2008, and its equations 1 to 6 are what
// distortionOf and the two methods below read.
const (
	sipSuffix  = "-SIP" // defined: a CTYPE with SIP coefficients ends so
	leastOrder = 2      // defined: the least order of a polynomial
	mostOrder  = 9      // defined: the most order of a polynomial
	powersOver = 1      // defined: powers from none to the order, one more
)

// term is one term of a polynomial in two variables: a coefficient of
// the first to a power and the second to a power.
type term struct {
	acrossPower, upPower int
	coefficient          float64
}

// polynomial is a sum of terms.
type polynomial []term

// at is the polynomial's value at a point.
func (sum polynomial) at(across, up float64) float64 {
	var total float64
	for _, each := range sum {
		first := math.Pow(across, float64(each.acrossPower))
		second := math.Pow(up, float64(each.upPower))
		total += each.coefficient * first * second
	}
	return total
}

// distortion is the SIP polynomials of a header. across and up take a
// pixel's offset from the reference pixel to its distortion, as A and B
// do. backAcross and backUp take a corrected offset to the pixel's, as AP
// and BP do, and are there only when the header gives them.
type distortion struct {
	across, up         polynomial
	backAcross, backUp polynomial
	inverts            bool
}

// distortionOf is the SIP polynomials a header holds. It refuses a
// header without A_ORDER and B_ORDER, an order out of range, and a
// coefficient that is not a number. AP_ORDER and BP_ORDER come together
// or not at all.
func distortionOf(header *Header) (*distortion, error) {
	across, err := polynomialOf(header, "A")
	if err != nil {
		return nil, err
	}
	up, err := polynomialOf(header, "B")
	if err != nil {
		return nil, err
	}
	read := &distortion{across: across, up: up}
	if !header.Has("AP_ORDER") && !header.Has("BP_ORDER") {
		return read, nil
	}
	if read.backAcross, err = polynomialOf(header, "AP"); err != nil {
		return nil, err
	}
	if read.backUp, err = polynomialOf(header, "BP"); err != nil {
		return nil, err
	}
	read.inverts = true
	return read, nil
}

// polynomialOf is the polynomial a header holds under a name: A, B, AP or
// BP. Its terms are the cards NAME_i_j for i and j whole numbers with i
// plus j at most NAME_ORDER, i the power of the first variable; a term
// with no card is none.
func polynomialOf(header *Header, name string) (polynomial, error) {
	key := name + "_ORDER"
	whole, err := header.Integer(key)
	if err != nil {
		return nil, err
	}
	if whole < leastOrder || whole > mostOrder {
		return nil, fmt.Errorf("%w: %s is %d, not from %d to %d",
			errRefused, key, whole, leastOrder, mostOrder)
	}
	order := int(whole)
	var sum polynomial
	for first := range order + powersOver {
		for second := range order + powersOver - first {
			card := fmt.Sprintf("%s_%d_%d", name, first, second)
			if !header.Has(card) {
				continue
			}
			coefficient, err := header.Number(card)
			if err != nil {
				return nil, err
			}
			sum = append(sum, term{first, second, coefficient})
		}
	}
	return sum, nil
}

// distorted is a pixel's offset from the reference pixel with the
// distortion added to it, as the paper's equation 1 has it.
func (read *distortion) distorted(across, up float64) (float64, float64) {
	return across + read.across.at(across, up), up + read.up.at(across, up)
}

// corrected is the offset in the pixel grid of a corrected offset, by the
// paper's equations 5 and 6.
func (read *distortion) corrected(across, up float64) (float64, float64) {
	return across + read.backAcross.at(across, up),
		up + read.backUp.at(across, up)
}
