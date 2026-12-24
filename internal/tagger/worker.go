// Package tagger names clothes on a photo and reads their labels. It runs in
// its own container: the app works without it.
package tagger

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

var (
	ErrTooSlow = errors.New("the model took too long")
	ErrPhoto   = errors.New("the photo cannot be read")
)

// answer is one line from the model process.
type answer struct {
	Tags  domain.Tags `json:"tags"`
	Error string      `json:"error,omitempty"`
}

// Worker keeps the model in a process of its own, which only exists while there
// is work: ending it is the sure way to get the memory back.
type Worker struct {
	Command []string
	Env     []string      // besides that of this process
	Idle    time.Duration // the process ends after this long without work
	Limit   time.Duration // for one photo, loading the model included

	mu      sync.Mutex // held for a whole job
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *bufio.Reader
	jobs    int // tells an idle timer whether something came after it
	running atomic.Bool
}

// Running tells whether the model process exists.
func (w *Worker) Running() bool { return w.running.Load() }

// Tag has one photo looked at, starting the process if needed.
func (w *Worker) Tag(photo []byte) (domain.Tags, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.jobs++
	if w.cmd == nil {
		if err := w.start(); err != nil {
			return domain.Tags{}, fmt.Errorf("start the model: %w", err)
		}
	}
	a, err := w.ask(photo)
	if err != nil {
		w.end()
		return domain.Tags{}, err
	}
	job := w.jobs
	time.AfterFunc(w.Idle, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.jobs == job {
			w.end()
		}
	})
	if a.Error != "" {
		return domain.Tags{}, fmt.Errorf("%w: %s", ErrPhoto, a.Error)
	}
	return a.Tags, nil
}

// Alone runs fn while the model is not in memory and cannot be loaded.
func (w *Worker) Alone(fn func() error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.jobs++
	w.end()
	return fn()
}

func (w *Worker) Stop() { _ = w.Alone(func() error { return nil }) }

func (w *Worker) start() error {
	// Always this same program: main.go sets the command, nothing from a request.
	// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.Command(w.Command[0], w.Command[1:]...)
	cmd.Env = append(os.Environ(), w.Env...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	w.cmd, w.in, w.out = cmd, in, bufio.NewReader(out)
	w.running.Store(true)
	return nil
}

func (w *Worker) end() {
	if w.cmd == nil {
		return
	}
	_ = w.cmd.Process.Kill() // it holds nothing worth saving
	_ = w.cmd.Wait()
	w.cmd = nil
	w.running.Store(false)
}

func (w *Worker) ask(photo []byte) (answer, error) {
	type result struct {
		a   answer
		err error
	}
	done := make(chan result, 1)
	in, out := w.in, w.out
	go func() {
		var r result
		if r.err = writePhoto(in, photo); r.err == nil {
			var line []byte
			if line, r.err = out.ReadBytes('\n'); r.err == nil {
				r.err = json.Unmarshal(line, &r.a)
			}
		}
		done <- r
	}()
	limit := time.NewTimer(w.Limit)
	defer limit.Stop()
	select {
	case r := <-done:
		if r.err != nil {
			return answer{}, fmt.Errorf("the model process failed: %w", r.err)
		}
		return r.a, nil
	case <-limit.C:
		return answer{}, ErrTooSlow
	}
}

func writePhoto(to io.Writer, photo []byte) error {
	b := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(photo)), uint32(len(photo)))
	_, err := to.Write(append(b, photo...))
	return err
}

// readPhoto returns io.EOF when no more will come.
func readPhoto(from io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(from, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n > maxPhoto {
		return nil, errors.New("too long for a photo")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(from, b)
	return b, err
}

// Work is the model process: photos in, one JSON line for each out.
func Work(in io.Reader, out io.Writer, look func([]byte) (domain.Tags, error)) error {
	lines := json.NewEncoder(out)
	for {
		photo, err := readPhoto(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var a answer
		if a.Tags, err = look(photo); errors.Is(err, ErrPhoto) {
			a.Error = err.Error()
		} else if err != nil {
			return err
		}
		if err := lines.Encode(a); err != nil {
			return err
		}
	}
}
