package copy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func ExampleCopy() {

	err := Copy("test/data/example", "test/data.copy/example")
	fmt.Println("Error:", err)
	info, _ := os.Stat("test/data.copy/example")
	fmt.Println("IsDir:", info.IsDir())

	// Output:
	// Error: <nil>
	// IsDir: true
}

func ExampleOptions() {

	err := Copy(
		"test/data/example",
		"test/data.copy/example_with_options",
		Options{
			Skip: func(info os.FileInfo, src, dest string) (bool, error) {
				return strings.HasSuffix(src, ".git-like"), nil
			},
			OnSymlink: func(src string) SymlinkAction {
				return Skip
			},
			PermissionControl: AddPermission(0200),
		},
	)
	fmt.Println("Error:", err)
	_, err = os.Stat("test/data.copy/example_with_options/.git-like")
	fmt.Println("Skipped:", os.IsNotExist(err))

	// Output:
	// Error: <nil>
	// Skipped: true

}

func ExampleOptions_onDirExists() {
	dest, err := os.MkdirTemp("", "copy-example-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dest)

	// The source contains README.md and .git-like/HEAD.
	if err := os.Mkdir(filepath.Join(dest, ".git-like"), 0755); err != nil {
		panic(err)
	}
	err = Copy("test/data/example", dest, Options{
		OnDirExists: func(src, dest string) DirExistsAction {
			fmt.Println("Skipping", filepath.Base(dest))
			return Untouchable
		},
	})
	if err != nil {
		panic(err)
	}

	_, err = os.Stat(filepath.Join(dest, "README.md"))
	fmt.Println("README.md copied:", err == nil)
	_, err = os.Stat(filepath.Join(dest, ".git-like", "HEAD"))
	fmt.Println("HEAD skipped:", os.IsNotExist(err))

	// Output:
	// Skipping .git-like
	// README.md copied: true
	// HEAD skipped: true
}
