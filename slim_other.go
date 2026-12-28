//go:build !darwin

package main

import (
	"errors"
	"io/fs"
)

// slim is macOS only (runSlim says so); these keep the rest compiling.
var errNoClones = errors.New("APFS clones need macOS")

func cloneFile(string, string) error          { return errNoClones }
func swapFiles(string, string) error          { return errNoClones }
func cloneID(string) uint64                   { return 0 }
func plainFile(fs.FileInfo) bool              { return false }
func hasOwnAttrs(string) bool                 { return true }
func diskSize(fi fs.FileInfo) int64           { return fi.Size() }
func lockDir(string) (unlock func(), e error) { return nil, errNoClones }
