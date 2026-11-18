package fits_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/janearc/celestial/fits"
)

// The sizes the walk tests write, each defined by the working.
const (
	twoTo32      = "4294967296"          // defined: 2^32, which squared wraps an int64 to none
	twoTo62      = "4611686018427387904" // defined: 2^62, which doubled wraps an int64 negative
	backStep     = "-5760"               // defined: a PCOUNT that took a walk back two blocks
	allAxes      = 999                   // defined: the most axes the standard allows
	tooManyAxes  = "1000"                // defined: one axis more
	farAxes      = "1000000000000000000" // defined: a NAXIS no slice can be made of
	blockText    = "2880"                // defined: a PCOUNT of a block, which a primary does not add
	blockBytes   = 2880                  // defined: the bytes of the crafted header's block
	crossPast    = "reaching past"       // defined: what the walk's refusal says
	dataPast     = "data past"           // defined: what a size's refusal says
	notACount    = "not a count"         // defined: what a PCOUNT or GCOUNT's refusal says
	noTableAfter = "no binary table"     // defined: what a file that ends in the walk says
)

// sized is a crafted IMAGE extension's size: its axes, as written, its
// PCOUNT and GCOUNT when they are given, and its NAXIS when it is not
// the count of the axes.
type sized struct {
	axes   []string
	pcount string
	gcount string
	naxis  string
	data   []byte
	said   string
	// primary makes the HDU the primary array, which has no PCOUNT or
	// GCOUNT to count.
	primary bool
}

// sizedCards are the cards of an IMAGE extension of one byte a pixel
// with the axes and counts of a sized, in an order a header may have.
func sizedCards(each sized) []string {
	naxis := each.naxis
	if naxis == "" {
		naxis = fmt.Sprint(len(each.axes))
	}
	first := card("XTENSION", "'IMAGE'")
	if each.primary {
		first = card("SIMPLE", "T")
	}
	cards := []string{first, card("BITPIX", "8"), card("NAXIS", naxis)}
	for i, axis := range each.axes {
		key := fmt.Sprintf("NAXIS%d", i+firstAxis)
		cards = append(cards, card(key, axis))
	}
	if each.pcount != "" {
		cards = append(cards, card("PCOUNT", each.pcount))
	}
	if each.gcount != "" {
		cards = append(cards, card("GCOUNT", each.gcount))
	}
	return cards
}

// firstAxis is the number NAXIS counts its axes from. It's defined.
const firstAxis = 1

// ones are some axes of one.
func ones(count int) []string {
	axes := strings.Repeat("1,", count-firstAxis) + "1"
	return strings.Split(axes, ",")
}

// craftedFile is a sized's IMAGE extension, and after it a table.
func craftedFile(each sized) []byte {
	crafted := hdu(sizedCards(each), each.data)
	return append(crafted, tableExt(tableName)...)
}

