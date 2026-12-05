package copy

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// vanishingFS lists an extra entry that disappears before it can be stat'ed,
// like a temporary file removed between reading a directory and copying it.
//
// Copy joins paths with filepath.Join, so names arrive with OS separators;
// convert them to the slash-separated form fs.FS expects so the test also
// runs on Windows.
type vanishingFS struct{ fstest.MapFS }

func (v vanishingFS) Open(name string) (fs.File, error) {
	return v.MapFS.Open(filepath.ToSlash(name))
}

func (v vanishingFS) Stat(name string) (fs.FileInfo, error) {
	return v.MapFS.Stat(filepath.ToSlash(name))
}

func (v vanishingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := v.MapFS.ReadDir(filepath.ToSlash(name))
	if err != nil {
		return nil, err
	}
	return append(entries, vanishedEntry{}), nil
}

type vanishedEntry struct{}

func (vanishedEntry) Name() string               { return "vanished.tmp" }
func (vanishedEntry) IsDir() bool                { return false }
func (vanishedEntry) Type() fs.FileMode          { return 0 }
func (vanishedEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

func TestCopy_SkipsEntriesRemovedDuringCopy(t *testing.T) {
	src := vanishingFS{fstest.MapFS{
		"src":           {Mode: fs.ModeDir | 0o755},
		"src/README.md": {Data: []byte("hello"), Mode: 0o644},
	}}
	dest := filepath.Join(t.TempDir(), "dest")

	if err := Copy("src", dest, Options{FS: src}); err != nil {
		t.Fatalf("Copy returned an error for an entry removed during the copy: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(dest, "README.md"))
	if err != nil {
		t.Fatalf("remaining file was not copied: %v", err)
	}
	if string(content) != "hello" {
		t.Errorf("README.md = %q, want %q", content, "hello")
	}
	if _, err := os.Lstat(filepath.Join(dest, "vanished.tmp")); !os.IsNotExist(err) {
		t.Errorf("vanished entry should not be created, Lstat err = %v", err)
	}
}
