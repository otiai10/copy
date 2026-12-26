package copy

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopy_FilePermissionControl(t *testing.T) {
	t.Run("custom PermissionControl receives raw FileInfo, runs before first write, and propagates chmodfunc error", func(t *testing.T) {
		tmp := t.TempDir()
		src := filepath.Join(tmp, "src.txt")
		dest := filepath.Join(tmp, "dest.txt")
		if err := os.WriteFile(src, []byte("secret"), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}
		wantInfo, err := os.Stat(src)
		if err != nil {
			t.Fatalf("stat src: %v", err)
		}

		var gotInfo fs.FileInfo
		var permCalled, readCalled bool
		var observedMode os.FileMode
		var observedStatErr error
		err = Copy(src, dest, Options{
			PermissionControl: func(srcinfo fs.FileInfo, dest string) (func(*error), error) {
				gotInfo = srcinfo
				permCalled = true
				return func(reported *error) {
					if readCalled {
						t.Error("expected custom chmodfunc to run before first read")
					}
					chmod(dest, 0o600, reported)
				}, nil
			},
			WrapReader: func(r io.Reader) io.Reader {
				return &funcReader{
					read: func(p []byte) (int, error) {
						if !readCalled {
							readCalled = true
							if !permCalled {
								t.Error("expected custom PermissionControl before first read")
							}
							var info os.FileInfo
							info, observedStatErr = os.Stat(dest)
							if observedStatErr == nil {
								observedMode = info.Mode()
							}
						}
						return r.Read(p)
					},
				}
			},
		})
		if err != nil {
			t.Fatalf("Copy failed: %v", err)
		}
		if !readCalled {
			t.Fatal("expected WrapReader.Read to be called")
		}
		if gotInfo == nil {
			t.Fatal("expected custom PermissionControl to receive srcinfo")
		}
		if !os.SameFile(wantInfo, gotInfo) || gotInfo.Name() != wantInfo.Name() || gotInfo.Size() != wantInfo.Size() || gotInfo.Mode() != wantInfo.Mode() || gotInfo.Sys() == nil {
			t.Fatalf("expected raw FileInfo matching os.Stat(src), got %T (%v)", gotInfo, gotInfo)
		}
		if observedStatErr != nil {
			t.Fatalf("stat dest during first read: %v", observedStatErr)
		}
		if runtime.GOOS != "windows" && observedMode.Perm() != 0o600 {
			t.Fatalf("expected destination mode 0600 before first write, got %v", observedMode.Perm())
		}

		sentinel := errors.New("custom chmod failed")
		destErr := filepath.Join(tmp, "dest-err.txt")
		readCalled = false
		err = Copy(src, destErr, Options{
			PermissionControl: func(srcinfo fs.FileInfo, _ string) (func(*error), error) {
				if !os.SameFile(wantInfo, srcinfo) {
					t.Errorf("expected raw FileInfo in failing custom PermissionControl, got %T", srcinfo)
				}
				return func(reported *error) {
					if *reported == nil {
						*reported = sentinel
					}
				}, nil
			},
			WrapReader: func(r io.Reader) io.Reader {
				return &funcReader{
					read: func(p []byte) (int, error) {
						readCalled = true
						return r.Read(p)
					},
				}
			},
		})
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected %v, got %v", sentinel, err)
		}
		if readCalled {
			t.Fatal("expected copy to abort before reading when custom chmodfunc fails")
		}
		assertNoOpenFDToPath(t, destErr)
	})

	t.Run("default path invokes exported PerservePermission and AddPermission variables", func(t *testing.T) {
		origPreserve := PerservePermission
		origAdd := AddPermission
		t.Cleanup(func() {
			PerservePermission = origPreserve
			AddPermission = origAdd
		})

		tmp := t.TempDir()
		src := filepath.Join(tmp, "src.txt")
		if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}

		preserveCalls := 0
		PerservePermission = func(srcinfo fs.FileInfo, dest string) (func(*error), error) {
			preserveCalls++
			return origPreserve(srcinfo, dest)
		}
		dest1 := filepath.Join(tmp, "dest-default.txt")
		if err := Copy(src, dest1); err != nil {
			t.Fatalf("Copy with replaced PerservePermission failed: %v", err)
		}
		if preserveCalls != 1 {
			t.Fatalf("expected replaced PerservePermission to be called once, got %d", preserveCalls)
		}

		sentinel := errors.New("replaced PerservePermission chmodfunc failed")
		PerservePermission = func(fs.FileInfo, string) (func(*error), error) {
			return func(reported *error) {
				if *reported == nil {
					*reported = sentinel
				}
			}, nil
		}
		dest2 := filepath.Join(tmp, "dest-default-err.txt")
		err := Copy(src, dest2)
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected %v, got %v", sentinel, err)
		}
		assertNoOpenFDToPath(t, dest2)

		addCalls := 0
		AddPermission = func(perm os.FileMode) PermissionControlFunc {
			addCalls++
			return origAdd(perm)
		}
		dest3 := filepath.Join(tmp, "dest-add.txt")
		if err := Copy(src, dest3, Options{AddPermission: 0o020}); err != nil {
			t.Fatalf("Copy with replaced AddPermission failed: %v", err)
		}
		if addCalls != 1 {
			t.Fatalf("expected replaced AddPermission to be called once, got %d", addCalls)
		}
	})

	t.Run("reusing an Options slice keeps consistent PermissionControl behavior across calls", func(t *testing.T) {
		origPreserve := PerservePermission
		t.Cleanup(func() {
			PerservePermission = origPreserve
		})

		calls := 0
		PerservePermission = func(srcinfo fs.FileInfo, dest string) (func(*error), error) {
			calls++
			return origPreserve(srcinfo, dest)
		}

		tmp := t.TempDir()
		src := filepath.Join(tmp, "src.txt")
		if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}

		opts := []Options{{}}
		if err := Copy(src, filepath.Join(tmp, "first.txt"), opts...); err != nil {
			t.Fatalf("first Copy failed: %v", err)
		}
		if err := Copy(src, filepath.Join(tmp, "second.txt"), opts...); err != nil {
			t.Fatalf("second Copy failed: %v", err)
		}
		if calls != 2 {
			t.Fatalf("expected PermissionControl to be called on both reused-slice calls, got %d", calls)
		}
	})

	t.Run("closes destination file when PermissionControl panics", func(t *testing.T) {
		tmp := t.TempDir()
		src := filepath.Join(tmp, "src.txt")
		dest := filepath.Join(tmp, "dest-panic.txt")
		if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}

		var panicked any
		func() {
			defer func() {
				panicked = recover()
			}()
			_ = Copy(src, dest, Options{
				PermissionControl: func(_ fs.FileInfo, _ string) (func(*error), error) {
					panic("permission control panic")
				},
			})
		}()
		if panicked != "permission control panic" {
			t.Fatalf("expected panic to propagate, got %v", panicked)
		}
		assertNoOpenFDToPath(t, dest)
	})
}

type funcReader struct {
	read func([]byte) (int, error)
}

func (r *funcReader) Read(p []byte) (int, error) {
	return r.read(p)
}

func assertNoOpenFDToPath(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return
	}
	wantInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s for open FD check: %v", path, err)
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatalf("read /proc/self/fd: %v", err)
	}
	for _, entry := range entries {
		fdPath := filepath.Join("/proc/self/fd", entry.Name())
		target, err := os.Readlink(fdPath)
		if err != nil {
			continue
		}
		if target == path {
			t.Fatalf("destination file descriptor still open: %s -> %s", entry.Name(), target)
		}
		if fdInfo, err := os.Stat(fdPath); err == nil && os.SameFile(wantInfo, fdInfo) {
			t.Fatalf("destination inode still open via fd %s (%s)", entry.Name(), target)
		}
	}
}
