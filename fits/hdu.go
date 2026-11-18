package fits

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// errEnded is what a walk gives when the file ends. Each caller says in
// its own words what was not there.
var errEnded = errors.New("the file ended")

// walker steps through the HDUs of a file, in order.
type walker struct {
	file io.ReaderAt
	at   int64
}

// next is the header of the next HDU, and where its data begins. At the
// end of the file it is errEnded. The walk is left at the data: past
// steps over it.
func (walk *walker) next() (*Header, int64, error) {
	section := io.NewSectionReader(walk.file, walk.at,
		math.MaxInt64-walk.at)
	header, err := ReadHeader(section)
	if errors.Is(err, io.EOF) {
		return nil, noBytes, errEnded
	}
	if err != nil {
		return nil, noBytes, err
	}
	walk.at += headerSize(section)
	return header, walk.at, nil
}

// past steps over the data of the HDU the walk is at, which takes so
// many bytes before its padding, none or more and no more than maxFile.
// It refuses a step to past maxFile.
//
// Each header the walk reads takes a block or more, and no step is less
// than none, so the walk only goes on: it cannot stand still or go back.
func (walk *walker) past(size int64) error {
	if walk.at+padded(size) > maxFile {
		return fmt.Errorf("%w: HDUs reaching past the %d bytes a "+
			"file is read to", errRefused, int64(maxFile))
	}
	walk.at += padded(size)
	return nil
}

// named is the header, and where the data begins, of the first HDU whose
// EXTNAME is a name. It refuses a name no HDU has, and says the names
// the file's HDUs do have.
func named(file io.ReaderAt, name string) (*Header, int64, error) {
	walk := &walker{file: file}
	var names []string
	for {
		header, at, err := walk.next()
		if errors.Is(err, errEnded) {
			return nil, noBytes, notNamed(name, names)
		}
		if err != nil {
			return nil, noBytes, err
		}
		if called, err := header.Text("EXTNAME"); err == nil {
			if called == name {
				return header, at, nil
			}
			names = append(names, called)
		}
		size, err := sizeOf(header)
		if err != nil {
			return nil, noBytes, err
		}
		if err := walk.past(size); err != nil {
			return nil, noBytes, err
		}
	}
}

// notNamed is the refusal of a name no HDU has, saying the names the
// file's HDUs do have, or a word for there being none. An HDU whose
// EXTNAME is not a string, a number say, has no name here and is not
// listed.
func notNamed(name string, names []string) error {
	have := "none"
	if len(names) != noNames {
		have = strings.Join(names, ", ")
	}
	return fmt.Errorf("%w: no HDU named %q; the HDUs named are %s",
		errRefused, name, have)
}

// noNames is no HDU named. It's defined.
const noNames = 0
