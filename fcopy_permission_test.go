package copy

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCopy_PermissionError(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src.txt")
	dest := filepath.Join(tmp, "dest.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	wantErr := errors.New("chmod failed")
	wrapped := false
	err := Copy(src, dest, Options{
		PermissionControl: func(fs.FileInfo, string) (func(*error), error) {
			return func(reported *error) {
				*reported = wantErr
			}, nil
		},
		WrapReader: func(r io.Reader) io.Reader {
			wrapped = true
			return r
		},
	})
	if !errors.Is(err, wantErr) {
		t.Errorf("Copy error = %v, want %v", err, wantErr)
	}
	if wrapped {
		t.Error("WrapReader was called after PermissionControl failed")
	}
}
