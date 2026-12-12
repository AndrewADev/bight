package copy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFile_CopiesContents(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	content := []byte("KEY=val\nOTHER=thing\n")
	if err := os.WriteFile(src, content, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := File(src, dst); err != nil {
		t.Fatalf("File: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("dst content = %q, want %q", got, content)
	}
}

func TestFile_CreatesParentDirs(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "config", "local", "dst")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := File(src, dst); err != nil {
		t.Fatalf("File: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Errorf("stat dst: %v", err)
	}
}

func TestFile_RemovesCreatedDirsOnFailure(t *testing.T) {
	dir := t.TempDir()
	// A directory source opens and stats fine but fails on read.
	src := filepath.Join(dir, "srcdir")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "config", "local", "dst")

	if err := File(src, dst); err == nil {
		t.Fatal("expected error, got nil")
	}
	if _, err := os.Stat(filepath.Join(dir, "config")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat config: err = %v, want not exist", err)
	}
}

func TestFile_ParentIsFileErrors(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(dir, "config")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	err := File(src, filepath.Join(blocker, "dst"))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "creating directory") {
		t.Errorf("err = %v, want it to mention creating directory", err)
	}
}

func TestFile_PreservesPerms(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}

	if err := File(src, dst); err != nil {
		t.Fatalf("File: %v", err)
	}

	fi, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o640 {
		t.Errorf("dst perm = %#o, want %#o", got, 0o640)
	}
}

func TestFile_OverwritesExistingDest(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := File(src, dst); err != nil {
		t.Fatalf("File: %v", err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "new" {
		t.Errorf("dst = %q, want %q", got, "new")
	}
}

func TestFile_SourceMissing(t *testing.T) {
	dir := t.TempDir()
	err := File(filepath.Join(dir, "no-such"), filepath.Join(dir, "dst"))
	if err == nil {
		t.Fatal("expected error for missing source")
	}
}

func TestResolveSource_Absolute(t *testing.T) {
	got, err := ResolveSource("/abs/path/.env", "/base", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/abs/path/.env" {
		t.Errorf("got %q", got)
	}
}

func TestResolveSource_Relative(t *testing.T) {
	got, err := ResolveSource("../main/.env", "/base/sub", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/base/main/.env" {
		t.Errorf("got %q, want %q", got, "/base/main/.env")
	}
}

func TestResolveSource_TildeExpands(t *testing.T) {
	got, err := ResolveSource("~/envs/myapp.env", "/base", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/home/u/envs/myapp.env" {
		t.Errorf("got %q, want %q", got, "/home/u/envs/myapp.env")
	}
}

func TestResolveSource_TildeAlone(t *testing.T) {
	got, err := ResolveSource("~", "/base", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/home/u" {
		t.Errorf("got %q, want %q", got, "/home/u")
	}
}

func TestResolveSource_TildeWithoutHome(t *testing.T) {
	_, err := ResolveSource("~/x", "/base", "")
	if err == nil {
		t.Fatal("expected error when home is empty")
	}
}

func TestResolveSource_UserTildeUnsupported(t *testing.T) {
	_, err := ResolveSource("~someone/x", "/base", "/home/u")
	if err == nil {
		t.Fatal("expected error for ~user form")
	}
}

func TestResolveSource_Empty(t *testing.T) {
	_, err := ResolveSource("", "/base", "/home/u")
	if err == nil {
		t.Fatal("expected error for empty source")
	}
}

func TestCheckSource(t *testing.T) {
	dir := t.TempDir()
	readable := filepath.Join(dir, "seed.env")
	if err := os.WriteFile(readable, []byte("A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckSource(readable); err != nil {
		t.Errorf("readable file: %v", err)
	}
	if err := CheckSource(dir); err == nil {
		t.Error("directory: expected an error")
	}
	if err := CheckSource(filepath.Join(dir, "missing.env")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: error = %v, want not exist", err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	locked := filepath.Join(dir, "locked.env")
	if err := os.WriteFile(locked, []byte("A=1\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := CheckSource(locked); !errors.Is(err, os.ErrPermission) {
		t.Errorf("unreadable file: error = %v, want permission error", err)
	}
}
