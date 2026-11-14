package hdf5_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/janearc/celestial/hdf5"
	"pgregory.net/rapid"
)

// halved is how much of the file a truncated copy keeps. Defined: half.
const halved = 2

// opening is what NewFile makes of some bytes, whole.
func opening(raw []byte) (*hdf5.File, error) {
	size := int64(len(raw))
	return hdf5.NewFile(bytes.NewReader(raw), size)
}

// The words this package's own refusals carry. A refusal their package
// makes carries theirs.
const (
	notFound    = "hdf5: not found"
	notThatKind = "hdf5: not that kind of value"
	ofAGroup    = "hdf5: the attributes of a group are not read"
)

// says is whether an error is one and holds the words.
func says(err error, words string) bool {
	return err != nil && strings.Contains(err.Error(), words)
}

// refused fails the test unless opening some bytes gave an error and no
// file; a file it did give is closed.
func refused(test *testing.T, what string, raw []byte) {
	test.Helper()
	file, err := opening(raw)
	if file == nil && err != nil {
		return
	}
	test.Errorf("%s read as a file: %v, %v", what, file, err)
	if file != nil {
		file.Close()
	}
}

// mutated is the strain file with a mutation's bytes written over it.
func mutated(test *testing.T, want mutation) []byte {
	test.Helper()
	raw := bytes.Clone(fileBytes(test))
	for _, write := range want.Changes {
		copy(raw[write.At:], write.Bytes)
	}
	return raw
}

// The anti-test: each field of the real file changed to a value that
// contradicts the file, or that their package does not read, is refused
// when the file is opened, and gives no file.
func TestAChangedFileIsRefused(test *testing.T) {
	for _, want := range expectations(test).Mutations {
		refused(test, want.Why, mutated(test, want))
	}
}

// The anti-test: the superblock a byte short, its end of file address
// written as that length, is refused, and gives no file.
func TestASuperblockAByteShortIsRefused(test *testing.T) {
	super := expectations(test).Superblock
	short := super.Length - one
	raw := bytes.Clone(fileBytes(test)[:short])
	binary.LittleEndian.PutUint64(raw[super.EndAt:], uint64(short))
	refused(test, "the superblock a byte short", raw)
}

// The property: the real file with any one byte changed opens or is
// refused, and every read of it gives what it reads or refuses and gives
// nothing; none panics.
func TestAnyByteOfTheFileChangedNeverPanics(test *testing.T) {
	want := expectations(test)
	rapid.Check(test, changing{raw: fileBytes(test), strain: want.Strain,
		reads: want.EveryRead}.check)
}

// changing changes a drawn byte of the real file and reads it.
type changing struct {
	raw    []byte
	strain string
	reads  reads
}

// check draws the byte and its new value, then reads all it can.
func (changes changing) check(test *rapid.T) {
	raw := bytes.Clone(changes.raw)
	at := rapid.IntRange(firstValue, len(raw)-one).Draw(test, "at")
	raw[at] = rapid.Byte().Draw(test, "byte")
	file, err := opening(raw)
	if (file == nil) == (err == nil) {
		test.Fatalf("opened: %v, %v", file, err)
	}
	if err != nil {
		return
	}
	defer file.Close()
	for _, path := range changes.reads.Members {
		names, err := file.Members(path)
		either(test, path, names, err)
	}
	for _, path := range changes.reads.Datasets {
		values, err := file.Read(path)
		readEvery(test, path, values, err)
	}
	for _, name := range changes.reads.Attributes {
		values, err := file.Attribute(changes.strain, name)
		readEvery(test, name, values, err)
	}
}

// readEvery holds a read to giving values or refusing, and its values,
// read as every kind, to the same.
func readEvery(test *rapid.T, what string, values *hdf5.Values,
	err error) {
	if (values == nil) == (err == nil) {
		test.Fatalf("%s: %v, %v", what, values, err)
	}
	if err != nil {
		return
	}
	floats, err := values.Floats()
	either(test, what+" as floats", floats, err)
	integers, err := values.Integers()
	either(test, what+" as integers", integers, err)
	texts, err := values.Texts()
	either(test, what+" as texts", texts, err)
}

// either fails a draw whose read gave both a result and an error, or
// neither.
func either[Element any](test *rapid.T, what string, got []Element,
	err error) {
	if (got == nil) == (err == nil) {
		test.Fatalf("%s: gave %v and %v", what, got, err)
	}
}

// stingy is a reader that gives no bytes and says nothing of why.
type stingy struct{}

// ReadAt gives nothing, and no error.
func (stingy) ReadAt([]byte, int64) (int, error) { return noneRead, nil }

// broken is a reader that fails.
type broken struct{}

// ReadAt gives nothing, and its failure.
func (broken) ReadAt([]byte, int64) (int, error) {
	return noneRead, errBroken
}

// noneRead is the bytes a reader that gives nothing gives. Defined.
const noneRead = 0

// errBroken is a reader's own failure.
var errBroken = errors.New("the reader is broken")

// The anti-test: a reader that gives fewer bytes than are asked for is
// its own error, the file cut short, and one that fails is its failure;
// neither gives a file.
func TestAFailingReaderIsItsOwnError(test *testing.T) {
	size := int64(len(fileBytes(test)))
	if file, err := hdf5.NewFile(stingy{}, size); file != nil ||
		!errors.Is(err, io.ErrUnexpectedEOF) {
		test.Errorf("a stingy reader: %v, %v", file, err)
	}
	if file, err := hdf5.NewFile(broken{}, size); file != nil ||
		!errors.Is(err, errBroken) {
		test.Errorf("a broken reader: %v, %v", file, err)
	}
}

