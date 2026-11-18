// Package psf is forced photometry: the light of stars at places already
// known, fitted in small tiles of an image together with the background.
// Each star's light falls on the pixels as its effective point-spread
// function says, the share of a star's light each pixel records.
//
// A Shape is that function, sampled finer than the pixels, as SPHEREx
// and Hubble publish theirs. A Tile is a few pixels about the stars,
// with each pixel's variance. Fit solves a batch of tiles, each apart,
// for each star's light and the background under them.
//
// The places are held, not fitted, so each tile is one weighted linear
// least-squares solve. Every star near enough to give light to a tile
// belongs in it; a star left out lends its light to the others.
package psf
