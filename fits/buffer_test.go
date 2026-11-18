package fits_test

import (
	"bytes"
	"fmt"
	"testing"
)

// The crafted widths the buffer tests write, each defined.
const (
	hugeRow     = 9000000000000000000      // defined: a row of nearly the most an int64 holds
	hugeForm    = "'9000000000000000000A'" // defined: a text column that wide
	gigabyteRow = 1000000000               // defined: a row of a gigabyte
	gigabyteFor = "'125000000D'"           // defined: 125 million doubles, a gigabyte
	pastInt64   = "9223372036854775808"    // defined: 2^63, the first length no int64 holds
	farPast     = "1e30"                   // defined: a length far past any int64
	rowsPerRead = 4                        // defined: the rows a read of the wide table takes
	wideRows    = 10                       // defined: the rows of the wide table
	lastOfFirst = 3                        // defined: the last row of the first read
)

// the anti-test: a header that asks for a row too wide to read is
// refused when the table opens, saying so, and not when a read of a cell
// makes a buffer of it: a row of nearly 2^63 bytes, which a read once
// failed to allocate with a panic; a row of a gigabyte, which a read
// once allocated before it failed; and lengths no int64 holds.
func TestARowWiderThanTheBufferIsRefused(test *testing.T) {
	for why, broken := range map[string]refusal{
		"nearly 2^63 bytes": {oneColumn(hugeForm, oneRow, hugeRow),
			"wider than the 67108864"},
		"a gigabyte": {oneColumn(gigabyteFor, oneRow, gigabyteRow),
			"wider than the 67108864"},
		"2^63 bytes": {oneColumn("'A'", oneRow, oneRow,
			card("NAXIS1", pastInt64)), "NAXIS1 is not a length"},
		"1e30 bytes": {oneColumn("'A'", oneRow, oneRow,
			card("NAXIS1", farPast)), "NAXIS1 is not a length"},
	} {
		file := bytes.NewReader(hdu(broken.cards, nil))
		_, err := tabledWithin(test, file)
		if err == nil {
			test.Errorf("%s: opened", why)
			continue
		}
		refusedSaying(test, err, broken.said)
	}
}

// the test: a row as wide as the buffer opens, and a byte more is
// refused, at the picked size.
func TestARowTheWidthOfTheBufferOpens(test *testing.T) {
	most := int(picked(test, "read-buffer-bytes"))
	form := fmt.Sprintf("'%dA'", most)
	cards := oneColumn(form, oneRow, most)
	file := bytes.NewReader(hdu(cards, nil))
	if _, err := tabledWithin(test, file); err != nil {
		test.Errorf("a row of %d bytes gave %v", most, err)
	}
	form = fmt.Sprintf("'%dA'", most+oneRow)
	cards = oneColumn(form, oneRow, most+oneRow)
	file = bytes.NewReader(hdu(cards, nil))
	_, err := tabledWithin(test, file)
	refusedSaying(test, err, "wider than the 67108864")
}

// sparse is a file whose cards are real and whose data is zeros as far
// as it is read: a wide table without its bytes. It counts its reads.
type sparse struct {
	head  []byte
	reads int
}

// ReadAt gives the cards, then zeros, and counts the read.
func (file *sparse) ReadAt(into []byte, at int64) (int, error) {
	file.reads++
	clear(into)
	if at < int64(len(file.head)) {
		copy(into, file.head[at:])
	}
	return len(into), nil
}

// the test: a read of rows too wide to take 4096 at once takes as many
// as the buffer holds. Rows a quarter of the buffer wide are read four
// to a read: the first four rows are one read, and the fifth is another.
func TestAReadTakesTheRowsTheBufferHolds(test *testing.T) {
	width := int(picked(test, "read-buffer-bytes")) / rowsPerRead
	form := fmt.Sprintf("'%dA'", width)
	cards := oneColumn(form, wideRows, width)
	file := &sparse{head: hdu(cards, nil)}
	table, err := tabledWithin(test, file)
	if err != nil {
		test.Fatal(err)
	}
	file.reads = noReads
	for _, index := range []int64{firstRow, secondRow, lastOfFirst} {
		row, column := cell(test, table, index, "value")
		if text, err := row.Text(column); text != "" || err != nil {
			test.Fatalf("row %d holds %q, %v", index, text, err)
		}
	}
	if file.reads != oneRead {
		test.Errorf("the first four rows took %d reads", file.reads)
	}
	row, column := cell(test, table, rowsPerRead, "value")
	if _, err := row.Text(column); err != nil || file.reads != twoReads {
		test.Errorf("the fifth row took %d reads, %v", file.reads, err)
	}
}