// The anti-test: no bytes, words, less than a signature, half the file,
// a signature alone and a negative size each give an error and no File.
func TestWhatIsNoFileIsRefused(test *testing.T) {
	want := expectations(test)
	raw := fileBytes(test)
	refused(test, "no bytes", nil)
	refused(test, "words", []byte(want.NotHDF5))
	refused(test, "less than a signature", []byte(want.TooShort))
	refused(test, "half a file", raw[:len(raw)/halved])
	refused(test, "a signature alone", raw[:want.Signature])
	if file, err := hdf5.NewFile(bytes.NewReader(raw),
		-int64(one)); err == nil || file != nil {
		test.Errorf("a file of less than no bytes read: %v", file)
	}
}

// The anti-test: a byte changed inside the strain's last chunk, a
// hundred bytes from the file's end, is found by the chunk's checksum or
// by its inflation; the strain is refused, and gives no values. The rest
// of the file still reads.
func TestADamagedChunkIsRefused(test *testing.T) {
	want := expectations(test)
	raw := bytes.Clone(fileBytes(test))
	raw[len(raw)-want.FlippedFrom] ^= flipped
	file := opened(test, raw)
	if values, err := file.Read(want.Strain); err == nil ||
		values != nil {
		test.Errorf("the damaged strain read: %v, %v", values, err)
	}
	read(test, file, "meta/Detector")
}

// flipped is every bit of a byte, turned. Defined.
const flipped = 0xff

// The anti-test: a path or an attribute the file does not have is not
// found, and gives no values.
func TestWhatIsNotThereIsNotFound(test *testing.T) {
	want := expectations(test)
	file := opened(test, fileBytes(test))
	for _, path := range want.NotPaths {
		if values, err := file.Read(path); !says(err, notFound) ||
			values != nil {
			test.Errorf("%q read: %v, %v", path, values, err)
		}
		if names, err := file.Members(path); !says(err, notFound) ||
			names != nil {
			test.Errorf("%q has members: %v", path, names)
		}
		if values, err := file.Attribute(path, "Xstart"); !says(err,
			notFound) || values != nil {
			test.Errorf("%q has an Xstart: %v", path, values)
		}
	}
	for _, name := range want.NotAttrs {
		if values, err := file.Attribute(want.Strain, name); !says(err,
			notFound) || values != nil {
			test.Errorf("the strain's %q read: %v, %v", name, values, err)
		}
	}
}

// The anti-test: values read as a kind they are not are refused; a group
// is no dataset, nor a dataset a group; and a group's attributes are not
// read.
func TestTheWrongKindIsRefused(test *testing.T) {
	want := expectations(test)
	file := opened(test, fileBytes(test))
	names := read(test, file, "quality/simple/DQShortnames")
	if got, err := names.Floats(); !says(err, notThatKind) ||
		got != nil {
		test.Errorf("names read as floats: %v", got)
	}
	strain := read(test, file, want.Strain)
	if got, err := strain.Texts(); !says(err, notThatKind) ||
		got != nil {
		test.Errorf("the strain read as text: %v", got)
	}
	if got, err := strain.Integers(); !says(err, notThatKind) ||
		got != nil {
		test.Errorf("the strain read as integers: %v", got)
	}
	if values, err := file.Read("meta"); !says(err, notThatKind) ||
		values != nil {
		test.Errorf("a group read as a dataset: %v, %v", values, err)
	}
	if got, err := file.Members(want.Strain); err == nil || got != nil {
		test.Errorf("the strain has members: %v", got)
	}
	if values, err := file.Attribute("meta", "Xstart"); !says(err,
		ofAGroup) || values != nil {
		test.Errorf("a group's attribute read: %v, %v", values, err)
	}
}

// The test: opening a file makes one copy of it in the temporary
// directory, and closing the file removes it. The anti-test: bytes that
// are refused leave no copy behind.
func TestCloseRemovesTheCopy(test *testing.T) {
	test.Setenv("TMPDIR", test.TempDir())
	file, err := opening(fileBytes(test))
	if err != nil {
		test.Fatal(err)
	}
	if got := copies(test); got != one {
		test.Errorf("an open file has %d copies", got)
	}
	if err := file.Close(); err != nil || copies(test) != nothingLeft {
		test.Errorf("closed: %v, with %d copies left", err, copies(test))
	}
	refused(test, "words", []byte(expectations(test).NotHDF5))
	if got := copies(test); got != nothingLeft {
		test.Errorf("a refused file left %d copies", got)
	}
}

// The anti-test: with no temporary directory to copy into, the real file
// gives an error and no File.
func TestNowhereToCopyIsRefused(test *testing.T) {
	test.Setenv("TMPDIR", test.TempDir()+"/not-made")
	refused(test, "the file, with nowhere to copy it", fileBytes(test))
}

// nothingLeft is the files an emptied directory holds. Defined.
const nothingLeft = 0

// copies is how many files the temporary directory holds.
func copies(test *testing.T) int {
	test.Helper()
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		test.Fatal(err)
	}
	return len(entries)
}
