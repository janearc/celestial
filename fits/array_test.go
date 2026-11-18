package fits_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/janearc/celestial/fits"
)

// The values the array tests store, each defined.
const (
	gridValues  = 6     // defined: the singles of the grid column
	gridFirst   = 1     // defined: the first single the grid stores
	gridAcross  = 2     // defined: the grid's first axis
	gridDown    = 3     // defined: the grid's second axis
	gridScale   = 2     // defined: the grid's TSCAL
	gridZero    = 1     // defined: the grid's TZERO
	shortCount  = 3     // defined: the shorts of the shorts column
	shortScale  = 0.5   // defined: the shorts' TSCAL
	shortNone   = -1    // defined: the shorts' TNULL
	shortMiddle = 10    // defined: the first row's first short
	shortLast   = 30    // defined: the first row's last short
	plainEdge   = 1e300 // defined: a double past a single's reach
	arrayWidth  = 64    // defined: 24 + 6 + 24 + 2 + 4 + 4 bytes a row
	flagCount   = 2     // defined: the logicals of the flags column
	textAxis    = 2     // defined: the name column's axes, each two characters
	textChars   = 4     // defined: the characters of the name column
)

// arrayCards are the cards of a table of columns of many values: a grid
// of singles in a shape, scaled; shorts with a TNULL, scaled; doubles
// with no shape; logicals; four characters of text in a shape; and one
// int.
func arrayCards() []string {
	return []string{card("XTENSION", "'BINTABLE'"), card("BITPIX", "8"),
		card("NAXIS", "2"), card("NAXIS1", fmt.Sprint(arrayWidth)),
		card("NAXIS2", "2"), card("PCOUNT", "0"), card("GCOUNT", "1"),
		card("TFIELDS", "6"),
		card("TTYPE1", "'grid'"), card("TFORM1", "'6E'"),
		card("TDIM1", "'(2,3)'"), card("TSCAL1", fmt.Sprint(gridScale)),
		card("TZERO1", fmt.Sprint(gridZero)),
		card("TTYPE2", "'shorts'"), card("TFORM2", "'3I'"),
		card("TNULL2", fmt.Sprint(shortNone)),
		card("TSCAL2", fmt.Sprint(shortScale)),
		card("TTYPE3", "'plain'"), card("TFORM3", "'3D'"),
		card("TTYPE4", "'flags'"), card("TFORM4", "'2L'"),
		card("TTYPE5", "'name'"), card("TFORM5", "'4A'"),
		card("TDIM5", "' ( 2 , 2 ) '"),
		card("TTYPE6", "'one'"), card("TFORM6", "'J'")}
}

// arrayRows are the two rows of the array table. The first holds the
// grid 1 to 6, shorts with a null between two values, three doubles,
// two logicals, text and an int. The second holds a grid from none to
// five with a NaN in it, shorts that are all null, and zeros.
func arrayRows() []byte {
	var data bytes.Buffer
	for i := range gridValues {
		binary.Write(&data, binary.BigEndian, float32(i+gridFirst))
	}
	shorts := []int16{shortMiddle, shortNone, shortLast}
	binary.Write(&data, binary.BigEndian, shorts)
	doubles := []float64{singleValue, doubleValue, plainEdge}
	binary.Write(&data, binary.BigEndian, doubles)
	data.Write([]byte{flagByte, falseByte})
	data.WriteString("abcd")
	binary.Write(&data, binary.BigEndian, int32(intStored))
	for i := range gridValues {
		value := float32(i)
		if i == thirdRow {
			value = float32(math.NaN())
		}
		binary.Write(&data, binary.BigEndian, value)
	}
	nulls := []int16{shortNone, shortNone, shortNone}
	binary.Write(&data, binary.BigEndian, nulls)
	binary.Write(&data, binary.BigEndian, make([]float64, shortCount))
	data.Write([]byte{flagByte, flagByte})
	data.WriteString("wxyz")
	binary.Write(&data, binary.BigEndian, int32(intStored))
	return data.Bytes()
}

// arrayTable is the array table, opened, or the test stops.
func arrayTable(test *testing.T) *fits.Table {
	test.Helper()
	file := tableFile(arrayCards(), arrayRows())
	return tabled(test, file)
}

