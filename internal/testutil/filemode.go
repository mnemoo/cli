// Package testutil provides shared test assertions.
package testutil

import (
	"os"
	"runtime"
	"testing"
)

// RequireMode checks the file type and the permission bits exposed by the OS.
func RequireMode(t testing.TB, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	mask := os.ModeType | os.ModePerm
	if runtime.GOOS == "windows" {
		// Go maps the Windows read-only attribute to the write bit. FileMode
		// cannot represent Windows access control lists.
		mask = os.ModeType | 0o200
	}
	if got := info.Mode(); got&mask != want&mask {
		t.Fatalf("file mode = %v, want %v (mask %v)", got, want, mask)
	}
}
