package tagger

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test program plays the model process when this is set.
const fake = "WARDROBE_FAKE_WORKER"

func TestMain(m *testing.M) {
	if os.Getenv(fake) != "" {
		pretend()
		return
	}
	os.Exit(m.Run())
}

// pretend answers with its process number as the pattern, so a test can see
// whether it is the same process. Some photos make it misbehave.
func pretend() {
	in := bufio.NewReader(os.Stdin)
	for {
		var n uint32
		if binary.Read(in, binary.BigEndian, &n) != nil {
			return
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(in, b); err != nil {
			return
		}
		switch string(b) {
		case "crash":
			os.Exit(3)
		case "hang":
			time.Sleep(time.Minute)
		case "bad":
			fmt.Println(`{"error":"not a photo"}`)
		case "noise":
			fmt.Println("this is not JSON")
		default:
			fmt.Printf(`{"tags":{"types":[{"id":"shirt","confidence":0.9}],"pattern":{"id":"%d"}}}`+"\n", os.Getpid())
		}
	}
}

func worker(t *testing.T) *Worker {
	t.Helper()
	w := &Worker{Command: []string{os.Args[0]}, Env: []string{fake + "=1"}, Idle: time.Minute, Limit: 10 * time.Second}
	t.Cleanup(w.Stop)
	return w
}

func process(t *testing.T, w *Worker) string {
	t.Helper()
	tags, err := w.Tag([]byte("photo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tags.Types) != 1 || tags.Types[0].ID != "shirt" {
		t.Fatalf("%+v", tags)
	}
	return tags.Pattern.ID
}

func gone(t *testing.T, pid string) {
	t.Helper()
	for range 100 {
		b, err := os.ReadFile("/proc/" + pid + "/stat")
		if err != nil || strings.Contains(string(b), ") Z ") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("process %s is still running", pid)
}

func TestWorkerIsReusedAndStopsWhenIdle(t *testing.T) {
	w := worker(t)
	w.Idle = 300 * time.Millisecond
	if w.Running() {
		t.Error("runs before the first job")
	}
	first := process(t, w)
	if second := process(t, w); second != first {
		t.Errorf("a second process: %s, %s", first, second)
	}
	gone(t, first)
	if w.Running() {
		t.Error("still running")
	}
	if process(t, w) == first {
		t.Error("the same process after it ended")
	}
}

func TestWorkerCrashFailsOneJob(t *testing.T) {
	w := worker(t)
	first := process(t, w)
	if _, err := w.Tag([]byte("crash")); err == nil {
		t.Error("no error for the job that crashed it")
	}
	if process(t, w) == first {
		t.Error("the crashed process answered")
	}
}

func TestWorkerThatHangsIsKilled(t *testing.T) {
	w := worker(t)
	pid := process(t, w)
	w.Limit = 300 * time.Millisecond
	start := time.Now()
	if _, err := w.Tag([]byte("hang")); !errors.Is(err, ErrTooSlow) {
		t.Errorf("%v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("took too long to give up")
	}
	gone(t, pid)
	w.Limit = 10 * time.Second
	process(t, w)
}

func TestWorkerAnswersThatAreNotTags(t *testing.T) {
	w := worker(t)
	pid := process(t, w)
	if _, err := w.Tag([]byte("bad")); !errors.Is(err, ErrPhoto) {
		t.Errorf("%v", err)
	}
	if process(t, w) != pid {
		t.Error("a bad photo ended the process")
	}
	if _, err := w.Tag([]byte("noise")); err == nil {
		t.Error("noise was taken for an answer")
	}
	process(t, w)
}

func TestWorkerCannotStart(t *testing.T) {
	w := &Worker{Command: []string{"/no/such/program"}, Idle: time.Minute, Limit: time.Second}
	if _, err := w.Tag([]byte("photo")); err == nil {
		t.Error("no error")
	}
}

func TestWorkerTakesOneJobAtATime(t *testing.T) {
	w := worker(t)
	pid := process(t, w)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if tags, err := w.Tag([]byte("photo")); err != nil || tags.Pattern.ID != pid {
				t.Errorf("%+v %v", tags, err)
			}
		})
	}
	all.Wait()
}