// holdsShape fails the test unless a column's shape is the dims given.
func holdsShape(test *testing.T, table *fits.Table, name string,
	dims ...int) {
	test.Helper()
	column, err := table.Column(name)
	if err != nil {
		test.Errorf("%s: %v", name, err)
		return
	}
	if !slices.Equal(column.Dims(), dims) {
		test.Errorf("%s is shaped %v, not %v", name, column.Dims(), dims)
	}
}

// the test: each column's shape is its TDIM's axes, or one axis of its
// values when it has none, a text column's in characters; a TDIM may be
// written with spaces inside it; and the shape given is a copy.
func TestAColumnsShapeIsItsTDIM(test *testing.T) {
	table := arrayTable(test)
	holdsShape(test, table, "grid", gridAcross, gridDown)
	holdsShape(test, table, "shorts", shortCount)
	holdsShape(test, table, "plain", shortCount)
	holdsShape(test, table, "flags", flagCount)
	holdsShape(test, table, "name", textAxis, textAxis)
	holdsShape(test, table, "one", singleCell)
	column, _ := table.Column("grid")
	column.Dims()[firstRow] = noSuchRow
	if got := column.Dims(); got[firstRow] != gridAcross {
		test.Errorf("a change to Dims changed the column: %v", got)
	}
}

// readsAs fails the test unless a cell's Floats are the values given,
// a NaN agreeing with a NaN.
func readsAs(test *testing.T, table *fits.Table, index int64, name string,
	want []float64) {
	test.Helper()
	row, column := cell(test, table, index, name)
	got, err := row.Floats(column)
	if err != nil || len(got) != len(want) {
		test.Fatalf("%s of row %d read %v, %v", name, index, got, err)
	}
	for i := range want {
		if got[i] != want[i] && !(math.IsNaN(got[i]) &&
			math.IsNaN(want[i])) {
			test.Errorf("%s of row %d: value %d is %g, not %g", name,
				index, i, got[i], want[i])
		}
	}
}

// the test: the values of a cell are read in the order the row stores
// them, scaled by TSCAL and TZERO, a TNULL and a NaN as not a number,
// and a column of one value gives one.
func TestACellOfManyIsReadAsFloats(test *testing.T) {
	table := arrayTable(test)
	nan := math.NaN()
	var first, second []float64
	for i := range gridValues {
		first = append(first, gridScale*float64(i+gridFirst)+gridZero)
		second = append(second, gridScale*float64(i)+gridZero)
	}
	second[thirdRow] = nan
	readsAs(test, table, firstRow, "grid", first)
	readsAs(test, table, secondRow, "grid", second)
	shorts := []float64{shortScale * shortMiddle, nan, shortScale * shortLast}
	readsAs(test, table, firstRow, "shorts", shorts)
	readsAs(test, table, secondRow, "shorts", []float64{nan, nan, nan})
	doubles := []float64{singleValue, doubleValue, plainEdge}
	readsAs(test, table, firstRow, "plain", doubles)
	readsAs(test, table, firstRow, "one", []float64{intStored})
}

// the anti-test: the single-value readers still refuse a column of many,
// and Floats refuses a column of text or of logical values.
func TestFloatsRefusesWhatHoldsNoNumbers(test *testing.T) {
	table := arrayTable(test)
	row, grid := cell(test, table, firstRow, "grid")
	_, shorts := cell(test, table, firstRow, "shorts")
	_, flags := cell(test, table, firstRow, "flags")
	_, name := cell(test, table, firstRow, "name")
	_, err := row.Float(grid)
	refusedSaying(test, err, "grid holds 6 values a row")
	_, _, err = row.Int(shorts)
	refusedSaying(test, err, "shorts holds 3 values a row")
	_, _, err = row.Logical(flags)
	refusedSaying(test, err, "flags holds 2 values a row")
	_, err = row.Floats(flags)
	refusedSaying(test, err, "flags holds no numbers")
	_, err = row.Floats(name)
	refusedSaying(test, err, "name holds no numbers")
}

