package hdf5

import (
	"math"
	"slices"
	"testing"
)

// The numbers these tests read, each defined.
const (
	lastExact = exact - 1 // defined: the largest integer wholeNumbers reads
	seven     = 7         // chosen: an integer no kind's zero value is
	half      = 0.5       // chosen: a float that is no integer
)

// The test: floats that were integers below 2^53 are those integers, in
// order, the largest and its negative among them.
func TestWholeNumbersBelowTwoToThe53rdAreExact(test *testing.T) {
	want := []int64{noBytes, -seven, lastExact, -lastExact}
	floats := []float64{noBytes, -seven, lastExact, -lastExact}
	got, err := wholeNumbers(floats)
	if err != nil || !slices.Equal(got, want) {
		test.Errorf("%v read as %v, %v", floats, got, err)
	}
}

// The anti-test: 2^53 is what a float64 gives for 2^53 and for 2^53+1
// alike, so it, its negative and anything larger are refused, and give no
// integers.
func TestWholeNumbersFromTwoToThe53rdAreRefused(test *testing.T) {
	for _, large := range []float64{exact, -exact, math.MaxFloat64,
		math.Inf(seven)} {
		got, err := wholeNumbers([]float64{seven, large})
		if err == nil || got != nil {
			test.Errorf("%g read as %v, %v", large, got, err)
		}
	}
}

// The test: an attribute's value is read as the kind it is, a scalar
// with no dimensions and a slice with one.
func TestAnAttributeIsItsKind(test *testing.T) {
	whole, err := attributeOf(int32(seven))
	if err != nil || !slices.Equal(whole.integers, []int64{seven}) ||
		len(whole.Shape()) != noBytes {
		test.Errorf("an int32: %v, %v", whole, err)
	}
	unsigned, err := attributeOf([]uint16{seven, seven})
	if err != nil || !slices.Equal(unsigned.integers,
		[]int64{seven, seven}) || !slices.Equal(unsigned.Shape(),
		[]uint64{uint64(len(unsigned.integers))}) {
		test.Errorf("two uint16s: %v, %v", unsigned, err)
	}
	real, err := attributeOf(float32(half))
	if err != nil || !slices.Equal(real.floats, []float64{half}) {
		test.Errorf("a float32: %v, %v", real, err)
	}
	words, err := attributeOf("H1")
	if err != nil || !slices.Equal(words.texts, []string{"H1"}) {
		test.Errorf("a text: %v, %v", words, err)
	}
}

// The anti-test: an unsigned integer too large for an int64, a kind that
// is no number or text, and a slice of nothing, which is what their
// package gives for an attribute with no elements, are each refused, and
// give no values.
func TestAnAttributeOfNoKindIsRefused(test *testing.T) {
	for _, value := range []any{uint64(math.MaxUint64), true,
		[]any{}, []bool{true}} {
		got, err := attributeOf(value)
		if err == nil || got != nil {
			test.Errorf("%v read as %v, %v", value, got, err)
		}
	}
}

// The test: an unsigned integer of exactly math.MaxInt64 is read as that
// integer. With the anti-test above, which refuses math.MaxUint64, the two
// pin the edge.
func TestAnUnsignedIntegerAtTheEdgeIsRead(test *testing.T) {
	got, err := attributeOf(uint64(math.MaxInt64))
	if err != nil || got == nil ||
		!slices.Equal(got.integers, []int64{math.MaxInt64}) {
		test.Errorf("an unsigned %d: %v, %v", uint64(math.MaxInt64), got, err)
	}
}

// The test: no elements are still a slice, so that a dataset of no
// floats reads as floats; and elements are left as they are.
func TestNoElementsAreStillASlice(test *testing.T) {
	if got := never[float64](nil); got == nil || len(got) != noBytes {
		test.Errorf("no floats are %v", got)
	}
	given := []string{"H1"}
	if got := never(given); !slices.Equal(got, given) {
		test.Errorf("%v became %v", given, got)
	}
}
