package fits_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

// The values the integer array tests store, each defined.
const (
	byteLow      = 0                      // defined: the first stored byte
	byteHigh     = 200                    // defined: the second stored byte
	byteBlank    = 255                    // defined: the third stored byte, and the TNULL
	signedZero   = -128                   // defined: the TZERO of a signed byte
	signedHigh   = 72                     // defined: 200 less 128
	byteColumn   = 3                      // defined: the bytes of the byte column
	longWidth    = 16                     // defined: two longs
	longColumn   = 2                      // defined: the longs of the long column
	longZero     = 9223372036854775808    // defined: the TZERO of an unsigned long, 2^63
	integerWidth = byteColumn + longWidth // defined: the bytes of a row
)

// integerCards are the cards of a table of one row of two columns of
// many whole numbers: three bytes, signed by a TZERO of -128 and with a
// TNULL of 255, and two longs, unsigned by a TZERO of 2^63.
func integerCards() []string {
	longs := fmt.Sprint(uint64(longZero))
	return []string{card("XTENSION", "'BINTABLE'"), card("BITPIX", "8"),
		card("NAXIS", "2"), card("NAXIS1", fmt.Sprint(integerWidth)),
		card("NAXIS2", "1"), card("PCOUNT", "0"), card("GCOUNT", "1"),
		card("TFIELDS", "2"),
		card("TTYPE1", "'bytes'"), card("TFORM1", "'3B'"),
		card("TZERO1", fmt.Sprint(signedZero)),
		card("TNULL1", fmt.Sprint(byteBlank)),
		card("TTYPE2", "'longs'"), card("TFORM2", "'2K'"),
		card("TZERO2", longs)}
}

// integerRow is the one row: bytes 0, 200 and 255, and the longs least
// and none.
func integerRow() []byte {
	var data bytes.Buffer
	data.Write([]byte{byteLow, byteHigh, byteBlank})
	binary.Write(&data, binary.BigEndian, []int64{math.MinInt64, none})
	return data.Bytes()
}

// the test: a column of many bytes and one of many longs are read by
// Floats, scaled by their TZERO, which signs the bytes and unsigns the
// longs, a TNULL as not a number; the longs are the least unsigned and
// 2^63.
func TestFloatsReadsBytesAndLongs(test *testing.T) {
	file := tableFile(integerCards(), integerRow())
	table := tabled(test, file)
	nan := math.NaN()
	readsAs(test, table, firstRow, "bytes", []float64{signedZero,
		signedHigh, nan})
	readsAs(test, table, firstRow, "longs", []float64{none, longZero})
	if column, err := table.Column("longs"); err != nil ||
		column.Count() != longColumn {
		test.Errorf("the longs counted %v, %v", column, err)
	}
}