// brokenShapes are the TDIM cards a column of six values is refused
// with, each with the words its refusal says.
func brokenShapes() map[string]refusal {
	return map[string]refusal{
		"a product short of the count": {[]string{card("TDIM1", "'(2,2)'")},
			"of 4 values, not the 6"},
		"a product past the count": {[]string{card("TDIM1", "'(2,4)'")},
			"passes the 6 values"},
		"an axis past what an int holds": {[]string{card("TDIM1",
			"'(99999999999999999999,2)'")}, "not a length"},
		"an axis that holds the largest int": {[]string{card("TDIM1",
			"'(9223372036854775807,2)'")}, "passes the 6 values"},
		"a product that would wrap": {[]string{card("TDIM1",
			"'(4294967296,4294967296)'")}, "passes the 6 values"},
		"no brackets":       {[]string{card("TDIM1", "'2,3'")}, "not a shape"},
		"no closing":        {[]string{card("TDIM1", "'(2,3'")}, "not a shape"},
		"no opening":        {[]string{card("TDIM1", "'2,3)'")}, "not a shape"},
		"an empty shape":    {[]string{card("TDIM1", "'()'")}, "not a length"},
		"an empty axis":     {[]string{card("TDIM1", "'(2,,3)'")}, "not a length"},
		"a word for axis":   {[]string{card("TDIM1", "'(2,x)'")}, "not a length"},
		"an axis of none":   {[]string{card("TDIM1", "'(0,6)'")}, "not a length"},
		"an axis below":     {[]string{card("TDIM1", "'(-2,-3)'")}, "not a length"},
		"a fraction":        {[]string{card("TDIM1", "'(2,3.0)'")}, "not a length"},
		"a number for TDIM": {[]string{card("TDIM1", "6")}, "TDIM1 is not"},
	}
}

// the anti-test: a TDIM that is malformed, or whose product is not the
// column's count, is refused saying which, so the table does not open.
func TestAShapeThatIsNotTheCountIsRefused(test *testing.T) {
	data := make([]byte, gridValues*singleBytes)
	for why, broken := range brokenShapes() {
		cards := oneColumn("'6E'", oneRow, len(data), broken.cards...)
		file := bytes.NewReader(hdu(cards, data))
		_, err := tabledWithin(test, file)
		if !errors.Is(err, fits.Refused()) ||
			!strings.Contains(fmt.Sprint(err), broken.said) {
			test.Errorf("%s: %v, which does not say %q", why, err,
				broken.said)
		}
	}
	chars := make([]byte, textChars)
	cards := oneColumn("'4A'", oneRow, textChars, card("TDIM1", "'(3)'"))
	file := bytes.NewReader(hdu(cards, chars))
	_, err := tabledWithin(test, file)
	refusedSaying(test, err, "not the 4")
}

// the property: whatever the shape of up to four axes, each up to four
// long, a cell of doubles stored in it is read back whole, in the order
// stored, with the shape
// the TDIM gave.
func TestAShapedCellIsReadBack(test *testing.T) {
	rapid.Check(test, shapedIsReadBack)
}

// shapedIsReadBack is the property on one drawn shape and its doubles.
func shapedIsReadBack(draw *rapid.T) {
	axes := rapid.IntRange(oneAxis, mostAxes)
	dims := rapid.SliceOfN(axes, oneAxis, mostAxes).Draw(draw, "dims")
	count := oneAxis
	written := make([]string, len(dims))
	for i, axis := range dims {
		count *= axis
		written[i] = fmt.Sprint(axis)
	}
	numbers := rapid.Float64Range(-largestValue, largestValue)
	values := rapid.SliceOfN(numbers, count, count).Draw(draw, "values")
	var data bytes.Buffer
	binary.Write(&data, binary.BigEndian, values)
	form := fmt.Sprintf("'%dD'", count)
	shape := card("TDIM1", "'("+strings.Join(written, ",")+")'")
	cards := oneColumn(form, oneRow, count*doubleBytes, shape)
	stored := hdu(cards, data.Bytes())
	table, err := fits.OpenTable(bytes.NewReader(stored))
	if err != nil {
		draw.Fatal(err)
	}
	row, err := table.Row(firstRow)
	if err != nil {
		draw.Fatal(err)
	}
	column, _ := table.Column("value")
	got, err := row.Floats(*column)
	if err != nil || !slices.Equal(got, values) ||
		!slices.Equal(column.Dims(), dims) {
		draw.Errorf("%v stored in %v was read as %v in %v, %v", values,
			dims, got, column.Dims(), err)
	}
}

// The shapes the property draws, each defined.
const (
	oneAxis     = 1 // defined: an axis is a length of one or more
	mostAxes    = 4 // defined: the longest axis, and the most axes, drawn
	doubleBytes = 8 // defined: the bytes of a double
)
