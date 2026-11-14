// Package hdf5 reads the open science centre's strain files. The format
// itself is read by github.com/scigolib/hdf5; this package is the few
// calls celestial's users build with, held up by theirs.
//
// A File gives a group's members, a dataset's values and a dataset's
// attributes, each by a slash-separated path such as strain/Strain.
// Values are floats, integers or texts, read whole.
//
// What their package refuses, this one refuses, with their error inside
// its own. A failed read gives no result.
//
// Three things here are this package's doing and not the format's.
// NewFile copies the reader's bytes to a temporary file, since theirs
// opens a file by name alone, and Close removes the copy.
//
// Their package gives a dataset's integers as float64, so an integer of
// 2^53 or more is refused: it cannot be told from its neighbours. And the
// attributes of a group are not read, only a dataset's.
package hdf5
