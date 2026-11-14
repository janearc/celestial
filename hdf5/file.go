package hdf5

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	theirs "github.com/scigolib/hdf5"
)

// File is an HDF5 file, opened by scigolib's reader from a copy of the
// caller's bytes.
type File struct {
	held *theirs.File
	copy string
}

// The sizes a copy is made with, and what a search that finds nothing
// gives.
const (
	noBytes  = 0       // defined: a count of nothing
	block    = 1 << 20 // chosen: a mebibyte is copied at a time
	notThere = -1      // defined by slices.IndexFunc: no such element
)

// NewFile opens the size bytes of a reader as an HDF5 file. Bytes that
// are no HDF5 file, or one their package does not read, give its error
// and no File. Close the File when done with it.
func NewFile(reader io.ReaderAt, size int64) (*File, error) {
	if size < noBytes {
		return nil, fmt.Errorf("hdf5: a file of %d bytes", size)
	}
	name, err := copied(reader, size)
	if err != nil {
		return nil, err
	}
	held, err := theirs.Open(name)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("hdf5: %w", err),
			os.Remove(name))
	}
	return &File{held: held, copy: name}, nil
}

// copied writes the size bytes of a reader to a temporary file and gives
// its name. Their package opens a file by name alone; when it opens a
// reader, this copy goes.
func copied(reader io.ReaderAt, size int64) (string, error) {
	file, err := os.CreateTemp("", "celestial-*.hdf5")
	if err != nil {
		return "", fmt.Errorf("hdf5: copying the file: %w", err)
	}
	err = errors.Join(copyTo(file, reader, size), file.Close())
	if err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}
	return file.Name(), nil
}

// copyTo writes a reader's size bytes to a file, a block at a time. A
// reader that gives fewer bytes than it is asked for is the file cut
// short, and one that fails is its own failure.
func copyTo(file io.Writer, reader io.ReaderAt, size int64) error {
	part := make([]byte, min(size, block))
	for at := int64(noBytes); at < size; at += int64(len(part)) {
		part = part[:min(size-at, block)]
		count, err := reader.ReadAt(part, at)
		if count < len(part) {
			if err == nil || errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return fmt.Errorf("hdf5: reading %d bytes at %#x: %w",
				len(part), at, err)
		}
		if _, err := file.Write(part); err != nil {
			return fmt.Errorf("hdf5: copying the file: %w", err)
		}
	}
	return nil
}

// Close closes the file and removes its copy. The caller's reader is
// left as it was.
func (file *File) Close() error {
	return errors.Join(file.held.Close(), os.Remove(file.copy))
}

// resolve is the object at a path from the root; an empty path and / are
// the root. A name a group does not hold, and a path through what is no
// group, are not found.
func (file *File) resolve(path string) (theirs.Object, error) {
	var found theirs.Object = file.held.Root()
	for name := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		if name == "" {
			continue
		}
		group, isGroup := found.(*theirs.Group)
		if !isGroup {
			return nil, fmt.Errorf("hdf5: not found: %q", path)
		}
		children := group.Children()
		at := slices.IndexFunc(children, func(each theirs.Object) bool {
			return each.Name() == name
		})
		if at == notThere {
			return nil, fmt.Errorf("hdf5: not found: %q", path)
		}
		found = children[at]
	}
	return found, nil
}

// Members is the names a group holds, sorted. An empty path and / are the
// root. A path that is not there, or is no group, gives an error and no
// names.
func (file *File) Members(path string) ([]string, error) {
	found, err := file.resolve(path)
	if err != nil {
		return nil, err
	}
	group, isGroup := found.(*theirs.Group)
	if !isGroup {
		return nil, fmt.Errorf("hdf5: not that kind of value: "+
			"%q is no group", path)
	}
	names := make([]string, noBytes, len(group.Children()))
	for _, child := range group.Children() {
		names = append(names, child.Name())
	}
	slices.Sort(names)
	return names, nil
}
