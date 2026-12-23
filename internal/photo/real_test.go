package photo

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// TestRealPhotos measures real files: size on disk, time and peak memory.
// Run it in a container with the app's limit; see the Sizing note.
//
//	PHOTOS='/p/*.jpg' ./photo.test -test.run RealPhotos -test.v
func TestRealPhotos(t *testing.T) {
	names, _ := filepath.Glob(os.Getenv("PHOTOS"))
	if len(names) == 0 {
		t.Skip("set PHOTOS to a pattern")
	}
	for _, n := range names {
		f, err := os.Open(n)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		r, err := Process(f)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(n), err)
			continue
		}
		status, _ := os.ReadFile("/proc/self/status")
		t.Logf("%-32s %dx%d photo=%d thumb=%d ms=%d %s", filepath.Base(n), r.Width, r.Height, len(r.Photo), len(r.Thumb),
			time.Since(start).Milliseconds(), regexp.MustCompile(`VmHWM:.*`).Find(status))
		if len(r.Photo) > photoBytes || len(r.Thumb) > thumbBytes {
			t.Errorf("%s is over its limit", n)
		}
	}
}
