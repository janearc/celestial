package hdf5

import (
	"bytes"
	"errors"
	"testing"
)

// The sizes and the pattern these tests use, each chosen.
const (
	// chosen: two blocks and a half, so the last block is short.
	copyLength = 2*block + block/2
	// chosen: a prime, so the pattern does not line up with a block.
	bytePeriod = 251
	// chosen: more than noBytes, so the writer is asked for bytes.
	smallSize = 16
)

// errWriteFailed is the error the failing writer gives, and what copyTo
// must give back.
var errWriteFailed = errors.New("hdf5: the test's writer failed")

// failingWriter is a writer that takes no bytes and fails.
type failingWriter struct{}

// Write takes no bytes and gives errWriteFailed.
func (failingWriter) Write([]byte) (int, error) {
	return noBytes, errWriteFailed
}

// The test: a reader of more than one block is copied whole, each block in
// its place and the short last block included, so that the bytes are the
// source's bytes in order.
func TestCopyToCopiesMoreThanOneBlockExactly(test *testing.T) {
	source := make([]byte, copyLength)
	for place := range source {
		source[place] = byte(place % bytePeriod)
	}
	var copied bytes.Buffer
	err := copyTo(&copied, bytes.NewReader(source), copyLength)
	same := bytes.Equal(copied.Bytes(), source)
	if err != nil || !same {
		test.Errorf("copying %d bytes gave %d bytes, same %t: %v",
			len(source), copied.Len(), same, err)
	}
}

// The anti-test: a writer that fails is its own failure, so copyTo gives
// an error that is that writer's error, and not a stand-in for it.
func TestAFailingWriterIsItsOwnFailure(test *testing.T) {
	source := bytes.NewReader(make([]byte, smallSize))
	err := copyTo(failingWriter{}, source, smallSize)
	if !errors.Is(err, errWriteFailed) {
		test.Errorf("a failing writer gave %v, not %v", err, errWriteFailed)
	}
}
