// Package fsutil provides filesystem helpers shared by the packages that
// write env files.
package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// DirMode is the mode of directories created by MkdirParents: readable and
// listable by the owner only.
const DirMode fs.FileMode = 0o700

// MkdirParents creates dir and any missing parents with DirMode. The returned
// function removes the directories this call created, deepest first, and
// leaves any that are no longer empty; it is never nil.
func MkdirParents(dir string) (func(), error) {
	var created []string
	for d := filepath.Clean(dir); ; {
		fi, err := os.Stat(d)
		if err == nil {
			if !fi.IsDir() {
				return func() {}, &fs.PathError{Op: "mkdir", Path: d, Err: syscall.ENOTDIR}
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return func() {}, err
		}
		created = append(created, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}

	remove := func() {
		for _, d := range created {
			if err := os.Remove(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return
			}
		}
	}
	if len(created) == 0 {
		return remove, nil
	}
	if err := os.MkdirAll(dir, DirMode); err != nil {
		remove()
		return func() {}, err
	}
	return remove, nil
}