// sizes are the crafted headers, each followed in its file by a table
// that a walk which stepped over it correctly finds: each with the words
// the refusal says, or none when the walk is to find the table.
func sizes(limit int64) map[string]sized {
	atLimit := fmt.Sprint(limit)
	pastLimit := fmt.Sprint(limit + oneRow)
	room := fmt.Sprint(limit - blockBytes)
	half := fmt.Sprint(limit / pair)
	return map[string]sized{
		"a product that wraps to none":     {axes: []string{twoTo32, twoTo32}, said: dataPast},
		"a product that wraps negative":    {axes: []string{twoTo62, "2"}, said: dataPast},
		"an axis of none hides the wrap":   {axes: []string{twoTo32, twoTo32, "0"}},
		"groups past the limit":            {axes: []string{twoTo32}, gcount: twoTo32, said: dataPast},
		"a heap past the limit":            {axes: []string{"1", "1"}, pcount: atLimit, said: dataPast},
		"a heap to the limit with no data": {axes: []string{"0", "1"}, pcount: atLimit, said: crossPast},
		"a heap past the limit alone":      {axes: []string{"0", "1"}, pcount: pastLimit, said: notACount},
		"a negative PCOUNT":                {axes: []string{"0", "1"}, pcount: backStep, said: notACount},
		"a fractional PCOUNT":              {axes: []string{"0", "1"}, pcount: "1.5", said: notACount},
		"a PCOUNT that is no number":       {axes: []string{"0", "1"}, pcount: "'x'", said: "not a number"},
		"a primary has no PCOUNT to add":   {axes: []string{"1", "1"}, pcount: blockText, primary: true, data: make([]byte, oneRow)},
		"a GCOUNT that is not a number":    {axes: []string{"1", "1"}, gcount: "NaN", said: notACount},
		"a negative GCOUNT":                {axes: []string{"1", "1"}, gcount: "-1", said: notACount},
		"groups to the limit":              {axes: ones(plane), gcount: atLimit, said: crossPast},
		"a product to the limit":           {axes: []string{"2", half}, said: crossPast},
		"data one past the limit":          {axes: []string{pastLimit}, said: dataPast},
		"data to the limit":                {axes: []string{atLimit}, said: crossPast},
		"data to the end of the walk":      {axes: []string{room}, said: noTableAfter},
		"the most axes":                    {axes: ones(allAxes), data: make([]byte, oneRow)},
		"one axis more":                    {axes: ones(allAxes + oneRow), naxis: tooManyAxes, said: "NAXIS 1000"},
		"a NAXIS no slice holds":           {axes: []string{"1"}, naxis: farAxes, said: "NAXIS 1e+18"},
		"a fractional NAXIS":               {axes: []string{"1", "1"}, naxis: "2.5", said: "NAXIS 2.5"},
		"a negative NAXIS":                 {axes: []string{"1"}, naxis: "-1", said: "NAXIS -1"},
	}
}

// plane is the axes of an image. It's defined.
const plane = 2

// the anti-test: a header whose sizes wrap an int64, go negative, pass
// what a walk reaches, or are not counts, is refused saying so, where a
// walk that took the wrapped size stepped over the wrong bytes, back to
// a header it had read, or made a slice of a NAXIS no slice holds. A
// walk to the limit lands on it, and one past it is refused; a zero axis
// makes the data none however the other axes wrap; and the most axes the
// standard allows are read. Each file ends in a table, found when the
// walk steps over the crafted HDU as it should.
func TestASizeThatWrapsOrWalksBackIsRefused(test *testing.T) {
	limit := int64(picked(test, "file-bytes-limit"))
	for why, each := range sizes(limit) {
		file := craftedFile(each)
		table, err := tabledWithin(test, bytes.NewReader(file))
		switch {
		case each.said == "" && (err != nil || table == nil):
			test.Errorf("%s: the table was not found: %v", why, err)
		case each.said != "":
			if err == nil {
				test.Errorf("%s: read", why)
				continue
			}
			refusedSaying(test, err, each.said)
		}
	}
}

// the anti-test: the walk that opens an image and the walk that opens
// an HDU by name refuse a crafted size as the walk that opens a table
// does: one that takes the walk past what it reaches, one that is not a
// count, and a NAXIS that is not a count of axes.
func TestTheOtherWalksRefuseACraftedSizeToo(test *testing.T) {
	limit := int64(picked(test, "file-bytes-limit"))
	atLimit := fmt.Sprint(limit)
	for why, each := range map[string]sized{
		"a heap to the limit": {axes: []string{"0", "1"}, pcount: atLimit,
			said: crossPast},
		"a negative PCOUNT": {axes: []string{"0", "1"}, pcount: backStep,
			said: notACount},
		"a NAXIS no slice holds": {axes: []string{"1"}, naxis: farAxes,
			said: "NAXIS 1e+18"},
	} {
		file := craftedFile(each)
		_, err := openedWithin(test, file)
		if err == nil {
			test.Errorf("%s: Open read", why)
		}
		refusedSaying(test, err, each.said)
		_, err = fits.OpenNamed(bytes.NewReader(file), "NOPE")
		refusedSaying(test, err, each.said)
	}
}
