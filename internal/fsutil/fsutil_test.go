package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestMkdirParents_CreatesWithDirMode(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "a", "b")

	if _, err := MkdirParents(dir); err != nil {
		t.Fatalf("MkdirParents: %v", err)
	}
	for _, d := range []string{filepath.Join(root, "a"), dir} {
		fi, err := os.Stat(d)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != DirMode {
			t.Errorf("%s mode = %04o, want %04o", d, got, DirMode)
		}
	}
}

func TestMkdirParents_RemoveDeletesOnlyCreatedDirs(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "existing")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}

	remove, err := MkdirParents(filepath.Join(existing, "a", "b"))
	if err != nil {
		t.Fatalf("MkdirParents: %v", err)
	}
	remove()

	if _, err := os.Stat(filepath.Join(existing, "a")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat created dir: err = %v, want not exist", err)
	}
	if _, err := os.Stat(existing); err != nil {
		t.Errorf("stat existing dir: %v", err)
	}
}

func TestMkdirParents_RemoveKeepsNonEmptyDirs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "a", "b")

	remove, err := MkdirParents(dir)
	if err != nil {
		t.Fatalf("MkdirParents: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	remove()

	if _, err := os.Stat(filepath.Join(dir, "f")); err != nil {
		t.Errorf("stat file: %v", err)
	}
}

func TestMkdirParents_ExistingDirIsNoop(t *testing.T) {
	root := t.TempDir()

	remove, err := MkdirParents(root)
	if err != nil {
		t.Fatalf("MkdirParents: %v", err)
	}
	remove()

	if _, err := os.Stat(root); err != nil {
		t.Errorf("stat root: %v", err)
	}
}

func TestMkdirParents_FileInPathErrors(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{file, filepath.Join(file, "sub")} {
		remove, err := MkdirParents(dir)
		if err == nil {
			t.Errorf("MkdirParents(%s): expected error, got nil", dir)
		}
		remove()
	}
}
