package hdf5

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	theirs "github.com/scigolib/hdf5"
)

// Values is what a dataset or an attribute holds: its shape, and its
// elements as the one kind they are.
type Values struct {
	shape    []uint64
	floats   []float64
	integers []int64
	texts    []string
}

// exact is the size from which a float64 no longer holds every integer:
// 2^53. Defined by the 53-bit significand of IEEE 754's binary64.
const exact = 1 << 53

// Read is the values of the dataset at a path such as strain/Strain. A
// path that is not there, one that is no dataset, and a dataset their
// package does not read each give an error and no values.
func (file *File) Read(path string) (*Values, error) {
	found, err := file.resolve(path)
	if err != nil {
		return nil, err
	}
	dataset, isDataset := found.(*theirs.Dataset)
	if !isDataset {
		return nil, fmt.Errorf("hdf5: not that kind of value: "+
			"%q is no dataset", path)
	}
	held, err := valuesOf(dataset)
	if err != nil {
		return nil, fmt.Errorf("hdf5: reading %q: %w", path, err)
	}
	return held, nil
}

// valuesOf reads a dataset whole, as the kind its datatype's class says.
func valuesOf(dataset *theirs.Dataset) (*Values, error) {
	shape, err := dataset.Shape()
	if err != nil {
		return nil, err
	}
	kind, err := dataset.Datatype()
	if err != nil {
		return nil, err
	}
	held := &Values{shape: shape}
	switch kind.Class {
	case theirs.ClassFloat:
		held.floats, err = floatsOf(dataset)
	case theirs.ClassInteger:
		held.integers, err = integersOf(dataset)
	case theirs.ClassString:
		held.texts, err = textsOf(dataset, kind.VariableString)
	default:
		err = fmt.Errorf("a dataset of class %v is not read",
			kind.Class)
	}
	if err != nil {
		return nil, err
	}
	return held, nil
}

// never is elements as a slice that is never nil, so that a kind with no
// elements is told from another kind.
func never[Element any](elements []Element) []Element {
	if elements == nil {
		return []Element{}
	}
	return elements
}

// floatsOf reads a float dataset.
func floatsOf(dataset *theirs.Dataset) ([]float64, error) {
	floats, err := dataset.Read()
	if err != nil {
		return nil, err
	}
	return never(floats), nil
}

// integersOf reads an integer dataset. Their package gives integers as
// float64 alone.
func integersOf(dataset *theirs.Dataset) ([]int64, error) {
	floats, err := dataset.Read()
	if err != nil {
		return nil, err
	}
	return wholeNumbers(floats)
}

// wholeNumbers is floats as the integers they were read from. One of
// 2^53 or more cannot be told from its neighbours, and is refused.
func wholeNumbers(floats []float64) ([]int64, error) {
	integers := make([]int64, noBytes, len(floats))
	for place, value := range floats {
		if math.Abs(value) >= exact {
			return nil, fmt.Errorf("integer %d reads as %g, "+
				"too large to be exact", place, value)
		}
		integers = append(integers, int64(value))
	}
	return integers, nil
}

// textsOf reads a string dataset. Their ReadStrings refuses a string of
// variable length, so its bytes are read and made text here, without the
// zero bytes that end them.
func textsOf(dataset *theirs.Dataset, variable bool) ([]string, error) {
	if !variable {
		texts, err := dataset.ReadStrings()
		if err != nil {
			return nil, err
		}
		return never(texts), nil
	}
	raw, err := dataset.ReadVLenBytes()
	if err != nil {
		return nil, err
	}
	texts := make([]string, noBytes, len(raw))
	for _, each := range raw {
		texts = append(texts, strings.TrimRight(string(each), "\x00"))
	}
	return texts, nil
}

// Attribute is the values of an attribute of the dataset at a path, such
// as Xspacing of strain/Strain. A path or a name that is not there gives
// an error and no values. The attributes of a group are not read.
func (file *File) Attribute(path, name string) (*Values, error) {
	found, err := file.resolve(path)
	if err != nil {
		return nil, err
	}
	dataset, isDataset := found.(*theirs.Dataset)
	if !isDataset {
		return nil, fmt.Errorf("hdf5: the attributes of a group "+
			"are not read: %q", path)
	}
	names, err := dataset.ListAttributes()
	if err != nil {
		return nil, fmt.Errorf("hdf5: reading %q: %w", path, err)
	}
	if !slices.Contains(names, name) {
		return nil, fmt.Errorf("hdf5: not found: %q of %q", name, path)
	}
	value, err := dataset.ReadAttribute(name)
	if err != nil {
		return nil, fmt.Errorf("hdf5: reading %q of %q: %w", name, path,
			err)
	}
	return attributeOf(value)
}

// attributeOf is an attribute's value as Values. Their package gives it
// as any: one integer, float or text, or a slice of them. A slice of
// nothing has no kind to be read as, and is refused.
func attributeOf(value any) (*Values, error) {
	given := reflect.ValueOf(value)
	held := &Values{shape: []uint64{}}
	each := []reflect.Value{given}
	if given.Kind() == reflect.Slice {
		held.shape = []uint64{uint64(given.Len())}
		each = make([]reflect.Value, given.Len())
		for place := range each {
			each[place] = given.Index(place)
		}
	}
	if len(each) == noBytes {
		return nil, errors.New("hdf5: an attribute of no elements " +
			"is not read")
	}
	for _, one := range each {
		if err := held.take(one); err != nil {
			return nil, err
		}
	}
	return held, nil
}

// take adds one element to the values, as the kind it is. An unsigned
// integer too large for an int64, and any other kind, are refused.
func (held *Values) take(one reflect.Value) error {
	switch {
	case one.CanInt():
		held.integers = append(held.integers, one.Int())
	case one.CanUint() && one.Uint() <= math.MaxInt64:
		held.integers = append(held.integers, int64(one.Uint()))
	case one.CanFloat():
		held.floats = append(held.floats, one.Float())
	case one.Kind() == reflect.String:
		held.texts = append(held.texts, one.String())
	default:
		return fmt.Errorf("hdf5: an attribute's %v is not read", one)
	}
	return nil
}

// Shape is the sizes of the values' dimensions. A scalar has none.
func (held *Values) Shape() []uint64 { return slices.Clone(held.shape) }

// Floats is the values as floats, in file order. Values of another kind
// give an error and no floats.
func (held *Values) Floats() ([]float64, error) {
	if held.floats == nil {
		return nil, errors.New("hdf5: not that kind of value: " +
			"not floats")
	}
	return held.floats, nil
}

// Integers is the values as integers, in file order. Values of another
// kind give an error and no integers.
func (held *Values) Integers() ([]int64, error) {
	if held.integers == nil {
		return nil, errors.New("hdf5: not that kind of value: " +
			"not integers")
	}
	return held.integers, nil
}

// Texts is the values as texts, in file order. Values of another kind
// give an error and no texts.
func (held *Values) Texts() ([]string, error) {
	if held.texts == nil {
		return nil, errors.New("hdf5: not that kind of value: " +
			"not texts")
	}
	return held.texts, nil
}
