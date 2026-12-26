package upload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioETags(t *testing.T) {
	// Fixed vectors for a zero-filled file. Studio hashes at >= 100 MiB
	// but only selects the multipart endpoint above 100 MiB.
	const chunk = 100 * 1024 * 1024
	path := filepath.Join(t.TempDir(), "books.jsonl.zst")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		size  int64
		tag   string
		parts int
	}{
		{17, `"f3c8bdb6b9df478f227af2ce61c8a5a1"`, 0},
		{chunk, `"0bc39294fb38f60df77d14ba6c25a2e5-1"`, 1},
		{chunk + 17, `"f4311a1fbb1d1e9b71b5424062f7d7a5-2"`, 2},
	} {
		if err := os.Truncate(path, tc.size); err != nil {
			t.Fatal(err)
		}
		result, err := ComputeETag(path, tc.size)
		if err != nil {
			t.Fatal(err)
		}
		if result.ETag != tc.tag || len(result.Parts) != tc.parts {
			t.Errorf("%d bytes: got %s (%d parts), want %s (%d parts)", tc.size, result.ETag, len(result.Parts), tc.tag, tc.parts)
			continue
		}
		if tc.parts > 0 {
			first := result.Parts[0]
			if first.Number != 1 || first.Size != chunk || first.ETag != `"2f282b84e7e608d5852449ed940bfc51"` {
				t.Errorf("first part = %+v", first)
			}
		}
		if tc.parts == 2 {
			last := result.Parts[1]
			if last.Number != 2 || last.Size != 17 || last.ETag != `"f3c8bdb6b9df478f227af2ce61c8a5a1"` {
				t.Errorf("last part = %+v", last)
			}
		}
	}
}

func TestMultipartHashStopsOnShortRead(t *testing.T) {
	if _, err := computeMultipartETag(strings.NewReader("partial"), 50); err == nil {
		t.Fatal("expected a short read to fail")
	}
}
