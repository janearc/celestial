package fits_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/janearc/celestial/fits"
)

// The values the extension tests store, each defined.
const (
	imageName    = "IMAGE"    // defined: the first image extension's EXTNAME
	otherName    = "VARIANCE" // defined: the second image extension's EXTNAME
	tableName    = "EPSF"     // defined: the table extension's EXTNAME
	firstStored  = 1          // defined: the first image's first pixel
	secondStored = 2          // defined: the first image's second pixel
	otherStored  = 3          // defined: the second image's first pixel
	repeatStored = 9          // defined: the repeated name's pixels
	tableStored  = 7          // defined: the table's one int
	tableRow     = 4          // defined: the bytes of the table's one row
)

// imageExt is an IMAGE extension of one row of single floats, with the
// cards given after the usual ones.
func imageExt(after []string, values ...float32) []byte {
	var data bytes.Buffer
	binary.Write(&data, binary.BigEndian, values)
	across := fmt.Sprint(len(values))
	cards := []string{card("XTENSION", "'IMAGE'"), card("BITPIX", "-32"),
		card("NAXIS", "2"), card("NAXIS1", across), card("NAXIS2", "1"),
		card("PCOUNT", "0"), card("GCOUNT", "1")}
	return hdu(append(cards, after...), data.Bytes())
}

// named is the card that names an HDU.
func named(name string) []string {
	return []string{card("EXTNAME", "'"+name+"'")}
}

// tableExt is a BINTABLE extension of one row of one int, called by an
// EXTNAME card.
func tableExt(name string) []byte {
	var data bytes.Buffer
	binary.Write(&data, binary.BigEndian, int32(tableStored))
	cards := []string{card("XTENSION", "'BINTABLE'"), card("BITPIX", "8"),
		card("NAXIS", "2"), card("NAXIS1", "4"), card("NAXIS2", "1"),
		card("PCOUNT", "0"), card("GCOUNT", "1"), card("TFIELDS", "1"),
		card("TTYPE1", "'value'"), card("TFORM1", "'J'"),
		card("EXTNAME", "'"+name+"'")}
	return hdu(cards, data.Bytes())
}

// manyHDUs is a file of an empty primary and then, called: an image, a
// second image, a table, an image of the first's name again, and an
// image whose EXTNAME is a number.
func manyHDUs() []byte {
	primary := hdu([]string{card("SIMPLE", "T"), card("BITPIX", "8"),
		card("NAXIS", "0")}, nil)
	var file bytes.Buffer
	for _, each := range [][]byte{primary,
		imageExt(named(imageName), firstStored, secondStored),
		imageExt(named(otherName), otherStored, otherStored),
		tableExt(tableName),
		imageExt(named(imageName), repeatStored, repeatStored),
		imageExt([]string{card("EXTNAME", "5")}, repeatStored)} {
		file.Write(each)
	}
	return file.Bytes()
}

// the test: an image is opened by the name of its HDU, whichever HDU
// comes first in the file, and the first of two with a name is the one
// taken; a table is opened by its name, and the walk steps over the
// HDUs before it.
func TestAnExtensionIsOpenedByName(test *testing.T) {
	file := bytes.NewReader(manyHDUs())
	for name, want := range map[string]float64{imageName: firstStored,
		otherName: otherStored} {
		read, err := fits.OpenNamed(file, name)
		if err != nil {
			test.Fatal(name, err)
		}
		values, err := read.Row(row)
		if err != nil || values[first] != want {
			test.Errorf("%s read %v, %v, not %g first", name, values, err,
				want)
		}
	}
	table, err := fits.OpenTableNamed(file, tableName)
	if err != nil {
		test.Fatal(err)
	}
	reader, column := cell(test, table, firstRow, "value")
	if got, _, err := reader.Int(column); err != nil || got != tableStored {
		test.Errorf("the table read %d, %v", got, err)
	}
}

// the anti-test: a name no HDU has is refused, and the refusal says the
// names there are; a file whose HDUs have no names says none.
func TestANameNoHDUHasIsRefused(test *testing.T) {
	file := bytes.NewReader(manyHDUs())
	_, err := fits.OpenNamed(file, "NOPE")
	refusedSaying(test, err, `no HDU named "NOPE"`)
	refusedSaying(test, err, "are IMAGE, VARIANCE, EPSF, IMAGE")
	_, err = fits.OpenTableNamed(file, "NOPE")
	refusedSaying(test, err, "are IMAGE, VARIANCE, EPSF, IMAGE")
	bare := bytes.NewReader(imageExt(nil, firstStored))
	_, err = fits.OpenNamed(bare, imageName)
	refusedSaying(test, err, "are none")
}

// the anti-test: an HDU of the name asked for that is the wrong kind is
// refused, saying so: a table asked for as an image and an image asked
// for as a table.
func TestAnHDUOfTheWrongKindIsRefused(test *testing.T) {
	file := bytes.NewReader(manyHDUs())
	_, err := fits.OpenNamed(file, tableName)
	refusedSaying(test, err, `"EPSF" holds no two-dimensional image`)
	_, err = fits.OpenTableNamed(file, imageName)
	refusedSaying(test, err, `"IMAGE" is no binary table`)
}

// the anti-test: an HDU before the name that cannot be stepped over, a
// header cut before its END, and the named HDU itself when it is broken,
// are refused with their own reasons.
func TestABrokenHDUOnTheWayToANameIsRefused(test *testing.T) {
	nothing := hdu([]string{card("SIMPLE", "T"), card("NAXIS", "0")}, nil)
	_, err := fits.OpenNamed(bytes.NewReader(nothing), imageName)
	refusedSaying(test, err, "without BITPIX")
	cut := nothing[:shortHeader]
	_, err = fits.OpenNamed(bytes.NewReader(cut), imageName)
	refusedSaying(test, err, "END")
	badCards := append([]string{card("XTENSION", "'IMAGE'"),
		card("BITPIX", "12"), card("NAXIS", "2"), card("NAXIS1", "1"),
		card("NAXIS2", "1")}, named(imageName)...)
	badImage := bytes.NewReader(hdu(badCards, nil))
	_, err = fits.OpenNamed(badImage, imageName)
	refusedSaying(test, err, "BITPIX 12")
	tableCards := []string{card("XTENSION", "'BINTABLE'"),
		card("BITPIX", "8"), card("NAXIS", "2"), card("NAXIS1", "4"),
		card("NAXIS2", "1"), card("EXTNAME", "'EPSF'")}
	rows := make([]byte, tableRow)
	badTable := bytes.NewReader(hdu(tableCards, rows))
	_, err = fits.OpenTableNamed(badTable, tableName)
	refusedSaying(test, err, "TFIELDS")
}
